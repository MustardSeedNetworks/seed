package resolve

import (
	"context"
	"net"
	"testing"
	"time"
)

// A lookup nobody answers ends with its context, not with its reply timeout,
// so that stopping Seed does not wait for it.
func TestUnansweredLookupEndsWithItsContext(t *testing.T) {
	t.Parallel()
	const timeout = time.Minute
	tests := map[string]func(port int) func(context.Context, string) (string, error){
		"NetBIOS": func(port int) func(context.Context, string) (string, error) {
			r := NewNetBIOSResolver()
			r.port, r.timeout = port, timeout
			return r.ResolveIP
		},
		"mDNS": func(port int) func(context.Context, string) (string, error) {
			r := NewMDNSResolver("")
			r.port, r.timeout = port, timeout
			return r.ResolveIP
		},
	}
	for name, resolver := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			silent, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
			if err != nil {
				t.Fatalf("listen: %v", err)
			}
			defer func() { _ = silent.Close() }()
			resolveIP := resolver(silent.LocalAddr().(*net.UDPAddr).Port)

			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			ended := make(chan error, 1)
			go func() {
				_, resolveErr := resolveIP(ctx, "127.0.0.1")
				ended <- resolveErr
			}()
			// The query has arrived, so the lookup is waiting for its answer.
			_ = silent.SetReadDeadline(time.Now().Add(10 * time.Second))
			if _, _, err = silent.ReadFromUDP(make([]byte, 512)); err != nil {
				t.Fatalf("no query arrived: %v", err)
			}
			cancel()

			select {
			case err = <-ended:
				if err == nil {
					t.Error("the lookup reported a name nobody sent")
				}
			case <-time.After(5 * time.Second):
				t.Fatal("the lookup still waits after its context ended")
			}
		})
	}
}
