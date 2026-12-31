package tutorial

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/iximiuz/labctl/internal/completion"
	"github.com/iximiuz/labctl/internal/labcli"
)

type completeOptions struct {
	tutorial string

	quiet bool
}

func newCompleteCommand(cli labcli.CLI) *cobra.Command {
	var opts completeOptions

	cmd := &cobra.Command{
		Use:   "complete [flags] <tutorial-name>",
		Short: `Mark a tutorial as completed and stop its playground`,
		Long: `Mark a tutorial as completed and stop its playground.

The playground must be running, and if the tutorial has tasks, all of them must be solved.
"labctl tutorial start" stops the playground when its SSH session ends, so complete the
tutorial from another terminal, or start it with --keep-alive.`,
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completion.StartedTutorialNames(cli),
		RunE: func(cmd *cobra.Command, args []string) error {
			cli.SetQuiet(opts.quiet)

			opts.tutorial = args[0]

			return labcli.WrapStatusError(runCompleteTutorial(cmd.Context(), cli, &opts))
		},
	}

	flags := cmd.Flags()

	flags.BoolVarP(
		&opts.quiet,
		"quiet",
		"q",
		false,
		`Do not print any diagnostic messages`,
	)

	return cmd
}

func runCompleteTutorial(ctx context.Context, cli labcli.CLI, opts *completeOptions) error {
	cli.PrintAux("Marking tutorial %s as completed...\n", opts.tutorial)

	tut, err := cli.Client().CompleteTutorial(ctx, opts.tutorial)
	if err != nil {
		return fmt.Errorf("couldn't complete the tutorial: %w", err)
	}

	cli.PrintAux("Tutorial %s has been completed.\n", tut.Name)
	return nil
}
