package console

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gorilla/websocket"
	"github.com/spf13/cobra"

	"github.com/iximiuz/labctl/api"
	"github.com/iximiuz/labctl/internal/completion"
	"github.com/iximiuz/labctl/internal/labcli"
)

const example = `  # Attach to the serial console of the (first) Bare VM of the playground
  labctl console 65e78a64366c2b0cf9ddc34c

  # ...of the Bare VM named "vm-02"
  labctl console 65e78a64366c2b0cf9ddc34c --machine vm-02`

// Ctrl+] - what telnet and virsh console detach with.
const detachKey = 0x1d

type options struct {
	playID  string
	machine string
}

func NewCommand(cli labcli.CLI) *cobra.Command {
	var opts options

	cmd := &cobra.Command{
		Use:   "console [flags] <playground-id>",
		Short: `Attach to the serial console of a Bare VM`,
		Long: `Attach to the serial console of a Bare VM: what the VM prints there shows up
in the terminal (starting with the latest of what it has printed already), and
what is typed goes to the VM. Press Ctrl+] to detach - the VM is none the wiser.

The console needs nothing from the system in the VM (not even a network), so it
works from the firmware's very first line - boot menus and installers included.
Only Bare VMs have it for now.`,
		Example:           example,
		Args:              cobra.ExactArgs(1),
		ValidArgsFunction: completion.ActivePlays(cli),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.playID = args[0]

			return labcli.WrapStatusError(runConsole(cmd.Context(), cli, &opts))
		},
	}

	cmd.Flags().StringVarP(
		&opts.machine,
		"machine",
		"m",
		"",
		`Target machine (default: the first Bare VM in the playground)`,
	)

	return cmd
}

func runConsole(ctx context.Context, cli labcli.CLI, opts *options) error {
	// (An interrupted session cleans up after itself, too. At a terminal, Ctrl+C is the VM's to handle.)
	ctx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	p, err := cli.Client().GetPlay(ctx, opts.playID)
	if err != nil {
		return fmt.Errorf("couldn't get playground: %w", err)
	}

	if opts.machine, err = bareMachine(p, opts.machine); err != nil {
		return err
	}

	// The console is served as a shell of the playground - the one its page shows, too.
	shell, err := cli.Client().ExposeShell(ctx, p.ID, api.ExposeShellRequest{
		Machine:          opts.machine,
		Kind:             api.ShellKindConsole,
		GenerateLoginURL: true,
	})
	if err != nil {
		return fmt.Errorf("couldn't get to the console: %w", err)
	}
	defer func() {
		// (A fresh context: the command's own one is likely done by now.)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		if err := cli.Client().UnexposeShell(ctx, p.ID, shell.ID); err != nil {
			slog.Debug("Couldn't remove the console shell", "error", err.Error())
		}
	}()

	conn, err := dial(ctx, shell)
	if err != nil {
		return fmt.Errorf("couldn't connect to the console: %w", err)
	}
	defer conn.Close()

	interactive := cli.InputStream().IsTerminal()
	if interactive {
		cli.PrintAux("Connected to the console of %s. Press Ctrl+] to detach.\n", opts.machine)
		defer cli.PrintAux("\n") // (the console's last line is rarely a whole one)

		if err := cli.InputStream().SetRawTerminal(); err != nil {
			slog.Warn("Could not enable raw terminal mode", "error", err.Error())
		} else {
			defer cli.InputStream().RestoreTerminal()
		}
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	go func() {
		<-ctx.Done()
		conn.Close()
	}()

	var writeMu sync.Mutex
	send := func(msg message) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		return conn.WriteJSON(msg)
	}

	// A console that's silent for minutes (an installer at work) is cut off otherwise.
	go func() {
		ticker := time.NewTicker(pingInterval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if send(message{Kind: "ping"}) != nil {
					return
				}
			}
		}
	}()

	// What is typed goes to the VM - up to the detach key. An input that is not a
	// terminal (a pipe, a file) is sent as it is, and its end is not the end of
	// the session: what the VM answers is still to be printed.
	go func() {
		buf := make([]byte, 1024)
		for {
			n, err := cli.InputStream().Read(buf)
			data := buf[:n]

			detached := false
			if i := bytes.IndexByte(data, detachKey); interactive && i >= 0 {
				data, detached = data[:i], true
			}
			if len(data) > 0 && send(message{Kind: "input", Data: string(data)}) != nil {
				return
			}
			if detached || (err != nil && interactive) {
				cancel()
			}
			if detached || err != nil {
				return
			}
		}
	}()

	for {
		var msg message
		if err := conn.ReadJSON(&msg); err != nil {
			if ctx.Err() != nil || websocket.IsCloseError(err, websocket.CloseNormalClosure, websocket.CloseGoingAway) {
				return nil
			}
			return fmt.Errorf("console connection lost: %w", err)
		}

		if msg.Kind == "output" {
			data, err := base64.StdEncoding.DecodeString(msg.Data)
			if err != nil {
				return fmt.Errorf("unexpected console output: %w", err)
			}
			if _, err := cli.OutputStream().Write(data); err != nil {
				return err
			}
		}
	}
}

// pingInterval is well within what the connection may idle for on its way.
const pingInterval = 30 * time.Second

// message is what travels over the websocket of a shell, in both directions.
type message struct {
	Kind string `json:"kind"`
	Data string `json:"data,omitempty"`
}

// bareMachine resolves the machine to attach to: the named one, or the first
// bare one of the play.
func bareMachine(play *api.Play, name string) (string, error) {
	if name != "" {
		if _, err := play.ResolveMachine(name); err != nil {
			return "", err
		}
	}

	i := slices.IndexFunc(play.Machines, func(m api.Machine) bool {
		return m.Kind == "bare" && (name == "" || m.Name == name)
	})
	if i < 0 {
		return "", errors.New("only Bare VMs have a serial console to attach to (for now) - use labctl ssh instead")
	}

	return play.Machines[i].Name, nil
}

// dial opens a session with the shell (its one-time login URL sets the session
// cookies), and connects to it the way the shell's page does.
func dial(ctx context.Context, shell *api.Shell) (*websocket.Conn, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, shell.LoginURL, nil)
	if err != nil {
		return nil, err
	}

	// (The cookies come with the very first response - wherever it redirects to.)
	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)

	var cookies []string
	for _, cookie := range resp.Cookies() {
		cookies = append(cookies, cookie.Name+"="+cookie.Value)
	}
	if len(cookies) == 0 {
		return nil, fmt.Errorf("no session cookie in the login response (%s)", resp.Status)
	}

	dialer := &websocket.Dialer{
		Proxy:            http.ProxyFromEnvironment,
		HandshakeTimeout: 30 * time.Second,
	}
	conn, wsResp, err := dialer.DialContext(ctx, "wss://"+strings.TrimPrefix(shell.URL, "https://")+"/ws", http.Header{
		"Cookie": {strings.Join(cookies, "; ")},
		"Origin": {shell.URL}, // the shell's page is the only client the server accepts
	})
	if err != nil {
		if wsResp != nil {
			return nil, fmt.Errorf("the server responded %s: %w", wsResp.Status, err)
		}
		return nil, err
	}

	return conn, nil
}
