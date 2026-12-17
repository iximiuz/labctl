package playground

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/iximiuz/labctl/api"
	"github.com/iximiuz/labctl/internal/completion"
	"github.com/iximiuz/labctl/internal/labcli"
)

func newMachineCommand(cli labcli.CLI) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "machine <reboot|stop|reset|restart|console|journal|start-installer|ssh-key> <playground-id> <machine> [...]",
		Short: "Operate on a single machine of a playground session",
	}

	cmd.AddCommand(
		newMachineRebootCommand(cli),
		newMachineResetCommand(cli),
		newMachineStopCommand(cli),
		newMachineRestartCommand(cli),
		newMachineConsoleCommand(cli),
		newMachineJournalCommand(cli),
		newMachineStartInstallerCommand(cli),
		newMachineSSHKeyCommand(cli),
	)

	return cmd
}

func newMachineRebootCommand(cli labcli.CLI) *cobra.Command {
	var (
		bootImage string
		lsm       string
		grace     time.Duration
	)

	cmd := &cobra.Command{
		Use:   "reboot <playground-id> <machine>",
		Short: "Reboot a machine of a running playground session",
		Args:  cobra.ExactArgs(2),
		ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			switch len(args) {
			case 0:
				return completion.ActivePlays(cli)(cmd, args, toComplete)
			case 1:
				return completion.PlayMachineNames(cli)(cmd, args, toComplete)
			}
			return nil, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return labcli.WrapStatusError(runRebootMachine(cmd.Context(), cli, args[0], args[1], api.BootMachineOptions{
				BootImage:   bootImage,
				LSM:         lsm,
				GracePeriod: gracePeriod(cmd, &grace),
			}))
		},
	}

	addBootImageFlag(cmd, &bootImage)
	addLSMFlag(cmd, &lsm, "Linux Security Module to boot the machine with")
	addGracePeriodFlag(cmd, &grace)

	return cmd
}

func runRebootMachine(ctx context.Context, cli labcli.CLI, playID, machine string, opts api.BootMachineOptions) error {
	cli.PrintAux("Rebooting machine %s of playground %s...\n", machine, playID)

	if _, err := cli.Client().RebootPlayMachine(ctx, playID, machine, opts); err != nil {
		return fmt.Errorf("couldn't reboot the machine: %w", err)
	}

	cli.PrintAux("Machine reboot requested.\n")
	return nil
}

func newMachineResetCommand(cli labcli.CLI) *cobra.Command {
	return &cobra.Command{
		Use:   "reset <playground-id> <machine>",
		Short: "Reset a bare machine of a running playground session (restart it at once, without a graceful shutdown)",
		Args:  cobra.ExactArgs(2),
		ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			switch len(args) {
			case 0:
				return completion.ActivePlays(cli)(cmd, args, toComplete)
			case 1:
				return completion.PlayMachineNames(cli)(cmd, args, toComplete)
			}
			return nil, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return labcli.WrapStatusError(runResetMachine(cmd.Context(), cli, args[0], args[1]))
		},
	}
}

func runResetMachine(ctx context.Context, cli labcli.CLI, playID, machine string) error {
	cli.PrintAux("Resetting machine %s of playground %s...\n", machine, playID)

	if _, err := cli.Client().ResetPlayMachine(ctx, playID, machine); err != nil {
		return fmt.Errorf("couldn't reset the machine: %w", err)
	}

	cli.PrintAux("Machine reset requested.\n")
	return nil
}

func newMachineStopCommand(cli labcli.CLI) *cobra.Command {
	var grace time.Duration

	cmd := &cobra.Command{
		Use:   "stop <playground-id> <machine>",
		Short: "Stop a machine of a running playground session",
		Args:  cobra.ExactArgs(2),
		ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			switch len(args) {
			case 0:
				return completion.ActivePlays(cli)(cmd, args, toComplete)
			case 1:
				return completion.PlayMachineNames(cli)(cmd, args, toComplete)
			}
			return nil, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return labcli.WrapStatusError(runStopMachine(cmd.Context(), cli, args[0], args[1], api.StopOptions{
				GracePeriod: gracePeriod(cmd, &grace),
			}))
		},
	}

	addGracePeriodFlag(cmd, &grace)

	return cmd
}

func runStopMachine(ctx context.Context, cli labcli.CLI, playID, machine string, opts api.StopOptions) error {
	cli.PrintAux("Stopping machine %s of playground %s...\n", machine, playID)

	if _, err := cli.Client().StopPlayMachine(ctx, playID, machine, opts); err != nil {
		return fmt.Errorf("couldn't stop the machine: %w", err)
	}

	cli.PrintAux("Machine stop requested.\n")
	return nil
}

func newMachineRestartCommand(cli labcli.CLI) *cobra.Command {
	var bootImage, lsm string

	cmd := &cobra.Command{
		Use:   "restart <playground-id> <machine>",
		Short: "Restart a previously stopped machine of a running playground session",
		Args:  cobra.ExactArgs(2),
		ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			switch len(args) {
			case 0:
				return completion.ActivePlays(cli)(cmd, args, toComplete)
			case 1:
				return completion.PlayMachineNames(cli)(cmd, args, toComplete)
			}
			return nil, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return labcli.WrapStatusError(runRestartMachine(cmd.Context(), cli, args[0], args[1], api.BootMachineOptions{
				BootImage: bootImage,
				LSM:       lsm,
			}))
		},
	}

	addBootImageFlag(cmd, &bootImage)
	addLSMFlag(cmd, &lsm, "Linux Security Module to boot the machine with")

	return cmd
}

func runRestartMachine(ctx context.Context, cli labcli.CLI, playID, machine string, opts api.BootMachineOptions) error {
	cli.PrintAux("Restarting machine %s of playground %s...\n", machine, playID)

	if _, err := cli.Client().RestartPlayMachine(ctx, playID, machine, opts); err != nil {
		return fmt.Errorf("couldn't restart the machine: %w", err)
	}

	cli.PrintAux("Machine restart requested.\n")
	return nil
}

func newMachineConsoleCommand(cli labcli.CLI) *cobra.Command {
	return &cobra.Command{
		Use:   "console <playground-id> <machine>",
		Short: "Print all serial console files of a machine (one per boot)",
		Args:  cobra.ExactArgs(2),
		ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			switch len(args) {
			case 0:
				return completion.NonDestroyedPlays(cli)(cmd, args, toComplete)
			case 1:
				return completion.PlayMachineNames(cli)(cmd, args, toComplete)
			}
			return nil, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return labcli.WrapStatusError(runMachineConsole(cmd.Context(), cli, args[0], args[1]))
		},
	}
}

func runMachineConsole(ctx context.Context, cli labcli.CLI, playID, machine string) error {
	consoles, err := cli.Client().ListPlayMachineConsoles(ctx, playID, machine)
	if err != nil {
		return fmt.Errorf("couldn't list machine consoles: %w", err)
	}

	for i, name := range consoles {
		if i > 0 {
			cli.PrintOut("\n")
		}
		cli.PrintOut("===== %s =====\n", name)

		content, err := cli.Client().ReadPlayMachineConsole(ctx, playID, machine, name)
		if err != nil {
			return fmt.Errorf("couldn't read machine console %s: %w", name, err)
		}

		cli.PrintOut("%s", content)
		if len(content) > 0 && content[len(content)-1] != '\n' {
			cli.PrintOut("\n")
		}
	}
	return nil
}

type machineJournalOptions struct {
	unit   string
	lines  int
	since  string
	until  string
	cursor string
}

func newMachineJournalCommand(cli labcli.CLI) *cobra.Command {
	var opts machineJournalOptions

	cmd := &cobra.Command{
		Use:   "journal <playground-id> <machine>",
		Short: "Stream a machine's systemd journal (journalctl --follow)",
		Args:  cobra.ExactArgs(2),
		ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			switch len(args) {
			case 0:
				return completion.NonDestroyedPlays(cli)(cmd, args, toComplete)
			case 1:
				return completion.PlayMachineNames(cli)(cmd, args, toComplete)
			}
			return nil, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return labcli.WrapStatusError(runMachineJournal(cmd.Context(), cli, args[0], args[1], &opts))
		},
	}

	flags := cmd.Flags()

	flags.StringVarP(&opts.unit, "unit", "u", "", "Systemd unit to follow (default: the whole journal)")
	flags.IntVarP(&opts.lines, "lines", "n", 0, "Number of past journal lines to show before following (0 = server default)")
	flags.StringVar(&opts.since, "since", "", "Show entries not older than the given time (e.g. -1h, \"2021-01-01 12:00\")")
	flags.StringVar(&opts.until, "until", "", "Show entries not newer than the given time")
	flags.StringVar(&opts.cursor, "cursor", "", "Show entries after the given journal cursor")

	return cmd
}

func runMachineJournal(ctx context.Context, cli labcli.CLI, playID, machine string, opts *machineJournalOptions) error {
	handle, err := cli.Client().RequestPlayJournal(ctx, playID, api.PlayJournalRequest{
		Machine: machine,
		Unit:    opts.unit,
		Lines:   opts.lines,
		Since:   opts.since,
		Until:   opts.until,
		Cursor:  opts.cursor,
	})
	if err != nil {
		return fmt.Errorf("couldn't start the journal stream: %w", err)
	}

	if opts.unit != "" {
		cli.PrintAux("Streaming journal for unit %q on machine %s (Ctrl-C to stop)...\n", opts.unit, machine)
	} else {
		cli.PrintAux("Streaming journal on machine %s (Ctrl-C to stop)...\n", machine)
	}

	if err := cli.Client().StreamPlayJournal(
		ctx,
		handle.URL,
		cli.Config().WebSocketOrigin(),
		cli.OutputStream(),
		cli.ErrorStream(),
	); err != nil {
		return fmt.Errorf("journal stream failed: %w", err)
	}

	return nil
}

func newMachineStartInstallerCommand(cli labcli.CLI) *cobra.Command {
	var (
		reboot     bool
		kernelArgs string
	)

	cmd := &cobra.Command{
		Use:   "start-installer [flags] <playground-id> <machine>",
		Short: "Start the installer of a bare machine (type the boot commands of its image at the boot menu on its console)",
		Args:  cobra.ExactArgs(2),
		ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			switch len(args) {
			case 0:
				return completion.ActivePlays(cli)(cmd, args, toComplete)
			case 1:
				return completion.PlayMachineNames(cli)(cmd, args, toComplete)
			}
			return nil, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return labcli.WrapStatusError(runMachineStartInstaller(cmd.Context(), cli, args[0], args[1], reboot, kernelArgs))
		},
	}

	cmd.Flags().BoolVar(
		&reboot,
		"reboot",
		false,
		`Reboot the machine first, to get back to its boot menu (for a machine that is past it)`,
	)
	cmd.Flags().StringVar(
		&kernelArgs,
		"kernel-args",
		"",
		`Extra kernel arguments for the installer, e.g. for an unattended installation: `+
			`"auto=true priority=critical url=http://<host>/preseed.cfg" (Debian), "inst.ks=http://<host>/ks.cfg" (Fedora, RHEL-likes). `+
			`Typed as they are at the boot loader's command line, so its quoting applies. Not for the BSD images`,
	)

	return cmd
}

func runMachineStartInstaller(ctx context.Context, cli labcli.CLI, playID, machine string, reboot bool, kernelArgs string) error {
	cli.PrintAux("Starting the installer of machine %s of playground %s...\n", machine, playID)

	if _, err := cli.Client().StartPlayMachineInstaller(ctx, playID, machine, reboot, kernelArgs); err != nil {
		return fmt.Errorf("couldn't start the installer: %w", err)
	}

	cli.PrintAux("Installer started - follow it on the machine's serial console (the Console tab of the playground page).\n")
	return nil
}

func newMachineSSHKeyCommand(cli labcli.CLI) *cobra.Command {
	var rotate bool

	cmd := &cobra.Command{
		Use:   "ssh-key [flags] <playground-id> <machine>",
		Short: "Print the public SSH key the web terminals of a bare machine log in with (to authorize it in the machine)",
		Args:  cobra.ExactArgs(2),
		ValidArgsFunction: func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
			switch len(args) {
			case 0:
				return completion.ActivePlays(cli)(cmd, args, toComplete)
			case 1:
				return completion.PlayMachineNames(cli)(cmd, args, toComplete)
			}
			return nil, cobra.ShellCompDirectiveNoFileComp
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			return labcli.WrapStatusError(runMachineSSHKey(cmd.Context(), cli, args[0], args[1], rotate))
		},
	}

	cmd.Flags().BoolVar(
		&rotate,
		"rotate",
		false,
		`Replace the key with a new one first (the terminals stop working until the new key is authorized in the machine)`,
	)

	return cmd
}

func runMachineSSHKey(ctx context.Context, cli labcli.CLI, playID, machine string, rotate bool) error {
	key, err := cli.Client().GetPlayMachineSSHKey(ctx, playID, machine)
	if err != nil {
		return fmt.Errorf("couldn't get the machine's SSH key: %w", err)
	}

	replaced := ""
	if rotate {
		if _, err := cli.Client().RotatePlayMachineSSHKey(ctx, playID, machine); err != nil {
			return fmt.Errorf("couldn't replace the machine's SSH key: %w", err)
		}

		replaced = key
		if key, err = cli.Client().GetPlayMachineSSHKey(ctx, playID, machine); err != nil {
			return fmt.Errorf("couldn't get the machine's new SSH key: %w", err)
		}
	}

	cli.PrintAux("The web terminals of the machine log in with this key. With an SSH server running in the machine, authorize the key in it as the user to log in as:\n\n")
	cli.PrintAux("  mkdir -p ~/.ssh && chmod 700 ~/.ssh && echo '%s' >> ~/.ssh/authorized_keys && chmod 600 ~/.ssh/authorized_keys\n\n", key)
	if replaced != "" {
		// (By its key material - the comment may differ.)
		cli.PrintAux("Then take the replaced key out of the machine (every other machine that has it, a clone of this one, keeps it):\n\n")
		cli.PrintAux("  grep -vF '%s' ~/.ssh/authorized_keys > ~/.ssh/authorized_keys.new; mv ~/.ssh/authorized_keys.new ~/.ssh/authorized_keys && chmod 600 ~/.ssh/authorized_keys\n\n",
			strings.Fields(replaced)[1])
	}

	cli.PrintOut("%s\n", key)
	return nil
}

func addBootImageFlag(cmd *cobra.Command, bootImage *string) {
	cmd.Flags().StringVar(
		bootImage,
		"boot-image",
		"",
		`Boot image (one attached to the bare machine) to boot the machine off this once, instead of its disk`,
	)
}

func addGracePeriodFlag(cmd *cobra.Command, grace *time.Duration) {
	cmd.Flags().DurationVar(
		grace,
		"grace-period",
		0,
		`How long the OS has to shut down on its own after it's asked to (the power button) before the machine is powered off as it is, `+
			`in whole seconds (e.g. "0s", "30s", "5m"; default: a few seconds, or 90s for a bare VM)`,
	)
}

// gracePeriod is the one of the --grace-period flag - nil when the flag is not set.
func gracePeriod(cmd *cobra.Command, grace *time.Duration) *time.Duration {
	if !cmd.Flags().Changed("grace-period") {
		return nil
	}
	return grace
}

func addLSMFlag(cmd *cobra.Command, lsm *string, usage string) {
	cmd.Flags().StringVar(
		lsm,
		"lsm",
		"",
		usage+` (the kernel's lsm= list, e.g. "landlock,lockdown,yama,integrity,apparmor"; "none" for the default list; default: unchanged)`,
	)
}
