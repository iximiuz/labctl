package content

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/sourcegraph/conc/pool"
	"github.com/spf13/cobra"

	"github.com/iximiuz/labctl/api"
	"github.com/iximiuz/labctl/cmd/skills"
	"github.com/iximiuz/labctl/content"
	"github.com/iximiuz/labctl/internal/completion"
	"github.com/iximiuz/labctl/internal/labcli"
)

type pushOptions struct {
	kind content.ContentKind
	name string

	DirOptions

	watch bool

	force bool

	files []string
}

func (opts *pushOptions) toConfig() (PushConfig, error) {
	config := PushConfig{
		Kind:  opts.kind,
		Name:  opts.name,
		Force: opts.force,
		Files: opts.files,
	}

	dir, err := opts.ContentDir(opts.name)
	if err != nil {
		return config, err
	}

	if _, err := os.Stat(dir); err != nil {
		return config, fmt.Errorf("directory %s doesn't exist or is not accessible", dir)
	}

	config.Dir = dir

	return config, nil
}

func newPushCommand(cli labcli.CLI) *cobra.Command {
	var opts pushOptions

	cmd := &cobra.Command{
		Use:               "push [flags] <challenge|tutorial|skill-path|course|training|roadmap|blog-post|shell-gym> <name>",
		Short:             `Push content files from the local directory to the remote content repository (the "inner author loop").`,
		Args:              cobra.ExactArgs(2),
		ValidArgsFunction: completion.ContentArgs(cli),
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := opts.kind.Set(args[0]); err != nil {
				return labcli.WrapStatusError(err)
			}
			opts.name = args[1]

			if opts.watch && !opts.force {
				return labcli.WrapStatusError(errors.New("watch mode requires --force flag"))
			}
			if opts.watch && len(opts.files) > 0 {
				return labcli.WrapStatusError(errors.New("watch mode doesn't support specifying individual files"))
			}

			return labcli.WrapStatusError(runPushContent(cmd.Context(), cli, &opts))
		},
	}

	flags := cmd.Flags()

	opts.AddDirFlag(flags, "")

	flags.BoolVarP(
		&opts.watch,
		"watch",
		"w",
		false,
		"Watch the local directory for changes and push them automatically (inner author loop)",
	)
	flags.BoolVarP(
		&opts.force,
		"force",
		"f",
		false,
		"Overwrite existing remote files with the local ones and delete remote files that don't exist locally without confirmation",
	)
	flags.StringSliceVar(
		&opts.files,
		"file",
		nil,
		"Push only the specified file(s) instead of the entire directory (can be specified multiple times)",
	)

	return cmd
}

func runPushContent(ctx context.Context, cli labcli.CLI, opts *pushOptions) error {
	config, err := opts.toConfig()
	if err != nil {
		return fmt.Errorf("push failed: %w", err)
	}

	cont, err := getContent(ctx, cli, opts.kind, opts.name)
	if err != nil {
		return fmt.Errorf("couldn't get content: %w", err)
	}
	cli.PrintAux("Found %s at %s\n", opts.kind, cont.GetPageURL())

	if opts.watch {
		skills.PrintTip(cli, config.Dir)
		return RunPushWatch(ctx, cli, config)
	}

	if err := RunPushOnce(ctx, cli, config); err != nil {
		return err
	}

	skills.PrintTip(cli, config.Dir)
	return nil
}

type PushConfig struct {
	Kind  content.ContentKind
	Name  string
	Dir   string
	Force bool
	Files []string
}

type pushState struct {
	dir string

	remoteFiles map[string]string

	localFiles map[string]string

	// failedFiles maps a local file to the digest that the server rejected
	// with a client error - such a file is not re-uploaded until it changes.
	failedFiles map[string]string

	// archiveFolders are the folders the startup file archives were built from
	// (see createStartupFileArchives). Authors keep them out of the push with
	// .labctlignore, which also hides them from listDirs - so watch mode adds
	// them explicitly, or an edit inside such a folder would never trigger a
	// rebuild of its archive.
	archiveFolders []string
}

func (s *pushState) toUpload() []string {
	var files []string
	for file, digest := range s.localFiles {
		if s.failedFiles[file] == digest {
			continue
		}
		if s.remoteFiles[file] == "" || s.remoteFiles[file] != digest {
			files = append(files, file)
		}
	}

	return files
}

func (s *pushState) toDelete() []string {
	var files []string
	for file := range s.remoteFiles {
		if _, ok := s.localFiles[file]; !ok {
			files = append(files, file)
		}
	}

	return files
}

func RunPushOnce(ctx context.Context, cli labcli.CLI, config PushConfig) error {
	var (
		state pushState = pushState{dir: config.Dir, failedFiles: map[string]string{}}
		err   error
	)

	state.remoteFiles, err = listContentFilesRemote(ctx, cli.Client(), config.Kind, config.Name)
	if err != nil {
		return fmt.Errorf("couldn't list remote content files: %w", err)
	}

	if _, err := createStartupFileArchives(config.Dir); err != nil {
		return fmt.Errorf("couldn't create startup file archives: %w", err)
	}

	state.localFiles, err = listContentFilesLocal(config.Dir)
	if err != nil {
		return fmt.Errorf("couldn't list local content files: %w", err)
	}

	if len(config.Files) > 0 {
		for _, f := range config.Files {
			if _, ok := state.localFiles[f]; !ok {
				return fmt.Errorf("file %q not found in %s", f, config.Dir)
			}
		}

		filtered := make(map[string]string, len(config.Files))
		for _, f := range config.Files {
			filtered[f] = state.localFiles[f]
		}
		state.localFiles = filtered

		// Filter remote files to the same subset so that toDelete()
		// won't flag unrelated remote files for deletion.
		filteredRemote := make(map[string]string, len(config.Files))
		for _, f := range config.Files {
			if digest, ok := state.remoteFiles[f]; ok {
				filteredRemote[f] = digest
			}
		}
		state.remoteFiles = filteredRemote
	}

	return reconcileContentState(ctx, cli, config, state)
}

func RunPushWatch(ctx context.Context, cli labcli.CLI, config PushConfig) error {
	var (
		state pushState = pushState{dir: config.Dir, failedFiles: map[string]string{}}
		err   error
	)

	state.remoteFiles, err = listContentFilesRemote(ctx, cli.Client(), config.Kind, config.Name)
	if err != nil {
		return fmt.Errorf("couldn't list remote content files: %w", err)
	}

	state.archiveFolders, err = createStartupFileArchives(config.Dir)
	if err != nil {
		return fmt.Errorf("couldn't create startup file archives: %w", err)
	}

	state.localFiles, err = listContentFilesLocal(config.Dir)
	if err != nil {
		return fmt.Errorf("couldn't list local content files: %w", err)
	}

	// Initial push.
	if err := reconcileContentState(ctx, cli, config, state); err != nil {
		cli.PrintErr("\n⚠️ WARNING: %s\n\n", err)
	}

	// Watch for changes.
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return fmt.Errorf("couldn't create watcher: %w", err)
	}
	defer watcher.Close()

	if err := addWatchDirs(cli, watcher, state); err != nil {
		return err
	}

	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
			return nil

		case <-watcher.Events:
			state.archiveFolders, err = createStartupFileArchives(config.Dir)
			if err != nil {
				cli.PrintErr("\n⚠️ WARNING: couldn't create startup file archives: %s\n\n", err)
				continue
			}

			state.localFiles, err = listContentFilesLocal(config.Dir)
			if err != nil {
				// Transient listing errors (e.g., caused by short-lived tmp files)
				// shouldn't kill the watch loop - the next event will retry.
				cli.PrintErr("\n⚠️ WARNING: couldn't list local content files: %s\n\n", err)
				continue
			}

			if err := reconcileContentState(ctx, cli, config, state); err != nil {
				// Don't break the loop on error - if it's an HTTP 400 because of malformed content,
				// it will go away by itself when the user fixes the content.
				// If it's an HTTP 5xx, it'll go away when the server is fixed.
				cli.PrintErr("\n⚠️ WARNING: %s\n\n", err)
				time.Sleep(1 * time.Second)
			}

			if err := addWatchDirs(cli, watcher, state); err != nil {
				return err
			}

		case err := <-watcher.Errors:
			return fmt.Errorf("watcher error: %w", err)
		}
	}

	return ctx.Err()
}

func reconcileContentState(ctx context.Context, cli labcli.CLI, config PushConfig, state pushState) error {
	// Arbitrary max goroutines to not overload the server
	const concurrency = 7

	p := pool.New().WithMaxGoroutines(concurrency).WithErrors().WithContext(ctx)

	var (
		mu      sync.Mutex
		changed bool
	)

	// Upload new and update existing files.
	for _, file := range state.toUpload() {
		// Skip reconciling index.md and manifest files for playgrounds
		if isExcluded(config.Kind, file) {
			continue
		}

		cli.PrintAux("🌍 Pushing %s\n", file)

		if _, found := state.remoteFiles[file]; found && !config.Force {
			if !cli.Confirm(fmt.Sprintf("File %s already exists remotely. Overwrite?", file), "Yes", "No") {
				cli.PrintAux("Skipping...\n")
				continue
			}
		}

		changed = true
		p.Go(func(ctx context.Context) error {
			var uploadErr error

			if filepath.Ext(file) == ".md" {
				content, err := os.ReadFile(filepath.Join(state.dir, file))
				if err != nil {
					// The file may have been removed since the snapshot was taken
					// (e.g., a short-lived tmp file) - the next reconciliation
					// will pick up the deletion.
					if errors.Is(err, fs.ErrNotExist) {
						cli.PrintAux("Skipping %s - the file no longer exists locally\n", file)
						return nil
					}
					return fmt.Errorf("couldn't read content markdown file %q: %w", file, err)
				}

				if err := cli.Client().PutContentMarkdown(
					ctx,
					config.Kind,
					config.Name,
					file,
					string(content),
				); err != nil {
					uploadErr = fmt.Errorf("couldn't upload content markdown file %q: %w", file, err)
				}
			} else {
				if err := cli.Client().UploadContentFile(
					ctx,
					config.Kind,
					config.Name,
					file,
					filepath.Join(state.dir, file),
				); err != nil {
					if errors.Is(err, fs.ErrNotExist) {
						cli.PrintAux("Skipping %s - the file no longer exists locally\n", file)
						return nil
					}
					uploadErr = fmt.Errorf("couldn't upload content file %q: %w", file, err)
				}
			}

			if uploadErr != nil {
				rememberIfClientError(&mu, state, file, uploadErr)
				return uploadErr
			}

			mu.Lock()
			state.remoteFiles[file] = state.localFiles[file]
			delete(state.failedFiles, file)
			mu.Unlock()

			return nil
		})
	}

	uploadErr := p.Wait()

	// Reset pool for delete
	p = pool.New().WithMaxGoroutines(concurrency).WithErrors().WithContext(ctx)

	// Delete remote files that don't exist locally.
	for _, file := range state.toDelete() {
		// Skip reconciling index.md and manifest files for playgrounds
		if isExcluded(config.Kind, file) {
			continue
		}

		cli.PrintAux("🗑️  Deleting remote %s\n", file)

		if !config.Force && !cli.Confirm(fmt.Sprintf("File %s doesn't exist locally. Delete remotely?", file), "Yes", "No") {
			cli.PrintAux("Skipping...\n")
			continue
		}

		changed = true
		p.Go(func(ctx context.Context) error {
			err := cli.Client().DeleteContentFile(ctx, config.Kind, config.Name, file)

			if err != nil {
				return fmt.Errorf("couldn't delete remote content file %q: %w", file, err)
			}

			mu.Lock()
			delete(state.remoteFiles, file)
			mu.Unlock()

			return nil
		})
	}

	deleteErr := p.Wait()

	// Static files are pinned to the content version on the pages that use
	// them - announce the batch so a re-pushed file is picked up right away.
	var bumpErr error
	if changed {
		if bumpErr = cli.Client().BumpContentVersion(ctx, config.Kind, config.Name); bumpErr != nil {
			bumpErr = fmt.Errorf("couldn't bump the content version: %w", bumpErr)
		}
	}

	return errors.Join(uploadErr, deleteErr, bumpErr)
}

// rememberIfClientError records file's local digest in state.failedFiles when err
// wraps a 4xx StatusError, so the file isn't re-uploaded until it changes.
func rememberIfClientError(mu *sync.Mutex, state pushState, file string, err error) {
	var statusErr *api.StatusError
	if !errors.As(err, &statusErr) || statusErr.Code < 400 || statusErr.Code >= 500 {
		return
	}

	mu.Lock()
	state.failedFiles[file] = state.localFiles[file]
	mu.Unlock()
}

func listContentFilesRemote(ctx context.Context, client *api.Client, kind content.ContentKind, name string) (map[string]string, error) {
	remoteFiles, err := client.ListContentFilesV2(ctx, kind, name)
	if err != nil {
		return nil, fmt.Errorf("couldn't list remote content files: %w", err)
	}

	result := make(map[string]string)
	for _, file := range remoteFiles {
		result[file.Path] = file.Digest
	}

	return result, nil
}

func listContentFilesLocal(dir string) (map[string]string, error) {
	result := make(map[string]string)

	files, err := listFiles(dir)
	if err != nil {
		return nil, err
	}

	for _, abspath := range files {
		checksum, err := fileChecksum(abspath)
		if err != nil {
			// Short-lived files (e.g., editor tmp files) may disappear between
			// the directory listing and the checksum computation - skip them.
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return nil, err
		}

		relpath := strings.TrimPrefix(strings.TrimPrefix(abspath, dir), string(filepath.Separator))
		result[relpath] = checksum
	}

	return result, nil
}

func addWatchDirs(cli labcli.CLI, watcher *fsnotify.Watcher, state pushState) error {
	if !slices.Contains(watcher.WatchList(), state.dir) {
		if err := watcher.Add(state.dir); err != nil {
			return fmt.Errorf("couldn't add watch directory %s: %w", state.dir, err)
		}
	}

	dirs, err := listDirs(state.dir)
	if err != nil {
		return err
	}

	for _, folder := range state.archiveFolders {
		dirs = append(dirs, folder)

		subdirs, err := listDirs(folder)
		if err != nil {
			return err
		}
		dirs = append(dirs, subdirs...)
	}

	for _, dir := range dirs {
		if !slices.Contains(watcher.WatchList(), dir) {
			if err := watcher.Add(dir); err != nil {
				// The directory may have been removed after it was listed
				// (e.g., a short-lived tmp directory) - skip it.
				if errors.Is(err, fs.ErrNotExist) {
					continue
				}
				return fmt.Errorf("couldn't add watch directory %s: %w", dir, err)
			}
		}
	}

	cli.PrintAux("\n👀 Watching for changes in:\n")
	for _, dir := range watcher.WatchList() {
		cli.PrintAux("  - %s\n", dir)
	}
	cli.PrintAux("\n")

	return nil
}

// ignoreRuleSet pairs a base directory with the patterns read from its .labctlignore.
// Patterns are matched relative to their own baseDir, so each directory's rules are
// scoped to that directory and its descendants.
type ignoreRuleSet struct {
	baseDir  string
	patterns []string
}

func loadRuleSets(dir string, inherited []ignoreRuleSet) ([]ignoreRuleSet, error) {
	patterns, err := readIgnorePatterns(dir)
	if err != nil {
		return nil, err
	}
	if len(patterns) == 0 {
		return inherited, nil
	}
	result := make([]ignoreRuleSet, len(inherited)+1)
	copy(result, inherited)
	result[len(inherited)] = ignoreRuleSet{baseDir: dir, patterns: patterns}
	return result, nil
}

func matchesAnyRuleSet(fullPath string, isDir bool, ruleSets []ignoreRuleSet) bool {
	for _, rs := range ruleSets {
		if matchesIgnorePatterns(rs.baseDir, fullPath, isDir, rs.patterns) {
			return true
		}
	}
	return false
}

// agentFiles are the AI agent folders and files (e.g., the ones written by
// 'labctl skills install') that never belong to the content, so push skips
// them like the .git* ones.
var agentFiles = []string{
	".agents",
	".claude",
	".codex",
	".cursor",
	".gemini",
	".opencode",
	".windsurf",
	".labctl-skills.json",
}

func listDirs(dir string) ([]string, error) {
	ruleSets, err := loadRuleSets(dir, nil)
	if err != nil {
		return nil, err
	}
	return listDirsRecursive(dir, ruleSets)
}

func listDirsRecursive(dir string, ruleSets []ignoreRuleSet) ([]string, error) {
	files, err := os.ReadDir(dir)
	if err != nil {
		// The directory may have been removed mid-walk (e.g., a short-lived
		// tmp directory created by an editor) - treat it as empty.
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("couldn't list directory: %w", err)
	}

	var result []string
	for _, file := range files {
		fullPath := filepath.Join(dir, file.Name())
		if strings.Contains(fullPath, ".git") || slices.Contains(agentFiles, file.Name()) {
			continue
		}

		if !file.IsDir() {
			continue
		}

		if matchesAnyRuleSet(fullPath, true, ruleSets) {
			continue
		}

		result = append(result, fullPath)

		subRuleSets, err := loadRuleSets(fullPath, ruleSets)
		if err != nil {
			return nil, err
		}

		children, err := listDirsRecursive(fullPath, subRuleSets)
		if err != nil {
			return nil, err
		}

		result = append(result, children...)
	}

	return result, nil
}

func listFiles(dir string) ([]string, error) {
	ruleSets, err := loadRuleSets(dir, nil)
	if err != nil {
		return nil, err
	}
	return listFilesRecursive(dir, ruleSets)
}

func listFilesRecursive(dir string, ruleSets []ignoreRuleSet) ([]string, error) {
	files, err := os.ReadDir(dir)
	if err != nil {
		// The directory may have been removed mid-walk (e.g., a short-lived
		// tmp directory created by an editor) - treat it as empty.
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("couldn't list directory: %w", err)
	}

	var result []string
	for _, file := range files {
		if strings.HasPrefix(file.Name(), ".git") || slices.Contains(agentFiles, file.Name()) {
			continue
		}

		// Skip temporary backup files some editors create
		if strings.HasSuffix(file.Name(), "~") {
			continue
		}

		if file.Name() == ".labctlignore" {
			continue
		}

		fullPath := filepath.Join(dir, file.Name())

		if matchesAnyRuleSet(fullPath, file.IsDir(), ruleSets) {
			continue
		}

		if file.IsDir() {
			subRuleSets, err := loadRuleSets(fullPath, ruleSets)
			if err != nil {
				return nil, err
			}

			children, err := listFilesRecursive(fullPath, subRuleSets)
			if err != nil {
				return nil, err
			}

			result = append(result, children...)
		} else {
			result = append(result, fullPath)
		}
	}

	return result, nil
}

func readIgnorePatterns(dir string) ([]string, error) {
	data, err := os.ReadFile(filepath.Join(dir, ".labctlignore"))
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("couldn't read .labctlignore: %w", err)
	}

	var patterns []string
	for line := range strings.SplitSeq(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		patterns = append(patterns, line)
	}
	return patterns, nil
}

// matchesIgnorePatterns checks whether fullPath should be excluded based on
// gitignore-style patterns read from the root dir's .labctlignore file.
//
// Pattern rules:
//   - Patterns without a slash match against the entry's basename only (any depth).
//   - Patterns with a slash are matched against the path relative to rootDir.
//   - A trailing slash restricts the match to directories only.
func matchesIgnorePatterns(rootDir, fullPath string, isDir bool, patterns []string) bool {
	relPath, err := filepath.Rel(rootDir, fullPath)
	if err != nil {
		return false
	}
	relPath = filepath.ToSlash(relPath)
	name := filepath.Base(relPath)

	for _, pattern := range patterns {
		dirOnly := strings.HasSuffix(pattern, "/")
		if dirOnly && !isDir {
			continue
		}
		p := strings.TrimSuffix(pattern, "/")

		if strings.Contains(p, "/") {
			matched, _ := filepath.Match(p, relPath)
			if matched {
				return true
			}
		} else {
			matched, _ := filepath.Match(p, name)
			if matched {
				return true
			}
		}
	}
	return false
}

func fileChecksum(file string) (string, error) {
	f, err := os.Open(file)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := md5.New() // no external actors, so md5 is fine
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}

	return hex.EncodeToString(h.Sum(nil)), nil
}

func isExcluded(kind content.ContentKind, file string) bool {
	switch kind {
	case content.KindPlayground:
		return slices.Contains([]string{"index.md", "manifest.yaml", "manifest.yml"}, file)
	}

	return false
}
