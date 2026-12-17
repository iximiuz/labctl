package playground

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/briandowns/spinner"
	"github.com/spf13/cobra"

	"github.com/iximiuz/labctl/api"
	"github.com/iximiuz/labctl/cmd/ssh"
	"github.com/iximiuz/labctl/cmd/sshproxy"
	"github.com/iximiuz/labctl/internal/browser"
	"github.com/iximiuz/labctl/internal/completion"
	"github.com/iximiuz/labctl/internal/ide"
	"github.com/iximiuz/labctl/internal/labcli"
	"github.com/iximiuz/labctl/internal/portforward"
	"github.com/iximiuz/labctl/internal/safety"
)

const startPlaygroundTimeout = 10 * time.Minute

type startOptions struct {
	playground string
	machine    string
	user       string
	title      string

	file string
	open bool
	ssh  bool
	ide  string

	skipWaitRunning bool
	skipWaitReady   bool
	skipWaitInit    bool

	withPortForwards bool

	forwardAgent bool

	safetyDisclaimerConsent bool

	asFreeTierUser bool

	backend    string
	lsm        string
	selinux    string
	lockdown   string
	nestedVirt bool

	initConditions map[string]string

	quiet bool
}

func newStartCommand(cli labcli.CLI) *cobra.Command {
	var opts startOptions

	cmd := &cobra.Command{
		Use:               "start [flags] <playground-name>",
		Short:             `Start a new playground session, possibly opening it in a browser`,
		Args:              cobra.MaximumNArgs(1),
		ValidArgsFunction: completion.PlaygroundNames(cli),
		RunE: func(cmd *cobra.Command, args []string) error {
			cli.SetQuiet(opts.quiet)

			if len(args) == 0 {
				return labcli.NewStatusError(1,
					"playground name is required\n\nAvailable playgrounds:\n%s",
					listKnownPlaygrounds(cmd.Context(), cli))
			}

			if cmd.Flags().Changed("ide") && opts.ide == "" {
				opts.ide = ide.VSCode
			}

			if opts.ide != "" && opts.ssh {
				return labcli.NewStatusError(1, "can't use --ide and --ssh flags at the same time")
			}

			if opts.backend != "" && opts.file != "" {
				return labcli.NewStatusError(1, "can't use --backend and --file flags at the same time")
			}

			if opts.backend != "" && !api.IsValidMachineBackend(api.MachineBackend(opts.backend)) {
				return labcli.NewStatusError(1, "unsupported backend %q (supported: %v)", opts.backend, api.MachineBackends)
			}

			if (opts.lsm != "" || opts.selinux != "" || opts.lockdown != "") && opts.file != "" {
				return labcli.NewStatusError(1, "can't use --lsm, --selinux, or --lockdown and --file flags at the same time")
			}

			if opts.nestedVirt && opts.file != "" {
				return labcli.NewStatusError(1, "can't use --nested-virt and --file flags at the same time")
			}

			opts.playground = args[0]

			return labcli.WrapStatusError(runStartPlayground(cmd.Context(), cli, &opts))
		},
	}

	flags := cmd.Flags()

	flags.StringVarP(
		&opts.file,
		"file",
		"f",
		"",
		`Path to a manifest file with playground configuration (machines, tabs, custom init tasks, etc.)`,
	)
	flags.StringVarP(
		&opts.machine,
		"machine",
		"m",
		"",
		`SSH into the machine with the given name (requires --ssh flag, default to the first machine)`,
	)
	flags.StringVarP(
		&opts.user,
		"user",
		"u",
		"",
		`SSH user (default: the machine's default login user)`,
	)
	flags.StringVar(
		&opts.title,
		"title",
		"",
		`Title string which once set can be used to restart, stop and ssh into`,
	)
	flags.BoolVarP(
		&opts.open,
		"open",
		"o",
		false,
		`Open the playground page in a browser`,
	)
	flags.BoolVar(
		&opts.ssh,
		"ssh",
		false,
		`SSH into the playground immediately after it's started`,
	)
	flags.StringVar(
		&opts.ide,
		"ide",
		"",
		fmt.Sprintf(`Open the playground in the IDE by specifying the IDE name (supported: %s)`, ide.SupportedList()),
	)
	flags.BoolVar(
		&opts.asFreeTierUser,
		"as-free-tier-user",
		false,
		`Run this playground as a free tier user (handy for testing that the playground works on all tiers)`,
	)
	flags.BoolVar(
		&opts.safetyDisclaimerConsent,
		"safety-disclaimer-consent",
		false,
		`Acknowledge the safety disclaimer`,
	)
	flags.BoolVar(
		&opts.skipWaitRunning,
		"skip-wait-running",
		false,
		`Skip waiting for all playground machines to reach the RUNNING state`,
	)
	flags.BoolVar(
		&opts.skipWaitReady,
		"skip-wait-ready",
		false,
		`Skip waiting for all playground machines to become ready (reachable via SSH)`,
	)
	flags.BoolVar(
		&opts.skipWaitInit,
		"skip-wait-init",
		false,
		`Skip waiting for the playground initialization (useful for debugging)`,
	)
	flags.BoolVarP(
		&opts.quiet,
		"quiet",
		"q",
		false,
		`Only print playground's ID`,
	)
	flags.BoolVar(
		&opts.forwardAgent,
		"forward-agent",
		false,
		`INSECURE: Forward the SSH agent to the playground VM (use at your own risk)`,
	)
	flags.StringToStringVarP(
		&opts.initConditions,
		"init-condition",
		"i",
		nil,
		`Set init conditions as key-value pairs (can be used multiple times)`,
	)
	flags.StringVar(
		&opts.backend,
		"backend",
		"",
		fmt.Sprintf(`Use the specified backend for all playground VMs (supported: %v)`, api.MachineBackends),
	)
	addLSMFlag(cmd, &opts.lsm, "Linux Security Modules to boot all playground VMs with")
	flags.StringVar(
		&opts.selinux,
		"selinux",
		"",
		`SELinux mode of all playground VMs that boot with selinux in the lsm list (permissive or enforcing)`,
	)
	flags.StringVar(
		&opts.lockdown,
		"lockdown",
		"",
		`Kernel lockdown mode to boot all playground VMs with (integrity or confidentiality)`,
	)
	flags.BoolVar(
		&opts.nestedVirt,
		"nested-virt",
		false,
		`Let all playground VMs run VMs of their own (exposes /dev/kvm in the guest)`,
	)
	flags.BoolVar(
		&opts.withPortForwards,
		"with-port-forwards",
		false,
		`Automatically forward ports specified in the playground's config`,
	)

	return cmd
}

func runStartPlayground(ctx context.Context, cli labcli.CLI, opts *startOptions) error {
	var err error
	opts.safetyDisclaimerConsent, err = showSafetyDisclaimerIfNeeded(ctx, opts.playground, cli, opts.safetyDisclaimerConsent)
	if err != nil {
		return err
	}

	// Parse manifest file if provided
	var manifest *api.PlaygroundManifest
	if opts.file != "" {
		manifest, err = readManifestFile(opts.file)
		if err != nil {
			return fmt.Errorf("couldn't read manifest file: %w", err)
		}
	}

	// Build CreatePlay request
	req := api.CreatePlayRequest{
		Playground:              opts.playground,
		InitConditions:          opts.initConditions,
		SafetyDisclaimerConsent: opts.safetyDisclaimerConsent,
		AsFreeTierUser:          opts.asFreeTierUser,
	}

	// Add manifest fields if available
	if manifest != nil {
		req.Tabs = manifest.Playground.Tabs
		req.Networks = manifest.Playground.Networks
		req.Machines = manifest.Playground.Machines
		req.StartupFiles = manifest.Playground.StartupFiles
		if len(manifest.Playground.InitTasks) > 0 {
			req.InitTasks = manifest.Playground.InitTasks
		}
	}

	// Override backend, LSM (and its modes), and/or nested virtualization for all machines if requested
	if opts.backend != "" || opts.lsm != "" || opts.selinux != "" || opts.lockdown != "" || opts.nestedVirt {
		playground, err := cli.Client().GetPlayground(ctx, opts.playground, nil)
		if err != nil {
			return fmt.Errorf("couldn't get the playground: %w", err)
		}

		machines := make([]api.PlaygroundMachine, len(playground.Machines))
		copy(machines, playground.Machines)
		for i := range machines {
			if opts.backend != "" {
				machines[i].Backend = api.MachineBackend(opts.backend)
			}
			machines[i].Kernel = kernelWithLSM(machines[i].Kernel, opts.lsm, opts.selinux, opts.lockdown)
			if opts.nestedVirt {
				machines[i].NestedVirt = true
			}
		}
		req.Machines = machines
	}

	play, err := cli.Client().CreatePlay(ctx, req)
	if err != nil {
		return fmt.Errorf("couldn't start the playground: %w", err)
	}

	// (A bare machine is as good as any other: the SSH server is its own, and the labctl's key is its user's to authorize.)
	if opts.ssh || opts.ide != "" {
		if opts.machine, err = play.ResolveMachine(opts.machine); err != nil {
			return err
		}
		if opts.user, err = play.ResolveUser(opts.machine, opts.user); err != nil {
			return err
		}
	}

	cli.PrintAux("New %s playground started with ID %s\n", opts.playground, play.ID)

	// set a title, this should be a non-failure causing request by default
	if opts.title != "" {
		var playResponse *api.Play
		playResponse, err = cli.Client().SetPlayTitle(ctx, play.ID, opts.title)
		if err != nil {
			cli.PrintAux(fmt.Sprintf("Unable to set title: %s, exception: %s\n", opts.title, err.Error()))
		} else {
			cli.PrintAux(fmt.Sprintf("Title set: %s\n", playResponse.Title))
		}
	}

	if opts.open {
		browser.OpenWithFallbackMessage(cli, play.PageURL)
	}

	if opts.ide != "" {
		return sshproxy.RunSSHProxy(ctx, cli, &sshproxy.Options{
			PlayID:  play.ID,
			Machine: opts.machine,
			User:    opts.user,
			IDE:     opts.ide,
		})
	}

	if opts.skipWaitRunning {
		cli.PrintAux("WARNING: Not waiting for all playground machines to reach the RUNNING state...\n")
	}
	if opts.skipWaitReady {
		cli.PrintAux("WARNING: Not waiting for all playground machines to become ready...\n")
	}
	if opts.skipWaitInit {
		cli.PrintAux("WARNING: Not waiting for the playground initialization tasks to complete...\n")
	}

	waitInit := !opts.skipWaitInit && len(play.Tasks) > 0
	waitRunning := !opts.skipWaitRunning
	waitReady := !opts.skipWaitReady

	if waitRunning || waitReady || waitInit {
		playConn := api.NewPlayConn(ctx, play, cli.Client(), cli.Config().WebSocketOrigin())
		if err := playConn.Start(); err != nil {
			return fmt.Errorf("couldn't start play connection: %w", err)
		}
		defer playConn.Close()

		if waitRunning {
			spin := spinner.New(spinner.CharSets[38], 300*time.Millisecond)
			spin.Writer = cli.AuxStream()
			if err := playConn.WaitMachinesRunning(startPlaygroundTimeout, spin); err != nil {
				return fmt.Errorf("couldn't wait for the playground machines to start: %w", err)
			}
		}

		if waitReady {
			spin := spinner.New(spinner.CharSets[38], 300*time.Millisecond)
			spin.Writer = cli.AuxStream()
			if err := playConn.WaitMachinesReady(startPlaygroundTimeout, spin); err != nil {
				return fmt.Errorf("couldn't wait for the playground machines to become ready: %w", err)
			}
		}

		if waitInit {
			spin := spinner.New(spinner.CharSets[38], 300*time.Millisecond)
			spin.Writer = cli.AuxStream()
			if err := playConn.WaitPlayReady(startPlaygroundTimeout, spin); err != nil {
				return fmt.Errorf("playground initialization failed: %w", err)
			}
		}
	}

	// Start port forwarding if requested.
	// If combined with --ide or --ssh, run in background; otherwise block.
	var portForwardErrCh <-chan error
	if opts.withPortForwards {
		var err error
		portForwardErrCh, err = portforward.RestoreSavedForwards(ctx, cli.Client(), play.ID, cli.Config().SSHIdentityFile, cli)
		if err != nil {
			return err
		}
	}

	if opts.ssh {
		cli.PrintAux("SSH-ing into %s machine...\n", opts.machine)

		sess, errCh, err := ssh.StartSSHSession(ctx, cli, play, opts.machine, opts.user, nil, opts.forwardAgent)
		if err != nil {
			return fmt.Errorf("couldn't start SSH session: %w", err)
		}

		if err := <-errCh; err != nil {
			return fmt.Errorf("SSH session error: %w", err)
		}

		if err := sess.Wait(); err != nil {
			slog.Debug("SSH session wait said: " + err.Error())
		}

		return nil
	}

	cli.PrintOut("%s\n", play.ID)

	// If only --with-port-forwards was provided (no --ide or --ssh), wait for it
	if portForwardErrCh != nil {
		return <-portForwardErrCh
	}

	return nil
}

// kernelWithLSM returns a copy of the kernel with the --lsm ("none" stands for
// the default list), --selinux, and --lockdown values applied; empty values change nothing.
func kernelWithLSM(kernel *api.MachineKernel, lsm, selinux, lockdown string) *api.MachineKernel {
	updated := api.MachineKernel{}
	if kernel != nil {
		updated = *kernel
	}

	if lsm == "none" {
		updated.LSM = ""
	} else if lsm != "" {
		updated.LSM = lsm
	}
	if selinux != "" {
		updated.SELinux = selinux
	}
	if lockdown != "" {
		updated.Lockdown = lockdown
	}

	// The API takes no empty kernel - none at all stands for the defaults.
	if updated == (api.MachineKernel{}) {
		return nil
	}

	return &updated
}

func listKnownPlaygrounds(ctx context.Context, cli labcli.CLI) string {
	playgrounds, err := cli.Client().ListPlaygrounds(ctx, nil)
	if err != nil {
		cli.PrintErr("Couldn't list known playgrounds: %v\n", err)
		return ""
	}

	var res []string
	for _, p := range playgrounds {
		res = append(res, fmt.Sprintf("  - %s - %s", p.Name, p.Description))
	}

	return strings.Join(res, "\n")
}

func showSafetyDisclaimerIfNeeded(ctx context.Context, playgroundName string, cli labcli.CLI, consent bool) (bool, error) {
	if consent {
		return true, nil
	}

	playground, err := cli.Client().GetPlayground(ctx, playgroundName, nil)
	if err != nil {
		return false, fmt.Errorf("couldn't get the playground: %w", err)
	}

	if playground.Owner == "" { // official playgrounds don't need consent
		return true, nil
	}

	me, err := cli.Client().GetMe(ctx)
	if err != nil {
		return false, fmt.Errorf("couldn't get the current user info: %w", err)
	}

	if me.ID == playground.Owner {
		return true, nil
	}

	return safety.ShowSafetyDisclaimer(cli)
}
