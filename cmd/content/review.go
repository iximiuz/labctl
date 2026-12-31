package content

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/dustin/go-humanize"
	"github.com/spf13/cobra"

	"github.com/iximiuz/labctl/api"
	"github.com/iximiuz/labctl/content"
	"github.com/iximiuz/labctl/internal/completion"
	"github.com/iximiuz/labctl/internal/labcli"
)

func newReviewCommand(cli labcli.CLI) *cobra.Command {
	cmd := &cobra.Command{
		Use:    "review <list|diff|approve>",
		Short:  "Review the changes authors made to published content (for those who manage the content checks)",
		Hidden: true,
	}
	cmd.AddCommand(
		newReviewListCommand(cli),
		newReviewDiffCommand(cli),
		newReviewApproveCommand(cli),
	)
	return cmd
}

func newReviewListCommand(cli labcli.CLI) *cobra.Command {
	var output string

	cmd := &cobra.Command{
		Use:     "list [flags]",
		Aliases: []string{"ls"},
		Short:   "List the published community content that needs a review, last changed first",
		Long: `List the published community content that needs a review, last changed first.

"changed" content differs from its last approved version. "new" content has no approved
version yet, so it needs a full review.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			changes, err := cli.Client().ListContentChanges(cmd.Context())
			if err != nil {
				return labcli.WrapStatusError(fmt.Errorf("couldn't list the changes: %w", err))
			}
			return labcli.WrapStatusError(printItems(cli, output, changes,
				[]string{"KIND", "NAME", "STATUS", "CHANGED", "VERSION"},
				func(c api.ContentChange) []string {
					return []string{c.Kind, c.Name, c.Status, humanize.Time(c.ChangedAt), fmt.Sprint(c.LiveVersion)}
				}))
		},
	}
	addOutputFlag(cmd.Flags(), &output, "table")
	return cmd
}

func newReviewDiffCommand(cli labcli.CLI) *cobra.Command {
	var output string

	cmd := &cobra.Command{
		Use:               "diff [flags] <kind> <name>",
		Short:             "Show what changed since the last approved version",
		Args:              cobra.ExactArgs(2),
		ValidArgsFunction: completion.ContentArgs(cli),
		RunE: func(cmd *cobra.Command, args []string) error {
			return labcli.WrapStatusError(runReviewDiff(cmd.Context(), cli, args[0], args[1], output))
		},
	}
	cmd.Flags().StringVarP(&output, "output", "o", "text", "Output format: text, yaml, or json")
	return cmd
}

func runReviewDiff(ctx context.Context, cli labcli.CLI, kindArg, name, output string) error {
	var kind content.ContentKind
	if err := kind.Set(kindArg); err != nil {
		return err
	}
	change, err := cli.Client().GetContentChange(ctx, kind.String(), name)
	if err != nil {
		return fmt.Errorf("couldn't get the changes of %s %s: %w", kind, name, err)
	}
	if output != "text" {
		return printItem(cli, output, change)
	}

	cli.PrintOut("%s %s: %s\n", change.Kind, change.Name, change.PageURL)
	cli.PrintOut("Status:   %s\n", change.Status)
	cli.PrintOut("Version:  %d (pushed %s)\n", change.LiveVersion, change.ChangedAt.Format(time.RFC3339))
	if change.ApprovedVersion != 0 {
		cli.PrintOut("Approved: %d (%s)\n", change.ApprovedVersion, change.ApprovedAt.Format(time.RFC3339))
	} else {
		cli.PrintOut("Approved: never - there is nothing to compare with, so all of it needs a review\n")
	}
	if change.PlaygroundStatus != "" && change.PlaygroundStatus != "approved" {
		cli.PrintOut("Runs on playground %s, which needs a review, too (%s)\n", change.Playground, change.PlaygroundStatus)
	}
	for _, dependent := range change.UsedBy {
		cli.PrintOut("Used by:  %s %s\n", dependent.Kind, dependent.Name)
	}

	for _, file := range change.Files {
		// Quoted because the author picks the path, so it can contain escape sequences, too.
		cli.PrintOut("\n%q: %s (%s)\n", file.Path, file.Status, file.Part)
		if file.Diff != "" {
			cli.PrintOut("%s", showControls(file.Diff))
		}
	}

	if change.Status != "approved" {
		cli.PrintAux("\nTo approve this version:\n  labctl content review approve %s %s --version %d\n",
			change.Kind, change.Name, change.LiveVersion)
	}
	return nil
}

// showControls makes the control characters visible. Otherwise, an author could hide a
// change from the reviewer with terminal escape sequences.
func showControls(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r == '\n' || r == '\t' || !unicode.IsControl(r):
			return r
		case r < 0x20:
			return 0x2400 + r // the symbol for it, e.g. ␛
		default:
			return unicode.ReplacementChar
		}
	}, s)
}

func newReviewApproveCommand(cli labcli.CLI) *cobra.Command {
	var version int64

	cmd := &cobra.Command{
		Use:   "approve --version <version> <kind> <name>",
		Short: "Approve the reviewed version of the content",
		Long: `Approve the reviewed version of the content.

The version is the one "labctl content review diff" shows. If the author pushed another
one in the meantime, the command fails and nothing is approved.`,
		Args:              cobra.ExactArgs(2),
		ValidArgsFunction: completion.ContentArgs(cli),
		RunE: func(cmd *cobra.Command, args []string) error {
			var kind content.ContentKind
			if err := kind.Set(args[0]); err != nil {
				return labcli.WrapStatusError(err)
			}
			if version <= 0 {
				return labcli.WrapStatusError(errors.New("--version is required"))
			}
			if err := cli.Client().ApproveContentChange(cmd.Context(), kind.String(), args[1], version); err != nil {
				return labcli.WrapStatusError(fmt.Errorf("couldn't approve %s %s: %w", kind, args[1], err))
			}
			cli.PrintAux("Approved %s %s, version %d\n", kind, args[1], version)
			return nil
		},
	}
	cmd.Flags().Int64Var(&version, "version", 0, "The reviewed version (required)")
	return cmd
}
