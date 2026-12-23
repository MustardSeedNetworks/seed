//go:build darwin

package wifihelper

import (
	"bytes"
	"log/slog"
	"net"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"
)

// failingListener fails the first times with err.
type failingListener struct {
	net.Listener

	err   error
	times int
}

func (l *failingListener) Accept() (net.Conn, error) {
	if l.times > 0 {
		l.times--
		return nil, &net.OpError{Op: "accept", Net: "unix", Err: l.err}
	}
	return l.Listener.Accept()
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) has(event string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return bytes.Contains(b.buf.Bytes(), []byte("event="+event))
}

// This process is not the helper, so one that got as far as the check of its
// signature is logged as rejected.
func TestAcceptErr(t *testing.T) {
	t.Parallel()
	for name, tt := range map[string]struct {
		err  syscall.Errno
		want string
	}{
		"t": {syscall.EMFILE, "wifi.helper.rejected"},
		"p": {syscall.EINVAL, "wifi.helper.socket_failed"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "a.sock")
			l, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
			if err != nil {
				t.Fatal(err)
			}
			client, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: path, Net: "unix"})
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = client.Close() }()
			var logged lockedBuffer
			s := newServer(&failingListener{Listener: l, err: tt.err, times: 2},
				`identifier "net.mustardseed.definitely-not-this-process"`, slog.New(slog.NewTextHandler(&logged, nil)))
			defer func() { _ = s.Close() }()
			for deadline := time.Now().Add(10 * time.Second); !logged.has(tt.want); time.Sleep(5 * time.Millisecond) {
				if time.Now().After(deadline) {
					t.Fatalf("%s was not logged", tt.want)
				}
			}
		})
	}
}
