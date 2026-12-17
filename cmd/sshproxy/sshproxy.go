package sshproxy

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os/exec"
	"runtime"
	"strings"

	"github.com/spf13/cobra"

	"github.com/iximiuz/labctl/internal/completion"
	"github.com/iximiuz/labctl/internal/ide"
	"github.com/iximiuz/labctl/internal/labcli"
	"github.com/iximiuz/labctl/internal/portforward"
)

type Options struct {
	PlayID  string
	Machine string
	User    string
	Address string

	// IdentityFile is the SSH private key to connect through the proxy with
	// (default: the labctl's own key).
	IdentityFile string

	IDE   string
	Quiet bool

	WithProxy func(ctx context.Context, info *SSHProxyInfo) error
}

func NewCommand(cli labcli.CLI) *cobra.Command {
	var opts Options

	cmd := &cobra.Command{
		Use:               "ssh-proxy [flags] <playground-id>",
		Short:             `Start SSH proxy to the playground's machine`,
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completion.ActivePlays(cli),
		RunE: func(cmd *cobra.Command, args []string) error {
			cli.SetQuiet(opts.Quiet)

			opts.PlayID = args[0]

			if cmd.Flags().Changed("ide") && opts.IDE == "" {
				opts.IDE = ide.VSCode
			}

			if opts.Address != "" && strings.Count(opts.Address, ":") != 1 {
				return fmt.Errorf("invalid address %q", opts.Address)
			}

			return labcli.WrapStatusError(RunSSHProxy(cmd.Context(), cli, &opts))
		},
	}

	flags := cmd.Flags()

	flags.StringVarP(
		&opts.Machine,
		"machine",
		"m",
		"",
		`Target machine (default: the first machine in the playground)`,
	)
	flags.StringVar(
		&opts.User,
		"user",
		"",
		`Login user (default: the machine's default login user)`,
	)
	flags.StringVar(
		&opts.Address,
		"address",
		"",
		`Local address to map to the machine's SSHD port (default: 'localhost:<random port>')`,
	)
	flags.StringVarP(
		&opts.IdentityFile,
		"identity-file",
		"i",
		"",
		`SSH private key to connect with (default: the labctl's own key). Its public key (the .pub file next to it) `+
			`gets authorized in the machine automatically - except for Bare VMs, where it's on you`,
	)
	flags.StringVar(
		&opts.IDE,
		"ide",
		"",
		fmt.Sprintf(`[DEPRECATED: Use the "labctl ide" command instead] Open the playground in the IDE by specifying the IDE name (supported: %s)`, ide.SupportedList()),
	)
	flags.BoolVarP(
		&opts.Quiet,
		"quiet",
		"q",
		false,
		`Quiet mode (don't print any messages except errors)`,
	)

	return cmd
}

type SSHProxyInfo struct {
	User         string
	Machine      string
	ProxyHost    string
	ProxyPort    string
	IdentityFile string
}

func RunSSHProxy(ctx context.Context, cli labcli.CLI, opts *Options) error {
	p, err := cli.Client().GetPlay(ctx, opts.PlayID)
	if err != nil {
		return fmt.Errorf("couldn't get playground: %w", err)
	}

	if opts.Machine, err = p.ResolveMachine(opts.Machine); err != nil {
		return err
	}
	if opts.User, err = p.ResolveUser(opts.Machine, opts.User); err != nil {
		return err
	}
	if opts.IdentityFile == "" {
		opts.IdentityFile = cli.Config().SSHIdentityFile
	}

	var (
		localPort  = portStr(opts.Address)
		localHost  = hostStr(opts.Address)
		remotePort = "22"
	)

	pf, err := portforward.ForwardingSpec{
		Kind:       "local",
		LocalHost:  localHost,
		LocalPort:  localPort,
		RemotePort: remotePort,
	}.ToPortForward(opts.Machine)
	if err != nil {
		return fmt.Errorf("couldn't convert port forwarding spec to API port forward model: %w", err)
	}
	if err := cli.Client().AddPortForward(ctx, p.ID, *pf); err != nil {
		cli.PrintErr("Warning: couldn't save port forward: %v\n", err)
	}

	// The proxy is a relay to the machine's own SSH server - so it works for
	// bare machines too (with a key that their user has authorized there).
	relay, err := portforward.StartSSHRelay(
		ctx, cli.Client(), p, opts.Machine,
		portforward.SSHOptions{User: opts.User, IdentityFile: opts.IdentityFile},
		cli,
	)
	if err != nil {
		return fmt.Errorf("couldn't reach the machine: %w", err)
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	status, err := relay.StartForwarding(ctx, net.JoinHostPort(localHost, localPort))
	if err != nil {
		return fmt.Errorf("couldn't start SSH proxy: %w", err)
	}
	go func() {
		if err := <-status; err != nil {
			slog.Debug("SSH proxy exited with error", "error", err.Error())
		}
	}()

	if ide.IsSupported(opts.IDE) {
		cli.PrintAux("Opening the playground in the IDE...\n")

		if err := ide.EnsureInstalled(opts.IDE); err != nil {
			return err
		}

		// Hack: SSH into the playground first - otherwise, the IDE may fail to connect for some reason.
		warmup := exec.Command("ssh",
			"-o", "UserKnownHostsFile=/dev/null",
			"-o", "StrictHostKeyChecking=no",
			"-o", "IdentitiesOnly=yes",
			"-o", "PreferredAuthentications=publickey",
			"-i", opts.IdentityFile,
			fmt.Sprintf("ssh://%s@%s:%s", opts.User, localHost, localPort),
		)
		warmup.Run()

		args := ide.LaunchArgs(opts.IDE, opts.User, localHost, localPort, ide.UserHomeDir(opts.User))
		if err := ide.Command(ctx, opts.IDE, args).Run(); err != nil {
			return fmt.Errorf("couldn't open the IDE: %w", err)
		}
	} else if opts.IDE != "" {
		cli.PrintErr("Unsupported IDE (skipping IDE connection): %q\n", opts.IDE)
	}

	if !opts.Quiet {
		cli.PrintAux("SSH proxy is running on %s\n", localPort)
		cli.PrintAux(
			"\n# Connect from the terminal:\nssh -i %s ssh://%s@%s:%s\n",
			opts.IdentityFile, opts.User, localHost, localPort,
		)
		cli.PrintAux(
			"\n# Copy a file from/to the machine using scp:\nscp -i %s -P %s %s@%s:path/to/file .\n",
			opts.IdentityFile, localPort, opts.User, localHost,
		)

		cli.PrintAux("\n# For better experience, add the following to your ~/.ssh/config:\n")
		cli.PrintAux("Host localhost 127.0.0.1 ::1\n")
		cli.PrintAux("  IdentityFile %s\n", opts.IdentityFile)
		cli.PrintAux("  AddKeysToAgent yes\n")
		if runtime.GOOS == "darwin" {
			cli.PrintAux("  UseKeychain yes\n")
		}
		cli.PrintAux("  StrictHostKeyChecking no\n")
		cli.PrintAux("  UserKnownHostsFile /dev/null\n\n")

		cli.PrintAux("\nPress Ctrl+C to stop\n")
	}

	if opts.WithProxy != nil {
		info := &SSHProxyInfo{
			User:         opts.User,
			Machine:      opts.Machine,
			ProxyHost:    localHost,
			ProxyPort:    localPort,
			IdentityFile: opts.IdentityFile,
		}
		if err := opts.WithProxy(ctx, info); err != nil {
			return fmt.Errorf("proxy callback failed: %w", err)
		}
	} else {
		// Wait for ctrl+c
		<-ctx.Done()
	}

	return nil
}

func portStr(address string) string {
	if address == "" {
		return portforward.RandomLocalPort()
	}

	if address[0] == ':' {
		return address[1:]
	}

	return strings.Split(address, ":")[1]
}

func hostStr(address string) string {
	if address == "" {
		return "127.0.0.1"
	}

	if address[0] == ':' {
		return "127.0.0.1"
	}

	return strings.Split(address, ":")[0]
}
