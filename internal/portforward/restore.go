package portforward

import (
	"context"
	"errors"
	"fmt"

	"golang.org/x/sync/errgroup"

	"github.com/iximiuz/labctl/api"
	"github.com/iximiuz/labctl/internal/labcli"
)

// RestoreSavedForwards starts port forwarding for all saved port forwards in the background.
// It returns a channel that will receive the result (nil on success, error on failure).
// The caller can choose to wait on the channel or let it run in the background.
// The SSH key is for the remote forwards of bare machines: they go through the
// machine's own SSH server, as its default user.
func RestoreSavedForwards(
	ctx context.Context,
	client *api.Client,
	playID string,
	sshIdentityFile string,
	out labcli.Outputer,
) (<-chan error, error) {
	// (The machines tell how to forward: a bare one is not tunneled into - see StartForwardings.)
	play, err := client.GetPlay(ctx, playID)
	if err != nil {
		return nil, fmt.Errorf("couldn't get playground: %w", err)
	}

	forwards, err := client.ListPortForwards(ctx, playID)
	if err != nil {
		return nil, fmt.Errorf("couldn't list port forwards: %w", err)
	}

	resultCh := make(chan error, 1)

	if len(forwards) == 0 {
		out.PrintAux("No saved port forwards to restore.\n")
		resultCh <- nil
		return resultCh, nil
	}

	out.PrintAux("Restoring %d port forward(s)...\n", len(forwards))

	// Group forwards by machine
	machineForwards := make(map[string][]ForwardingSpec)
	for _, pf := range forwards {
		spec := PortForwardToSpec(pf)
		machineForwards[pf.Machine] = append(machineForwards[pf.Machine], spec)
	}

	// Start all port forwards in background
	go func() {
		var g errgroup.Group

		for machine, specs := range machineForwards {
			g.Go(func() error {
				user, err := play.ResolveUser(machine, "")
				if err != nil {
					return err
				}

				doneChs, err := StartForwardings(
					ctx, client, play, machine, specs, SSHOptions{User: user, IdentityFile: sshIdentityFile}, out,
				)
				if err != nil {
					return fmt.Errorf("machine %s: %w", machine, err)
				}

				for _, spec := range specs {
					out.PrintAux("Forwarding %s -> %s (machine: %s)\n", spec.LocalAddr(), spec.RemoteAddr(), machine)
				}

				var exitErr error
				for _, ch := range doneChs {
					if err := <-ch; err != nil {
						exitErr = errors.Join(exitErr, err)
					}
				}
				return exitErr
			})
		}

		resultCh <- g.Wait()
	}()

	return resultCh, nil
}
