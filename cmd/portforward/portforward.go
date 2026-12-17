package portforward

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/spf13/cobra"

	"github.com/iximiuz/labctl/internal/completion"
	"github.com/iximiuz/labctl/internal/labcli"
	"github.com/iximiuz/labctl/internal/portforward"
)

// runRestorePortForwards restores saved port forwards and blocks until done.
func runRestorePortForwards(ctx context.Context, cli labcli.CLI, opts *options) error {
	resultCh, err := portforward.RestoreSavedForwards(ctx, cli.Client(), opts.playID, opts.identityFile, cli)
	if err != nil {
		return err
	}

	return <-resultCh
}

type options struct {
	playID  string
	machine string

	// The remote forwards of a Bare VM go through its own SSH server.
	user         string
	identityFile string

	locals       []string
	localsParsed []portforward.ForwardingSpec

	remotes       []string
	remotesParsed []portforward.ForwardingSpec

	quiet bool

	// New flags
	list    bool
	restore bool
	remove  int
}

// Local port forwarding's possible modes (kinda sorta as in ssh -L):
//   - REMOTE_PORT                                    # binds TARGET_IP:REMOTE_PORT to a random port on localhost
//   - REMOTE_HOST:REMOTE_PORT                        # binds arbitrary REMOTE_HOST:REMOTE_PORT to a random port on localhost
//   - LOCAL_PORT:REMOTE_PORT                         # much like the above form but uses a concrete port on the host system
//   - LOCAL_PORT:REMOTE_HOST:REMOTE_PORT             # the remote host is explicitly specified in addition to the port
//   - LOCAL_HOST:LOCAL_PORT:REMOTE_PORT              # similar to LOCAL_PORT:REMOTE_PORT but LOCAL_HOST is used instead of 127.0.0.1
//   - LOCAL_HOST:LOCAL_PORT:REMOTE_HOST:REMOTE_PORT  # the most explicit form

func NewCommand(cli labcli.CLI) *cobra.Command {
	opts := options{
		remove: -1, // -1 means not set
	}

	cmd := &cobra.Command{
		Use:               "port-forward <playground> [-m machine] -L [LOCAL:]REMOTE [-L ...] | --list | --restore | --remove <index>",
		Short:             `Forward one or more local or remote ports to a running playground`,
		ValidArgsFunction: completion.ActivePlays(cli),
		Long: `Forward one or more local or remote ports to / from a running playground.

While the implementation differs significantly, the behavior and semantic of the command
are similar to SSH local (-L) and remote (-R) port forwarding. The word "local" always
refers to the labctl side. The word "remote" always refers to the target playground side.

The command also supports managing "should be forwarded" ports:
  --list     List all "should be forwarded" ports (from the playground's config and previous forward attempts)
  --restore  Forward all "should be forwarded" ports (from the playground's config and previous forward attempts)
  --remove   Remove a "should be forwarded" port from the playground's config by its index (0-based)

When using -L|-R flags, port forwards are automatically saved to the playground's config for later restoration.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.playID = args[0]
			cli.SetQuiet(opts.quiet)

			if opts.identityFile == "" {
				opts.identityFile = cli.Config().SSHIdentityFile
			}

			// Handle list mode
			if opts.list {
				return labcli.WrapStatusError(runListPortForwards(cmd.Context(), cli, &opts))
			}

			// Handle remove mode
			if opts.remove >= 0 {
				return labcli.WrapStatusError(runRemovePortForward(cmd.Context(), cli, &opts))
			}

			// Handle restore mode
			if opts.restore {
				return labcli.WrapStatusError(runRestorePortForwards(cmd.Context(), cli, &opts))
			}

			// Regular port forwarding mode
			if len(opts.locals)+len(opts.remotes) == 0 {
				return labcli.NewStatusError(1, "at least one -L or -R flag must be provided (or use --list, --restore, --remove)")
			}

			for _, local := range opts.locals {
				parsed, err := portforward.ParseLocal(local)
				if err != nil {
					return labcli.NewStatusError(1, "invalid local port forwarding spec: %s", local)
				}
				opts.localsParsed = append(opts.localsParsed, parsed)
			}

			for _, remote := range opts.remotes {
				parsed, err := portforward.ParseRemote(remote)
				if err != nil {
					return labcli.NewStatusError(1, "invalid remote port forwarding spec: %s", remote)
				}
				opts.remotesParsed = append(opts.remotesParsed, parsed)
			}

			return labcli.WrapStatusError(runPortForward(cmd.Context(), cli, &opts))
		},
	}

	flags := cmd.Flags()

	flags.StringVarP(
		&opts.machine,
		"machine",
		"m",
		"",
		`Target machine (default: the first machine in the playground)`,
	)
	flags.StringSliceVarP(
		&opts.locals,
		"local",
		"L",
		nil,
		`Local port forwarding in the form [[LOCAL_HOST:]LOCAL_PORT:][REMOTE_HOST:]REMOTE_PORT`,
	)
	flags.StringSliceVarP(
		&opts.remotes,
		"remote",
		"R",
		nil,
		`Remote port forwarding in the form [REMOTE_HOST:]REMOTE_PORT:LOCAL_HOST:LOCAL_PORT`,
	)
	flags.StringVarP(
		&opts.user,
		"user",
		"u",
		"",
		`SSH user for the remote forwards of a Bare VM - they go through its own SSH server (default: the machine's default login user)`,
	)
	flags.StringVarP(
		&opts.identityFile,
		"identity-file",
		"i",
		"",
		`SSH private key for the remote forwards of a Bare VM, authorized in it by you (default: the labctl's own key)`,
	)
	flags.BoolVarP(
		&opts.quiet,
		"quiet",
		"q",
		false,
		`Suppress verbose output`,
	)
	flags.BoolVar(
		&opts.list,
		"list",
		false,
		`List the "should be forwarded" ports (from the playground's config and previous forward attempts)`,
	)
	flags.BoolVar(
		&opts.restore,
		"restore",
		false,
		`Forward all "should be forwarded" ports (from the playground's config and previous forward attempts)`,
	)
	flags.IntVar(
		&opts.remove,
		"remove",
		-1,
		`Remove a "should be forwarded" port from the playground's config by index (0-based)`,
	)

	return cmd
}

func runListPortForwards(ctx context.Context, cli labcli.CLI, opts *options) error {
	forwards, err := cli.Client().ListPortForwards(ctx, opts.playID)
	if err != nil {
		return fmt.Errorf("couldn't list port forwards: %w", err)
	}

	if len(forwards) == 0 {
		cli.PrintAux("No saved port forwards found.\n")
		return nil
	}

	cli.PrintAux("Saved port forwards:\n")
	for i, pf := range forwards {
		localPart := ""
		if pf.LocalHost != "" || pf.LocalPort > 0 {
			if pf.LocalHost != "" {
				localPart = pf.LocalHost
			}
			if pf.LocalPort > 0 {
				if localPart != "" {
					localPart += ":"
				}
				localPart += strconv.Itoa(pf.LocalPort)
			}
			localPart += " -> "
		}

		remotePart := ""
		if pf.RemoteHost != "" {
			remotePart = pf.RemoteHost + ":"
		}
		if pf.RemotePort > 0 {
			remotePart += strconv.Itoa(pf.RemotePort)
		}

		kindLabel := pf.Kind
		if kindLabel == "" {
			kindLabel = "local"
		}

		cli.PrintAux("  [%d] %s (%s): %s%s\n", i, pf.Machine, kindLabel, localPart, remotePart)
	}

	return nil
}

func runRemovePortForward(ctx context.Context, cli labcli.CLI, opts *options) error {
	if err := cli.Client().RemovePortForward(ctx, opts.playID, opts.remove); err != nil {
		return fmt.Errorf("couldn't remove port forward: %w", err)
	}

	cli.PrintAux("Port forward at index %d removed.\n", opts.remove)
	return nil
}

func runPortForward(ctx context.Context, cli labcli.CLI, opts *options) error {
	p, err := cli.Client().GetPlay(ctx, opts.playID)
	if err != nil {
		return fmt.Errorf("couldn't get playground: %w", err)
	}

	if opts.machine, err = p.ResolveMachine(opts.machine); err != nil {
		return err
	}
	if opts.user, err = p.ResolveUser(opts.machine, opts.user); err != nil {
		return err
	}

	allSpecs := []portforward.ForwardingSpec{}
	allSpecs = append(allSpecs, opts.localsParsed...)
	allSpecs = append(allSpecs, opts.remotesParsed...)

	// (Before anything is saved: a forward that can't be is refused right here.)
	doneChs, err := portforward.StartForwardings(
		ctx, cli.Client(), p, opts.machine, allSpecs,
		portforward.SSHOptions{User: opts.user, IdentityFile: opts.identityFile},
		cli,
	)
	if err != nil {
		return err
	}

	// Save port forwards to play's config
	for _, spec := range allSpecs {
		pf, err := spec.ToPortForward(opts.machine)
		if err != nil {
			return fmt.Errorf("couldn't convert port forwarding spec to API port forward model: %w", err)
		}
		if err := cli.Client().AddPortForward(ctx, p.ID, *pf); err != nil {
			cli.PrintErr("Warning: couldn't save port forward: %v\n", err)
		}
	}

	for _, spec := range opts.localsParsed {
		cli.PrintAux("Forwarding %s (local) -> %s (remote)\n", spec.LocalAddr(), spec.RemoteAddr())
	}
	for _, spec := range opts.remotesParsed {
		cli.PrintAux("Forwarding %s (remote) -> %s (local)\n", spec.RemoteAddr(), spec.LocalAddr())
	}

	var exitErr error
	for _, ch := range doneChs {
		if err := <-ch; err != nil {
			cli.PrintErr("Tunnel error: %v", err)
			exitErr = errors.Join(exitErr, err)
		}
	}

	return exitErr
}
