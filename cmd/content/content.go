package content

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/iximiuz/labctl/content"
	"github.com/iximiuz/labctl/internal/labcli"
)

var _ pflag.Value = (*content.ContentKind)(nil)

func NewCommand(cli labcli.CLI) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "content <create|list|pull|files|sync|rm|feedback|check> <content-name> [flags]",
		Aliases: []string{"c", "contents"},
		Short:   "Author and manage content (challenge, tutorial, course, etc.)",
	}

	cmd.AddCommand(
		newCreateCommand(cli),
		newListCommand(cli),
		newPullCommand(cli),
		newPushCommand(cli),
		newRemoveCommand(cli),
		newFeedbackCommand(cli),
		newCheckCommand(cli),
		newReviewCommand(cli),
	)

	return cmd
}

type DirOptions struct {
	dir string
}

func (o *DirOptions) AddDirFlag(fs *pflag.FlagSet, msg string) {
	if msg == "" {
		msg = "Local directory with content files (default: $CWD/<content-name>)"
	}

	fs.StringVarP(&o.dir, "dir", "d", "", msg)
}

func (o *DirOptions) IsSet() bool {
	return o.dir != ""
}

func (o *DirOptions) ContentDir(name string) (string, error) {
	dir := o.dir
	if dir == "" {
		dir = name
	}

	if abs, err := filepath.Abs(dir); err != nil {
		return "", fmt.Errorf("couldn't get the absolute path of %s: %w", dir, err)
	} else {
		return abs, nil
	}
}

func getContent(
	ctx context.Context,
	cli labcli.CLI,
	kind content.ContentKind,
	name string,
) (content.Content, error) {
	switch kind {
	case content.KindChallenge:
		return cli.Client().GetChallenge(ctx, name)

	case content.KindCourse:
		return cli.Client().GetCourse(ctx, name)

	case content.KindTutorial:
		return cli.Client().GetTutorial(ctx, name)

	case content.KindRoadmap:
		return cli.Client().GetRoadmap(ctx, name)

	case content.KindSkillPath:
		return cli.Client().GetSkillPath(ctx, name)

	case content.KindTraining:
		return cli.Client().GetTraining(ctx, name)

	case content.KindVendor:
		return cli.Client().GetVendor(ctx, name)

	case content.KindBlogPost:
		return cli.Client().GetBlogPost(ctx, name)

	case content.KindShellGym:
		return cli.Client().GetShellGym(ctx, name)

	default:
		return nil, fmt.Errorf("unknown content kind %q", kind)
	}
}
