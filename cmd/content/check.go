package content

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dustin/go-humanize"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"gopkg.in/yaml.v3"

	"github.com/iximiuz/labctl/api"
	"github.com/iximiuz/labctl/content"
	"github.com/iximiuz/labctl/internal/completion"
	"github.com/iximiuz/labctl/internal/labcli"
)

const checkPollInterval = 3 * time.Second

func newCheckCommand(cli labcli.CLI) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "check <start|list|show|logs|fetch>",
		Short: "Check that content works on the real platform, and see the results of the checks",
		Long: `Check that content works on the real platform, and see the results of the checks.

A check starts the content like a learner would and, if there is a solution, solves it.
Without a solution, it's a "smoke" check: the content starts, but nothing proves that
it can be solved. Authors can check their own content.`,
	}

	cmd.AddCommand(
		newCheckStartCommand(cli),
		newCheckListCommand(cli),
		newCheckBatchesCommand(cli),
		newCheckShowCommand(cli),
		newCheckLogsCommand(cli),
		newCheckFetchCommand(cli),
	)
	return cmd
}

func newCheckStartCommand(cli labcli.CLI) *cobra.Command {
	var (
		region string
		wait   bool
	)

	cmd := &cobra.Command{
		Use:   "start [flags] <kind> <name>",
		Short: "Check a challenge, tutorial, course, lesson, shell gym, or playground now",
		Long: `Check a challenge, tutorial, course, lesson, shell gym, or playground now.

The IDs of the runs are printed to stdout. A course is checked lesson by lesson. The name
of a single lesson is <course>/<module>/<lesson>.`,
		Args:              cobra.ExactArgs(2),
		ValidArgsFunction: completion.ContentArgs(cli),
		RunE: func(cmd *cobra.Command, args []string) error {
			return labcli.WrapStatusError(runCheckStart(cmd.Context(), cli, args[0], args[1], region, wait))
		},
	}
	cmd.Flags().StringVar(&region, "region", "", "Region to check in: eu, am, or ap (default: any)")
	cmd.Flags().BoolVar(&wait, "wait", false, "Wait for the check to finish, and fail if it didn't pass")
	return cmd
}

func runCheckStart(ctx context.Context, cli labcli.CLI, kind, name, region string, wait bool) error {
	kind, err := checkedKind(kind)
	if err != nil {
		return err
	}

	batch, err := cli.Client().StartContentCheck(ctx, kind, name, region)
	if err != nil {
		return fmt.Errorf("couldn't start the check: %w", err)
	}
	for _, run := range batch.Runs {
		cli.PrintAux("Checking %s %s (%s tier): %s\n", run.Kind, run.Name, run.Tier, checkRunURL(cli, run.ID))
		cli.PrintOut("%s\n", run.ID)
	}
	if !wait {
		return nil
	}

	failed := 0
	for _, run := range batch.Runs {
		finished, err := waitCheckRun(ctx, cli, run.ID)
		if err != nil {
			return err
		}
		cli.PrintAux("%s %s (%s tier): %s\n", run.Kind, run.Name, run.Tier, checkOutcome(finished))
		if finished.Status != "passed" && finished.Status != "skipped" {
			failed++
		}
	}
	if failed > 0 {
		return labcli.NewStatusError(1, "%d of %d run(s) didn't pass", failed, len(batch.Runs))
	}
	return nil
}

func waitCheckRun(ctx context.Context, cli labcli.CLI, id string) (*api.ContentCheckRun, error) {
	for {
		run, err := cli.Client().GetContentCheckRun(ctx, id)
		if err != nil {
			return nil, fmt.Errorf("couldn't get run %s: %w", id, err)
		}
		if run.Finished() {
			return run, nil
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(checkPollInterval):
		}
	}
}

func newCheckListCommand(cli labcli.CLI) *cobra.Command {
	var (
		opts   api.ListContentCheckRunsOptions
		batch  string
		output string
	)

	cmd := &cobra.Command{
		Use:               "list [flags] [<kind> [<name>]]",
		Aliases:           []string{"ls"},
		Short:             "List the check runs, newest first",
		Args:              cobra.MaximumNArgs(2),
		ValidArgsFunction: completion.ContentArgs(cli),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				kind, err := checkedKind(args[0])
				if err != nil {
					return labcli.WrapStatusError(err)
				}
				opts.Kind = kind
			}
			if len(args) > 1 {
				opts.Name = args[1]
			}
			return labcli.WrapStatusError(runCheckList(cmd.Context(), cli, opts, batch, output))
		},
	}

	flags := cmd.Flags()
	flags.StringSliceVar(&opts.Status, "status", nil, "Only the runs with this status: queued, running, passed, failed, skipped, or canceled")
	flags.IntVar(&opts.Limit, "limit", 50, "Number of runs to list (at most 200)")
	flags.StringVar(&batch, "batch", "", "Only the runs of this batch (for those who manage the checks)")
	addOutputFlag(flags, &output, "table")
	return cmd
}

func runCheckList(ctx context.Context, cli labcli.CLI, opts api.ListContentCheckRunsOptions, batchID, output string) error {
	var runs []api.ContentCheckRun
	if batchID != "" {
		batch, err := cli.Client().GetContentCheckBatch(ctx, batchID)
		if err != nil {
			return fmt.Errorf("couldn't get the batch: %w", err)
		}
		runs = slices.DeleteFunc(batch.Runs, func(r api.ContentCheckRun) bool {
			return (len(opts.Status) > 0 && !slices.Contains(opts.Status, r.Status)) ||
				(opts.Kind != "" && r.Kind != opts.Kind) || (opts.Name != "" && r.Name != opts.Name)
		})
	} else {
		var err error
		if runs, err = cli.Client().ListContentCheckRuns(ctx, opts); err != nil {
			return fmt.Errorf("couldn't list the runs: %w", err)
		}
	}

	return printItems(cli, output, runs, []string{"RUN ID", "KIND", "NAME", "TIER", "STATUS", "QUEUED", "LABELS", "REASON"},
		func(r api.ContentCheckRun) []string {
			status := r.Status
			if r.Flaky {
				status += " (flaky)"
			}
			if r.Smoke {
				status += " (smoke)"
			}
			return []string{r.ID, r.Kind, r.Name, r.Tier, status, humanize.Time(r.QueuedAt), checkLabels(&r), shorten(checkReason(&r))}
		})
}

func newCheckBatchesCommand(cli labcli.CLI) *cobra.Command {
	var (
		limit  int
		output string
	)

	cmd := &cobra.Command{
		Use:    "batches [flags]",
		Short:  "List the batches of runs, newest first (for those who manage the checks)",
		Hidden: true,
		Args:   cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			batches, err := cli.Client().ListContentCheckBatches(cmd.Context(), limit)
			if err != nil {
				return labcli.WrapStatusError(fmt.Errorf("couldn't list the batches: %w", err))
			}
			return labcli.WrapStatusError(printItems(cli, output, batches,
				[]string{"BATCH ID", "TITLE", "CREATED", "FINISHED", "TOTAL", "PASSED", "FLAKY", "FAILED", "SKIPPED"},
				func(b api.ContentCheckBatch) []string {
					finished := "-"
					if !b.FinishedAt.IsZero() {
						finished = humanize.Time(b.FinishedAt)
					}
					counts := []string{}
					for _, n := range []int{b.Counts.Total, b.Counts.Passed, b.Counts.Flaky, b.Counts.Failed, b.Counts.Skipped} {
						counts = append(counts, fmt.Sprint(n))
					}
					return append([]string{b.ID, b.Title, humanize.Time(b.CreatedAt), finished}, counts...)
				}))
		},
	}
	cmd.Flags().IntVar(&limit, "limit", 20, "Number of batches to list (at most 100)")
	addOutputFlag(cmd.Flags(), &output, "table")
	return cmd
}

func newCheckShowCommand(cli labcli.CLI) *cobra.Command {
	var output string

	cmd := &cobra.Command{
		Use:   "show [flags] <run-id>",
		Short: "Show the outcome of a run, case by case",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			run, err := cli.Client().GetContentCheckRun(cmd.Context(), args[0])
			if err != nil {
				return labcli.WrapStatusError(fmt.Errorf("couldn't get the run: %w", err))
			}
			return labcli.WrapStatusError(printItem(cli, output, run))
		},
	}
	addOutputFlag(cmd.Flags(), &output, "yaml")
	return cmd
}

func newCheckLogsCommand(cli labcli.CLI) *cobra.Command {
	var (
		attempt int
		follow  bool
	)

	cmd := &cobra.Command{
		Use:   "logs [flags] <run-id>",
		Short: "Print the log of a run",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return labcli.WrapStatusError(runCheckLogs(cmd.Context(), cli, args[0], attempt, follow))
		},
	}
	cmd.Flags().IntVar(&attempt, "attempt", 0, "Attempt of a retried run (default: the last one)")
	cmd.Flags().BoolVarP(&follow, "follow", "f", false, "Keep printing until the run finishes")
	return cmd
}

func runCheckLogs(ctx context.Context, cli labcli.CLI, id string, attempt int, follow bool) error {
	for offset := 0; ; {
		// The state goes first, or the lines written in between would be lost.
		run, err := cli.Client().GetContentCheckRun(ctx, id)
		if err != nil {
			return fmt.Errorf("couldn't get the run: %w", err)
		}
		if attempt == 0 {
			attempt = run.Attempt
		}

		log, err := cli.Client().GetContentCheckLog(ctx, id, attempt, offset)
		if err != nil {
			return fmt.Errorf("couldn't get the log: %w", err)
		}
		cli.PrintOut("%s", log)
		offset += len(log)

		if !follow || run.Finished() || run.Attempt > attempt {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(checkPollInterval):
		}
	}
}

func newCheckFetchCommand(cli labcli.CLI) *cobra.Command {
	var (
		dir   string
		batch string
		all   bool
	)

	cmd := &cobra.Command{
		Use:   "fetch [flags] <run-id>",
		Short: "Download everything there is about a run, or about the failed runs of a batch",
		Long: `Download everything there is about a run, or about the failed runs of a batch:

  run.json                       the run (or the batch with all its runs)
  logs/<tier>-<name>.log         the full log of each downloaded run
  artifacts/<tier>-<name>/       its artifacts: task states, outputs of the commands, etc.
  SUMMARY.md                     the failures with their reasons and playground IDs

The artifacts of failed and flaky runs are kept for two weeks (for three days if they are
large), and those of passed runs for three days. The logs are kept for 90 days.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if (len(args) == 0) == (batch == "") {
				return labcli.WrapStatusError(errors.New("either a run ID or --batch is required"))
			}

			var runID string
			if len(args) > 0 {
				runID = args[0]
			}
			return labcli.WrapStatusError(runCheckFetch(cmd.Context(), cli, runID, batch, dir, all))
		},
	}
	cmd.Flags().StringVarP(&dir, "dir", "d", "", "Folder to create (default: ./content-check-<id>)")
	cmd.Flags().StringVar(&batch, "batch", "", "Download the failed runs of this batch")
	cmd.Flags().BoolVar(&all, "all", false, "With --batch: download all the runs, not only the failed and the flaky ones")
	return cmd
}

func runCheckFetch(ctx context.Context, cli labcli.CLI, runID, batchID, dir string, all bool) error {
	var (
		summary any
		runs    []api.ContentCheckRun
	)
	if batchID != "" {
		batch, err := cli.Client().GetContentCheckBatch(ctx, batchID)
		if err != nil {
			return fmt.Errorf("couldn't get the batch: %w", err)
		}
		summary = batch
		for _, run := range batch.Runs {
			if all || run.Status == "failed" || run.Flaky {
				runs = append(runs, run)
			}
		}
	} else {
		run, err := cli.Client().GetContentCheckRun(ctx, runID)
		if err != nil {
			return fmt.Errorf("couldn't get the run: %w", err)
		}
		summary, runs = run, []api.ContentCheckRun{*run}
	}

	if dir == "" {
		dir = "content-check-" + batchID + runID
	}
	if err := os.MkdirAll(filepath.Join(dir, "logs"), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "run.json"), data, 0o644); err != nil {
		return err
	}

	report := &strings.Builder{}
	fmt.Fprintf(report, "# Content check %s\n\n%d run(s) downloaded.\n", batchID+runID, len(runs))
	for i, run := range runs {
		cli.PrintAux("[%d/%d] %s %s (%s tier)\n", i+1, len(runs), run.Kind, run.Name, run.Tier)
		if err := fetchCheckRun(ctx, cli, &run, dir); err != nil {
			return fmt.Errorf("couldn't download run %s: %w", run.ID, err)
		}
		if err := describeCheckRun(report, &run, dir); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "SUMMARY.md"), []byte(report.String()), 0o644); err != nil {
		return err
	}
	cli.PrintOut("%s\n", dir)
	return nil
}

// fetchCheckRun lays out the archive of the run, which has a folder per attempt. The files
// of the last attempt get the plain names, and those of the previous ones a suffix.
func fetchCheckRun(ctx context.Context, cli labcli.CLI, run *api.ContentCheckRun, dir string) error {
	archive, err := cli.Client().GetContentCheckArchive(ctx, run.ID)
	if err != nil {
		return err
	}
	defer archive.Close()

	gz, err := gzip.NewReader(archive)
	if err != nil {
		return err
	}
	reader := tar.NewReader(gz)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		if header.Typeflag != tar.TypeReg || !filepath.IsLocal(header.Name) {
			continue
		}

		folder, file, _ := strings.Cut(header.Name, "/")
		attempt, err := strconv.Atoi(folder)
		if err != nil {
			continue // run.json
		}
		base := checkAttemptBase(run, attempt)

		var target string
		if file == "run.log" {
			target = filepath.Join(dir, "logs", base+".log")
		} else if artifact, ok := strings.CutPrefix(file, "artifacts/"); ok {
			target = filepath.Join(dir, "artifacts", base, filepath.FromSlash(artifact))
		} else {
			continue
		}
		if err := writeCheckFile(target, reader); err != nil {
			return err
		}
	}
}

func writeCheckFile(target string, content io.Reader) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	file, err := os.Create(target)
	if err != nil {
		return err
	}
	_, err = io.Copy(file, content)
	return errors.Join(err, file.Close())
}

func describeCheckRun(w io.Writer, run *api.ContentCheckRun, dir string) error {
	fmt.Fprintf(w, "\n## %s %s (%s tier): %s\n\n", run.Kind, run.Name, run.Tier, checkOutcome(run))
	fmt.Fprintf(w, "- Run: %s, attempt %d, %s\n", run.ID, run.Attempt, run.StartedAt.Format(time.RFC3339))
	if labels := checkLabels(run); labels != "" {
		fmt.Fprintf(w, "- Content: %s\n", labels)
	}
	if run.Region != "" {
		fmt.Fprintf(w, "- Region: %s\n", run.Region)
	}
	if run.Commit != "" {
		fmt.Fprintf(w, "- Solution from labs-content commit: %s\n", run.Commit)
	}
	for attempt := 1; attempt <= run.Attempt; attempt++ {
		if err := describeCheckAttempt(w, path.Join("logs", checkAttemptBase(run, attempt)+".log"), dir); err != nil {
			return err
		}
	}
	return nil
}

func describeCheckAttempt(w io.Writer, logPath, dir string) error {
	log, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(logPath)))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "\nLog: %s\n", logPath)

	var plays, failures []string
	for line := range strings.Lines(string(log)) {
		line = strings.TrimSpace(line)
		if _, rest, ok := strings.Cut(line, "play ID: "); ok {
			plays = append(plays, strings.TrimRight(rest, ")"))
		}
		if strings.Contains(line, "FAIL") || strings.Contains(line, "WARNING") {
			failures = append(failures, line)
		}
	}
	if len(plays) > 0 {
		fmt.Fprintf(w, "Playgrounds: %s\n", strings.Join(plays, ", "))
	}
	if len(failures) > 0 {
		fmt.Fprintf(w, "\n```\n%s\n```\n", strings.Join(failures, "\n"))
	}
	return nil
}

// checkAttemptBase returns the name of the log and of the artifacts folder of the attempt.
func checkAttemptBase(run *api.ContentCheckRun, attempt int) string {
	base := run.Tier + "-" + strings.ReplaceAll(run.Name, "/", ".")
	if attempt != run.Attempt {
		base += fmt.Sprintf(".attempt-%d", attempt)
	}
	return base
}

func checkOutcome(run *api.ContentCheckRun) string {
	outcome := run.Status
	if run.Flaky {
		outcome += " (flaky)"
	}
	if run.Smoke {
		outcome += " (smoke)"
	}
	if reason := checkReason(run); reason != "" {
		outcome += " - " + reason
	}
	return outcome
}

// checkLabels tells what is special about the content: "draft" or "not listed", and its flags ("outdated", etc.).
func checkLabels(run *api.ContentCheckRun) string {
	labels := run.Flags
	if run.Unlisted {
		labels = append([]string{"not listed"}, labels...)
	} else if !run.Published {
		labels = append([]string{"draft"}, labels...)
	}
	return strings.Join(labels, ", ")
}

// checkReason tells what is wrong with the run. A run with warnings can still be a passed one.
func checkReason(run *api.ContentCheckRun) string {
	reasons := run.Warnings
	if run.Reason != "" {
		reasons = append([]string{run.Reason}, reasons...)
	}
	return strings.Join(reasons, "; ")
}

func checkRunURL(cli labcli.CLI, id string) string {
	return cli.Config().BaseURL + "/content-checks/runs/" + id
}

// checkedKind validates the content kind. Unlike for the rest of the content commands, a
// lesson is a kind of its own.
func checkedKind(arg string) (string, error) {
	if arg == "lesson" {
		return arg, nil
	}
	var kind content.ContentKind
	if err := kind.Set(arg); err != nil {
		return "", err
	}
	return kind.String(), nil
}

func addOutputFlag(flags *pflag.FlagSet, output *string, fallback string) {
	formats := "yaml or json"
	if fallback == "table" {
		formats = "table, yaml, or json"
	}
	flags.StringVarP(output, "output", "o", fallback, "Output format: "+formats)
}

func printItem(cli labcli.CLI, output string, item any) error {
	switch output {
	case "json":
		encoder := json.NewEncoder(cli.OutputStream())
		encoder.SetIndent("", "  ")
		return encoder.Encode(item)
	case "yaml":
		encoder := yaml.NewEncoder(cli.OutputStream())
		encoder.SetIndent(2)
		return errors.Join(encoder.Encode(item), encoder.Close())
	default:
		return fmt.Errorf("invalid output format %q", output)
	}
}

func printItems[T any](cli labcli.CLI, output string, items []T, header []string, row func(T) []string) error {
	if output != "table" {
		return printItem(cli, output, items)
	}
	printer := labcli.NewSliceTablePrinter[T, []T](cli.OutputStream(), header, row)
	defer printer.Flush()
	return printer.Print(items)
}

func shorten(text string) string {
	const maxLen = 80
	text, _, _ = strings.Cut(text, "\n")
	if runes := []rune(text); len(runes) > maxLen {
		return string(runes[:maxLen]) + "..."
	}
	return text
}
