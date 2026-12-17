package ssh

import (
	"context"
	"fmt"
	"log/slog"
	"strings"

	"github.com/spf13/cobra"

	"github.com/iximiuz/labctl/api"
	"github.com/iximiuz/labctl/internal/completion"
	"github.com/iximiuz/labctl/internal/labcli"
	"github.com/iximiuz/labctl/internal/portforward"
	"github.com/iximiuz/labctl/internal/ssh"
)

const example = `  # SSH into the first machine in the playground
  labctl ssh 65e78a64366c2b0cf9ddc34c

  # SSH into the machine named "node-02"
	labctl ssh 65e78a64366c2b0cf9ddc34c --machine node-02

	# Execute a command on the remote machine
	labctl ssh 65e78a64366c2b0cf9ddc34c -- ls -la /

	# SSH into a Bare VM with a key that is authorized in it
	labctl ssh 65e78a64366c2b0cf9ddc34c -i ~/.ssh/id_ed25519`

type options struct {
	playID  string
	machine string
	user    string

	identityFile string

	command []string

	forwardAgent bool
}

func NewCommand(cli labcli.CLI) *cobra.Command {
	var opts options

	cmd := &cobra.Command{
		Use:               "ssh [flags] <playground-id>",
		Short:             `Start SSH session to the target playground`,
		Example:           example,
		Args:              cobra.MinimumNArgs(1),
		ValidArgsFunction: completion.ActivePlays(cli),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.playID = args[0]
			opts.command = cmd.Flags().Args()[1:]

			if opts.identityFile == "" {
				opts.identityFile = cli.Config().SSHIdentityFile
			}

			return labcli.WrapStatusError(runSSHSession(cmd.Context(), cli, &opts))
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
	flags.StringVarP(
		&opts.user,
		"user",
		"u",
		"",
		`SSH user (default: the machine's default login user)`,
	)
	flags.StringVarP(
		&opts.identityFile,
		"identity-file",
		"i",
		"",
		`SSH private key to log in with (default: the labctl's own key). Its public key (the .pub file next to it) `+
			`gets authorized in the machine automatically - except for Bare VMs, where it's on you`,
	)
	flags.BoolVar(
		&opts.forwardAgent,
		"forward-agent",
		false,
		`INSECURE: Forward the SSH agent to the playground VM (use at your own risk)`,
	)

	return cmd
}

func runSSHSession(ctx context.Context, cli labcli.CLI, opts *options) error {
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

	sess, errCh, err := startSSHSession(ctx, cli, p, opts.machine, opts.user, opts.identityFile, opts.command, opts.forwardAgent)
	if err != nil {
		return fmt.Errorf("couldn't start SSH session: %w", err)
	}

	if err := <-errCh; err != nil {
		return err
	}

	if err := sess.Wait(); err != nil {
		slog.Debug("SSH session wait said: " + err.Error())
	}

	return nil
}

// StartSSHSession logs into the machine with the labctl's own SSH key.
func StartSSHSession(
	ctx context.Context,
	cli labcli.CLI,
	play *api.Play,
	machine string,
	user string,
	command []string,
	forwardAgent bool,
) (*ssh.Session, <-chan error, error) {
	return startSSHSession(ctx, cli, play, machine, user, cli.Config().SSHIdentityFile, command, forwardAgent)
}

func startSSHSession(
	ctx context.Context,
	cli labcli.CLI,
	play *api.Play,
	machine string,
	user string,
	identityFile string,
	command []string,
	forwardAgent bool,
) (*ssh.Session, <-chan error, error) {
	// The connection goes through the play's server right to the machine's sshd.
	sess, err := portforward.DialSSH(
		ctx, cli.Client(), play, machine,
		portforward.SSHOptions{User: user, IdentityFile: identityFile},
		forwardAgent, cli,
	)
	if err != nil {
		return nil, nil, err
	}

	runErrCh := make(chan error, 1)

	go func() {
		defer sess.Close()
		defer close(runErrCh)

		err := sess.Run(ctx, cli, strings.Join(command, " "))
		if err != nil {
			runErrCh <- err
		}
	}()

	return sess, runErrCh, nil
}
