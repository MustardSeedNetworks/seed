package deviceconfig_test

import (
	"cmp"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"

	"github.com/MustardSeedNetworks/seed/internal/deviceconfig"
)

// sshDevice is an in-process SSH server standing in for a switch: it accepts
// one user and password and answers exec requests from a command table.
type sshDevice struct {
	addr        string
	fingerprint string
	// authAttempts counts the authentication callbacks the device ran: how
	// many times a client offered it the password.
	authAttempts *atomic.Int32
}

type deviceOpts struct {
	password string
	// keyboardInteractiveOnly offers no "password" method, as some network
	// operating systems do.
	keyboardInteractiveOnly bool
	commands                map[string]string
	// netconf, when set, serves the netconf subsystem on the channel.
	netconf func(ch ssh.Channel)
	// shell, when set, serves an interactive shell on the channel.
	shell func(ch ssh.Channel)
	// scp, when set, serves "scp -t <path>" on the channel.
	scp func(ch ssh.Channel, path string)
	// exec, when set, answers an exec command commands does not have.
	exec func(command string) (string, bool)
	// refusal is what an unknown exec command prints as its error.
	refusal string
}

func startSSHDevice(t *testing.T, opts deviceOpts) sshDevice {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	signer, err := ssh.NewSignerFromKey(priv)
	require.NoError(t, err)

	attempts := new(atomic.Int32)
	cfg := &ssh.ServerConfig{}
	if opts.keyboardInteractiveOnly {
		cfg.KeyboardInteractiveCallback = func(_ ssh.ConnMetadata, challenge ssh.KeyboardInteractiveChallenge) (*ssh.Permissions, error) {
			attempts.Add(1)
			answers, chErr := challenge("", "", []string{"Password: "}, []bool{false})
			if chErr != nil || len(answers) != 1 || answers[0] != opts.password {
				return nil, errors.New("denied")
			}
			return &ssh.Permissions{}, nil
		}
	} else {
		cfg.PasswordCallback = func(_ ssh.ConnMetadata, pw []byte) (*ssh.Permissions, error) {
			attempts.Add(1)
			if string(pw) != opts.password {
				return nil, errors.New("denied")
			}
			return &ssh.Permissions{}, nil
		}
	}
	cfg.AddHostKey(signer)

	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })

	go func() {
		for {
			conn, acceptErr := ln.Accept()
			if acceptErr != nil {
				return
			}
			go serveSSH(conn, cfg, opts)
		}
	}()
	return sshDevice{
		addr:         ln.Addr().String(),
		fingerprint:  ssh.FingerprintSHA256(signer.PublicKey()),
		authAttempts: attempts,
	}
}

func serveSSH(conn net.Conn, cfg *ssh.ServerConfig, opts deviceOpts) {
	defer func() { _ = conn.Close() }()
	_, chans, reqs, err := ssh.NewServerConn(conn, cfg)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(reqs)
	for nc := range chans {
		ch, chReqs, acceptErr := nc.Accept()
		if acceptErr != nil {
			return
		}
		for req := range chReqs {
			if serveRequest(ch, req, chReqs, opts) {
				break
			}
		}
	}
}

// serveRequest answers one channel request and reports whether the channel
// is finished with.
func serveRequest(ch ssh.Channel, req *ssh.Request, chReqs <-chan *ssh.Request, opts deviceOpts) bool {
	// A subsystem or exec payload is an SSH string: a uint32 length and the
	// bytes.
	switch {
	case req.Type == "subsystem" && opts.netconf != nil && string(req.Payload[4:]) == "netconf":
		_ = req.Reply(true, nil)
		go ssh.DiscardRequests(chReqs)
		opts.netconf(ch)
		_ = ch.Close()
		return true
	case req.Type == "pty-req" && opts.shell != nil:
		_ = req.Reply(true, nil)
		return false
	case req.Type == "shell" && opts.shell != nil:
		_ = req.Reply(true, nil)
		go ssh.DiscardRequests(chReqs)
		opts.shell(ch)
		_ = ch.Close()
		return true
	case req.Type != "exec":
		_ = req.Reply(false, nil)
		return false
	}
	_ = req.Reply(true, nil)
	status := uint32(0)
	command := string(req.Payload[4:])
	path, isSCP := strings.CutPrefix(command, "scp -t ")
	out, known := opts.commands[command]
	if !known && opts.exec != nil {
		out, known = opts.exec(command)
	}
	switch {
	case isSCP && opts.scp != nil:
		opts.scp(ch, path)
	case known:
		_, _ = ch.Write([]byte(out))
	default:
		_, _ = ch.Stderr().Write([]byte(cmp.Or(opts.refusal, "% Invalid input detected")))
		status = 1
	}
	payload := make([]byte, 4)
	binary.BigEndian.PutUint32(payload, status)
	_, _ = ch.SendRequest("exit-status", false, payload)
	_ = ch.Close()
	return false
}

func (d sshDevice) request(t *testing.T, password, command, pinned string) deviceconfig.FetchRequest {
	t.Helper()
	host, portStr, err := net.SplitHostPort(d.addr)
	require.NoError(t, err)
	port, err := strconv.Atoi(portStr)
	require.NoError(t, err)
	return deviceconfig.FetchRequest{
		Host: host, Port: port, User: "backup", Password: password, Command: command, PinnedHostKey: pinned,
	}
}

func fetchCtx(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func TestSSHFetcherReturnsTheConfigurationAndHostKey(t *testing.T) {
	t.Parallel()
	for _, kbd := range []bool{false, true} {
		dev := startSSHDevice(t, deviceOpts{
			password:                "s3cret",
			keyboardInteractiveOnly: kbd,
			commands:                map[string]string{"show running-config": "hostname core\r\n"},
		})

		res, err := deviceconfig.SSHFetcher{}.Fetch(fetchCtx(t),
			dev.request(t, "s3cret", "show running-config", dev.fingerprint))
		require.NoError(t, err, "keyboard-interactive only = %v", kbd)
		require.Equal(t, "hostname core\r\n", res.Output)
	}
}

// TestSSHFetcherNeverAuthenticatesToAnUnconfirmedKey: with nothing pinned, or
// a pin the device does not match, the handshake stops at key exchange and
// the device never sees an authentication attempt.
func TestSSHFetcherNeverAuthenticatesToAnUnconfirmedKey(t *testing.T) {
	t.Parallel()
	for _, kbd := range []bool{false, true} {
		dev := startSSHDevice(t, deviceOpts{
			password:                "s3cret",
			keyboardInteractiveOnly: kbd,
			commands:                map[string]string{"show running-config": "hostname core\n"},
		})

		_, err := deviceconfig.SSHFetcher{}.Fetch(fetchCtx(t), dev.request(t, "s3cret", "show running-config", ""))
		unconfirmed, ok := errors.AsType[*deviceconfig.HostKeyUnconfirmedError](err)
		require.True(t, ok, "unpinned: %v", err)
		require.Equal(t, dev.fingerprint, unconfirmed.Fingerprint)

		_, err = deviceconfig.SSHFetcher{}.Fetch(fetchCtx(t),
			dev.request(t, "s3cret", "show running-config", "SHA256:someoneelse"))
		require.ErrorIs(t, err, deviceconfig.ErrHostKeyMismatch)

		require.Zero(t, dev.authAttempts.Load(), "keyboard-interactive only = %v", kbd)
	}
}

func TestSSHFetcherClassifiesFailures(t *testing.T) {
	t.Parallel()
	dev := startSSHDevice(t, deviceOpts{
		password: "s3cret",
		commands: map[string]string{"show running-config": "hostname core\n"},
	})

	_, err := deviceconfig.SSHFetcher{}.Fetch(fetchCtx(t),
		dev.request(t, "wrong", "show running-config", dev.fingerprint))
	require.ErrorIs(t, err, deviceconfig.ErrAuth)

	_, err = deviceconfig.SSHFetcher{}.Fetch(fetchCtx(t),
		dev.request(t, "s3cret", "show configuration", dev.fingerprint))
	require.ErrorIs(t, err, deviceconfig.ErrCommand)
	require.ErrorContains(t, err, "Invalid input detected", "the device's own error is kept")

	// A port nothing listens on.
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	closed := ln.Addr().(*net.TCPAddr).Port
	require.NoError(t, ln.Close())
	_, err = deviceconfig.SSHFetcher{}.Fetch(fetchCtx(t), deviceconfig.FetchRequest{
		Host: "127.0.0.1", Port: closed, User: "backup", Password: "x", Command: "show running-config",
	})
	require.ErrorIs(t, err, deviceconfig.ErrUnreachable)
}

// TestSSHFetcherHonoursCancellation: a device that accepts TCP and never
// speaks SSH must not hold a run past its deadline.
func TestSSHFetcherHonoursCancellation(t *testing.T) {
	t.Parallel()
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			conn, acceptErr := ln.Accept()
			if acceptErr != nil {
				return
			}
			// Read and say nothing until the client gives up and closes.
			go func() {
				_, _ = io.Copy(io.Discard, conn)
				_ = conn.Close()
			}()
		}
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err = deviceconfig.SSHFetcher{}.Fetch(ctx, deviceconfig.FetchRequest{
		Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, User: "u", Password: "p", Command: "c",
	})
	require.ErrorIs(t, err, deviceconfig.ErrUnreachable)
	require.Less(t, time.Since(start), 5*time.Second)
}

// TestSSHFetcherTellsACancelledRunFromADeviceThatIsSilent: the error reaches
// the page and the audit log as the reason of a staging or a push, so a job that
// somebody cancelled must not call the device unreachable. A timeout must.
func TestSSHFetcherTellsACancelledRunFromADeviceThatIsSilent(t *testing.T) {
	silent, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = silent.Close() })

	running := make(chan struct{}, 2)
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	device := startSSHDevice(t, deviceOpts{password: "pw", exec: func(string) (string, bool) {
		running <- struct{}{}
		<-release
		return "", true
	}})
	command := device.request(t, "pw", "show running-config", device.fingerprint)
	handshake := command
	handshake.Port = silent.Addr().(*net.TCPAddr).Port

	inHandshake := func(t *testing.T) {
		conn, acceptErr := silent.Accept()
		require.NoError(t, acceptErr)
		t.Cleanup(func() { _ = conn.Close() })
	}
	inCommand := func(*testing.T) { <-running }

	for _, tc := range []struct {
		name string
		req  deviceconfig.FetchRequest
		// reached returns once the login is where the run is to stop; nil stops
		// it before the dial.
		reached func(*testing.T)
	}{
		{"before the dial", command, nil},
		{"in the handshake", handshake, inHandshake},
		{"in the command", command, inCommand},
	} {
		for cause, want := range map[error]error{
			context.Canceled:         context.Canceled,
			context.DeadlineExceeded: deviceconfig.ErrUnreachable,
		} {
			t.Run(tc.name+", "+cause.Error(), func(t *testing.T) {
				ctx := newStoppedContext(t)
				if tc.reached == nil {
					ctx.stop(cause)
				}
				done := make(chan error, 1)
				go func() {
					_, fetchErr := deviceconfig.SSHFetcher{}.Fetch(ctx, tc.req)
					done <- fetchErr
				}()
				if tc.reached != nil {
					tc.reached(t)
					ctx.stop(cause)
				}
				got := <-done
				require.ErrorIs(t, got, want)
				require.Equal(
					t,
					errors.Is(want, deviceconfig.ErrUnreachable),
					errors.Is(got, deviceconfig.ErrUnreachable),
					got,
				)
			})
		}
	}
}

// stoppedContext ends when the test says so, as a cancelled run or as a
// timeout, so no test has to wait for a clock.
type stoppedContext struct {
	context.Context

	done chan struct{}
	err  atomic.Pointer[error]
}

func newStoppedContext(t *testing.T) *stoppedContext {
	t.Helper()
	return &stoppedContext{Context: t.Context(), done: make(chan struct{})}
}

func (c *stoppedContext) stop(cause error) {
	c.err.Store(&cause)
	close(c.done)
}

func (c *stoppedContext) Done() <-chan struct{} { return c.done }

func (c *stoppedContext) Err() error {
	if cause := c.err.Load(); cause != nil {
		return *cause
	}
	return nil
}
