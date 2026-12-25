package labcli

import (
	"context"
	"fmt"
	"time"

	"github.com/briandowns/spinner"

	"github.com/iximiuz/labctl/api"
)

// playPollInterval is a variable only to keep the tests fast.
var playPollInterval = 2 * time.Second

// WaitPlay polls the play until done returns true. It fails when that doesn't
// happen within the timeout, reporting the last seen state of the play. The
// goal completes the "Waiting for playground to ..." message.
func WaitPlay(
	ctx context.Context,
	cli CLI,
	playID string,
	goal string,
	timeout time.Duration,
	done func(*api.Play) bool,
) error {
	message := fmt.Sprintf("Waiting for playground to %s... ", goal)

	s := spinner.New(spinner.CharSets[38], 300*time.Millisecond)
	s.Writer = cli.AuxStream()
	s.Prefix = message
	s.Start()
	defer s.Stop()

	waitCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	var (
		lastState api.PlayState
		lastErr   error
	)
	for {
		play, err := cli.Client().GetPlay(waitCtx, playID)
		if err == nil {
			if done(play) {
				s.FinalMSG = message + "Done.\n"
				return nil
			}
			lastState, lastErr = play.State(), nil

			if lastState != "" {
				s.Lock()
				s.Prefix = fmt.Sprintf("%s(%s) ", message, lastState)
				s.Unlock()
			}
		} else if waitCtx.Err() == nil {
			// Likely transient - keep polling.
			lastErr = err
		}

		select {
		case <-waitCtx.Done():
			// Interrupted by the caller.
			if err := ctx.Err(); err != nil {
				return err
			}

			if lastErr != nil {
				return fmt.Errorf("timed out after %s waiting for playground %s to %s: %w", timeout, playID, goal, lastErr)
			}
			return fmt.Errorf("timed out after %s waiting for playground %s to %s (last seen state: %s)", timeout, playID, goal, lastState)

		case <-time.After(playPollInterval):
		}
	}
}
