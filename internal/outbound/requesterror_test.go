package outbound_test

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/http2"

	"github.com/MustardSeedNetworks/seed/internal/outbound"
)

const secretAddress = "https://u:pwSENTINEL@hooks.example.com/services/SENTINEL"

// An error around a known one can quote an address, so only the known one's own
// text is passed on.
func TestRequestErrorPassesOnOnlyTheKnownText(t *testing.T) {
	t.Parallel()
	known := errors.New("stopped after 10 redirects")
	refused := &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connection refused")}
	for want, inner := range map[string]error{
		"EOF":                                   io.EOF,
		"unexpected EOF":                        io.ErrUnexpectedEOF,
		"context canceled":                      context.Canceled,
		"context deadline exceeded":             context.DeadlineExceeded,
		http.ErrSchemeMismatch.Error():          http.ErrSchemeMismatch,
		"stopped after 10 redirects":            known,
		"dial tcp: connection refused":          refused,
		"the server's answer could not be read": errors.New("malformed answer"),
	} {
		for name, err := range map[string]error{
			"as it is":     inner,
			"wrapped":      fmt.Errorf("proxy %s: %w", secretAddress, inner),
			"in one URL":   &url.Error{Op: "Post", URL: secretAddress, Err: inner},
			"in two URLs":  &url.Error{Op: "Post", URL: "x", Err: &url.Error{Op: "Get", URL: secretAddress, Err: inner}},
			"URL, wrapped": fmt.Errorf("%s: %w", secretAddress, &url.Error{Op: "Post", URL: secretAddress, Err: inner}),
		} {
			if got := outbound.RequestError(err, known); got != want {
				t.Errorf("%s, %s: %q", want, name, got)
			}
		}
	}
}

// An HTTP/2 server can put any text in the frame that ends the connection, and
// the client's error quotes it.
func TestRequestErrorWithholdsHTTP2DebugText(t *testing.T) {
	t.Parallel()
	for name, end := range map[string]func(*http2.Framer) error{
		"go away": func(f *http2.Framer) error {
			return f.WriteGoAway(1, http2.ErrCodeEnhanceYourCalm, []byte(secretAddress))
		},
		"stream reset": func(f *http2.Framer) error {
			return f.WriteRSTStream(1, http2.ErrCodeInternal)
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			// Only its certificate is used.
			srv := httptest.NewTLSServer(http.NotFoundHandler())
			defer srv.Close()
			address := endHTTP2(t, srv.TLS.Certificates[0], end)
			roots := x509.NewCertPool()
			roots.AddCert(srv.Certificate())
			client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{
				ForceAttemptHTTP2: true, TLSClientConfig: &tls.Config{RootCAs: roots, MinVersion: tls.VersionTLS12},
			}}
			defer client.CloseIdleConnections()
			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost,
				"https://"+address+"/services/SENTINEL", strings.NewReader("{}"))
			if err != nil {
				t.Fatal(err)
			}
			resp, err := client.Do(req)
			if err == nil {
				_ = resp.Body.Close()
				t.Fatal("the request was answered")
			}
			if name == "go away" && !strings.Contains(errors.Unwrap(err).Error(), "SENTINEL") {
				t.Fatalf("the client's own error does not quote the server: %v", err)
			}
			if got := outbound.RequestError(err); strings.Contains(got, "SENTINEL") {
				t.Errorf("RequestError = %q", got)
			}
		})
	}
}

// endHTTP2 serves one HTTP/2 connection, which end ends once a whole request
// came. It then only stops sending, and reads until the client hangs up: closing
// with something unread resets the connection, and the client may never read why
// it ended.
func endHTTP2(t *testing.T, cert tls.Certificate, end func(*http2.Framer) error) string {
	t.Helper()
	listener, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
		Certificates: []tls.Certificate{cert}, NextProtos: []string{"h2"}, MinVersion: tls.VersionTLS12,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		if _, readErr := io.ReadFull(conn, make([]byte, len(http2.ClientPreface))); readErr != nil {
			return
		}
		framer := http2.NewFramer(conn, conn)
		if framer.WriteSettings() != nil {
			return
		}
		for {
			frame, readErr := framer.ReadFrame()
			if readErr != nil {
				return
			}
			body, isBody := frame.(*http2.DataFrame)
			if !isBody || !body.StreamEnded() {
				continue
			}
			if secured, isTLS := conn.(*tls.Conn); end(framer) == nil && isTLS && secured.CloseWrite() == nil {
				_, _ = io.Copy(io.Discard, conn)
			}
			return
		}
	}()
	return listener.Addr().String()
}
