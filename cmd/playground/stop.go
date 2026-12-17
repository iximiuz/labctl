package playground

import (
	"context"
	"fmt"
	"time"

	"github.com/briandowns/spinner"
	"github.com/spf13/cobra"

	"github.com/iximiuz/labctl/api"
	"github.com/iximiuz/labctl/internal/completion"
	"github.com/iximiuz/labctl/internal/labcli"
)

const stopCommandTimeout = 5 * time.Minute

type stopOptions struct {
	playID string

	grace time.Duration // See gracePeriod

	quiet bool
}

func newStopCommand(cli labcli.CLI) *cobra.Command {
	var opts stopOptions

	cmd := &cobra.Command{
		Use:               "stop [flags] <playground-id>",
		Short:             `Stop a running playground session, preserving its state for future use`,
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completion.ActivePlays(cli),
		RunE: func(cmd *cobra.Command, args []string) error {
			cli.SetQuiet(opts.quiet)

			opts.playID = args[0]

			return labcli.WrapStatusError(runStopPlayground(cmd.Context(), cli, &opts, gracePeriod(cmd, &opts.grace)))
		},
	}

	flags := cmd.Flags()

	addGracePeriodFlag(cmd, &opts.grace)

	flags.BoolVarP(
		&opts.quiet,
		"quiet",
		"q",
		false,
		`Do not print any diagnostic messages`,
	)

	return cmd
}

func runStopPlayground(ctx context.Context, cli labcli.CLI, opts *stopOptions, grace *time.Duration) error {
	cli.PrintAux("Stopping playground %s...\n", opts.playID)

	if _, err := cli.Client().StopPlay(ctx, opts.playID, api.StopOptions{GracePeriod: grace}); err != nil {
		return fmt.Errorf("couldn't stop the playground: %w", err)
	}

	s := spinner.New(spinner.CharSets[38], 300*time.Millisecond)
	s.Writer = cli.AuxStream()
	s.Prefix = "Waiting for playground to stop... "
	s.Start()

	// (The wait for the guests comes on top.)
	ctx, cancel := context.WithTimeout(ctx, stopCommandTimeout+opts.grace)
	defer cancel()

	for ctx.Err() == nil {
		if play, err := cli.Client().GetPlay(ctx, opts.playID); err == nil && !play.IsActive() {
			s.FinalMSG = "Waiting for playground to stop... Done.\n"
			s.Stop()

			return nil
		}

		time.Sleep(2 * time.Second)
	}

	cli.PrintAux("Playground has been stopped.\n")

	return nil
}
