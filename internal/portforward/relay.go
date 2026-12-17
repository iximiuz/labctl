package portforward

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/gorilla/websocket"

	"github.com/iximiuz/labctl/api"
	"github.com/iximiuz/labctl/internal/labcli"
	"github.com/iximiuz/labctl/internal/retry"
	"github.com/iximiuz/labctl/internal/ssh"
)

// Relay is a way to a port of a machine through the play's server: every
// connection made with Dial is a connection to the port. Unlike a tunnel, it
// takes no agent of the platform in the machine - so it works for bare machines
// too, but reaches only what listens on the machine's own address.
type Relay struct {
	url    string
	token  string
	origin string
}

// StartRelay gets a relay to the machine's port, waiting the machine out if it
// isn't up yet. The SSH key of opts (if any) gets authorized in the machine
// first - unless it's a bare one: the OS there is its user's own.
func StartRelay(ctx context.Context, client *api.Client, opts TunnelOptions, port int) (*Relay, error) {
	var (
		sshPubKey string
		err       error
	)
	if opts.SSHIdentityFile != "" {
		sshPubKey, err = ssh.ReadPublicKey(opts.SSHIdentityFile)
		if err != nil {
			return nil, fmt.Errorf("ssh.ReadPublicKey(): %w", err)
		}
	}

	resp, err := waitForMachine(ctx, opts, func() (*api.StartRelayResponse, error) {
		return client.StartRelay(ctx, opts.PlayID, api.StartRelayRequest{
			Machine:   opts.Machine,
			Port:      port,
			SSHUser:   opts.SSHUser,
			SSHPubKey: sshPubKey,
		})
	})
	if err != nil {
		return nil, fmt.Errorf("client.StartRelay(): %w", err)
	}

	return &Relay{
		url:    resp.URL,
		token:  resp.Token,
		origin: client.WebSocketOrigin(),
	}, nil
}

// SSHOptions tell who logs into a machine, and with which private key.
type SSHOptions struct {
	User         string
	IdentityFile string
}

// StartSSHRelay gets a relay to the machine's SSH server. The key gets
// authorized in the machine on the way - but not in a bare one (its OS is its
// user's own), so there's no public key to send either.
func StartSSHRelay(
	ctx context.Context,
	client *api.Client,
	play *api.Play,
	machine string,
	sshOpts SSHOptions,
	out labcli.Outputer,
) (*Relay, error) {
	opts := TunnelOptions{PlayID: play.ID, Machine: machine, SSHUser: sshOpts.User, Out: out}
	if !isBare(play, machine) {
		opts.SSHIdentityFile = sshOpts.IdentityFile
	}

	return StartRelay(ctx, client, opts, sshPort)
}

// DialSSH logs into the machine's SSH server through a relay to it.
func DialSSH(
	ctx context.Context,
	client *api.Client,
	play *api.Play,
	machine string,
	sshOpts SSHOptions,
	forwardAgent bool,
	out labcli.Outputer,
) (*ssh.Session, error) {
	relay, err := StartSSHRelay(ctx, client, play, machine, sshOpts, out)
	if err != nil {
		return nil, fmt.Errorf("couldn't reach the machine: %w", err)
	}
	opts := TunnelOptions{Machine: machine}

	// A connection is accepted before the machine's sshd is known to listen
	// (always the case for a bare machine: nobody knows if its OS is up), so
	// the first SSH handshakes may be dropped. Retry the dial and the handshake
	// together, with a fresh connection per attempt, bailing out early on
	// permanent errors (e.g. authentication failures).
	//
	// An attempt at a port that nothing answers on takes a while to fail (the
	// play's server keeps trying it for some time), so the wait is told about,
	// and is bounded by time, too - not only by the number of attempts.
	var (
		sess     *ssh.Session
		t0       = time.Now()
		reported time.Time
	)
	err = retry.UntilSuccess(ctx, func() error {
		conn, err := relay.Dial(ctx)
		if err != nil {
			return fmt.Errorf("couldn't connect to the machine: %w", err)
		}

		sess, err = ssh.NewSession(conn, sshOpts.User, sshOpts.IdentityFile, forwardAgent)
		if err != nil {
			conn.Close()
			err = fmt.Errorf("couldn't create SSH session: %w", err)
			if isTransientSSHError(err) {
				if time.Since(t0) < sshAnswerTimeout {
					if out != nil && time.Since(t0) >= progressAfter && time.Since(reported) >= progressEvery {
						out.PrintAux("Waiting for the SSH server of %s to answer... (%s)\n",
							opts.machineLabel(), time.Since(t0).Round(time.Second))
						reported = time.Now()
					}
					return err
				}

				err = fmt.Errorf("%w\n\nThe SSH server of %s doesn't answer", err, opts.machineLabel())
				if isBare(play, machine) {
					err = fmt.Errorf(
						"%w. A Bare VM runs only what you have set up in it: check that its SSH server is running "+
							"and listens on port 22 of the VM's own address (the VM's console is there for that: labctl console %s)",
						err, play.ID,
					)
				}
				return retry.Unrecoverable(err)
			}
			if isBare(play, machine) {
				err = fmt.Errorf(
					"%w\n\nThe SSH keys of a Bare VM are yours to manage: authorize the public key of %s in the VM "+
						"(~%s/.ssh/authorized_keys), or pick another key with -i",
					err, sshOpts.IdentityFile, sshOpts.User,
				)
			}
			return retry.Unrecoverable(err)
		}

		return nil
	}, 60, 1*time.Second)

	return sess, err
}

// StartForwardings starts forwarding the ports of the machine in the
// background: over the tunnel into the machine, or - a bare machine has no
// agent to make a tunnel with - over a relay to each of the ports (the local
// forwards), and over an SSH connection to the machine's own SSH server (the
// remote ones - that's what sshOpts are for). Each of the returned channels
// receives the final result of a forwarding when it stops.
func StartForwardings(
	ctx context.Context,
	client *api.Client,
	play *api.Play,
	machine string,
	specs []ForwardingSpec,
	sshOpts SSHOptions,
	out labcli.Outputer,
) ([]<-chan error, error) {
	opts := TunnelOptions{PlayID: play.ID, Machine: machine, Out: out}

	var doneChs []<-chan error

	if !isBare(play, machine) {
		tunnel, err := StartTunnel(ctx, client, opts)
		if err != nil {
			return nil, fmt.Errorf("couldn't start tunnel: %w", err)
		}

		for _, spec := range specs {
			doneChs = append(doneChs, tunnel.StartForwarding(ctx, spec))
		}
		return doneChs, nil
	}

	// (Nothing is started unless everything can be.)
	ports := make([]int, len(specs))
	for i, spec := range specs {
		if spec.Kind == "remote" {
			continue
		}
		port, err := strconv.Atoi(spec.RemotePort)
		if spec.RemoteHost != "" || err != nil {
			return nil, fmt.Errorf(
				"couldn't forward %s: a local forwarding is only supported to a port of the machine itself for Bare VMs",
				spec.RemoteAddr(),
			)
		}
		ports[i] = port
	}

	var sess *ssh.Session

	for i, spec := range specs {
		var (
			doneCh <-chan error
			err    error
		)
		if spec.Kind != "remote" {
			var relay *Relay
			if relay, err = StartRelay(ctx, client, opts, ports[i]); err == nil {
				doneCh, err = relay.StartForwarding(ctx, spec.LocalAddr())
			}
		} else {
			// (One SSH connection carries all the remote forwards of the machine.)
			if sess == nil {
				sess, err = DialSSH(ctx, client, play, machine, sshOpts, false, out)
			}
			if err == nil {
				doneCh, err = startRemoteForwarding(ctx, sess, spec)
			}
		}
		if err != nil {
			return nil, fmt.Errorf("couldn't forward %s: %w", spec.RemoteAddr(), err)
		}
		doneChs = append(doneChs, doneCh)
	}

	return doneChs, nil
}

// Dial makes a new connection to the relayed port.
func (r *Relay) Dial(ctx context.Context) (net.Conn, error) {
	conn, resp, err := relayDialer.DialContext(ctx, r.url, http.Header{
		"Origin":        {r.origin},
		"Authorization": {"Bearer " + r.token},
	})
	if err != nil {
		if resp != nil {
			return nil, fmt.Errorf("relay responded %s: %w", resp.Status, err)
		}
		return nil, err
	}

	return &relayConn{Conn: conn}, nil
}

// StartForwarding listens on the local address, and forwards every connection
// made to it until the context is done. A failure to listen is reported right
// away; the channel receives the final result when the forwarding stops.
func (r *Relay) StartForwarding(ctx context.Context, localAddr string) (<-chan error, error) {
	var lc net.ListenConfig
	listener, err := lc.Listen(ctx, "tcp", localAddr)
	if err != nil {
		return nil, err
	}

	return forward(ctx, listener, func() (net.Conn, error) { return r.Dial(ctx) }), nil
}

const (
	sshPort = 22

	// How long the SSH server of a machine has to answer (see DialSSH).
	sshAnswerTimeout = time.Minute
)

var relayDialer = &websocket.Dialer{
	Proxy:            http.ProxyFromEnvironment,
	HandshakeTimeout: 30 * time.Second,
}

// startRemoteForwarding makes the machine's SSH server listen on the remote
// address of the spec (as ssh -R does), and forwards every connection made to
// it there to the local address until the context is done.
func startRemoteForwarding(ctx context.Context, sess *ssh.Session, spec ForwardingSpec) (<-chan error, error) {
	listener, err := sess.Listen(spec.RemoteAddr())
	if err != nil {
		return nil, fmt.Errorf(
			"%w (it's up to the SSH server of the machine: check AllowTcpForwarding in its sshd_config, and that the address can be bound there)",
			err,
		)
	}

	return forward(ctx, listener, func() (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, "tcp", spec.LocalAddr())
	}), nil
}

// forward pipes every connection the listener accepts to a connection made
// with dial, until the context is done. The channel receives the final result
// when the forwarding stops.
func forward(ctx context.Context, listener net.Listener, dial func() (net.Conn, error)) <-chan error {
	go func() {
		<-ctx.Done()
		listener.Close()
	}()

	doneCh := make(chan error, 1)

	go func() {
		defer close(doneCh)

		for {
			from, err := listener.Accept()
			if err != nil {
				if ctx.Err() == nil {
					doneCh <- err
				}
				return
			}

			go func() {
				defer from.Close()

				to, err := dial()
				if err != nil {
					slog.Debug("Forwarding error", "error", err.Error())
					return
				}
				defer to.Close()

				go func() {
					io.Copy(to, from)
					to.Close()
				}()
				io.Copy(from, to)
			}()
		}
	}()

	return doneCh
}

func isBare(play *api.Play, machine string) bool {
	m := play.GetMachine(machine)
	return m != nil && m.Kind == "bare"
}

// isTransientSSHError tells apart transport failures that are likely to go
// away on retry (the machine's sshd isn't up yet, or the connection was
// dropped mid-handshake) from permanent ones, such as authentication
// failures, that will only fail again.
func isTransientSSHError(err error) bool {
	if strings.Contains(err.Error(), "unable to authenticate") {
		return false
	}

	var netErr net.Error
	return errors.Is(err, io.EOF) ||
		errors.Is(err, io.ErrUnexpectedEOF) ||
		errors.Is(err, net.ErrClosed) ||
		errors.Is(err, syscall.ECONNRESET) ||
		errors.Is(err, syscall.ECONNREFUSED) ||
		errors.Is(err, syscall.EPIPE) ||
		errors.As(err, &netErr)
}

// relayConn makes a net.Conn of a relay's WebSocket connection: the bytes
// travel in its binary messages.
type relayConn struct {
	*websocket.Conn
	reader io.Reader
}

func (c *relayConn) Read(p []byte) (int, error) {
	for {
		if c.reader == nil {
			kind, reader, err := c.NextReader()
			if err != nil {
				var closeErr *websocket.CloseError
				if errors.As(err, &closeErr) {
					return 0, io.EOF
				}
				return 0, err
			}
			if kind != websocket.BinaryMessage {
				continue
			}
			c.reader = reader
		}

		n, err := c.reader.Read(p)
		if err == io.EOF {
			c.reader = nil
			if n == 0 {
				continue
			}
			err = nil
		}
		return n, err
	}
}

func (c *relayConn) Write(p []byte) (int, error) {
	if err := c.WriteMessage(websocket.BinaryMessage, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (c *relayConn) SetDeadline(t time.Time) error {
	return errors.Join(c.SetReadDeadline(t), c.SetWriteDeadline(t))
}
