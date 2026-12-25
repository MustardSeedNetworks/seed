// SPDX-License-Identifier: BUSL-1.1

package neterr_test

import (
	"context"
	"errors"
	"fmt"
	"net"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/platform/neterr"
)

// localized is an error whose text is in another language.
type localized struct{ error }

func (localized) Error() string   { return "No se puede establecer una conexión" }
func (l localized) Unwrap() error { return l.error }

func TestRefused(t *testing.T) {
	t.Parallel()
	var config net.ListenConfig
	listener, err := config.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := listener.Addr().String()
	if err = listener.Close(); err != nil {
		t.Fatal(err)
	}
	var dialer net.Dialer
	conn, refused := dialer.DialContext(t.Context(), "tcp", address)
	if refused == nil {
		_ = conn.Close()
		t.Fatal("a closed port took a connection")
	}
	for _, tc := range []struct {
		name string
		err  error
		want bool
	}{
		{"closed port", refused, true},
		{"closed port, wrapped", fmt.Errorf("probe: %w", refused), true},
		{"closed port, another language", localized{refused}, true},
		{"only the word", errors.New("connection refused"), false},
		{"timeout", context.DeadlineExceeded, false},
		{"none", nil, false},
	} {
		if got := neterr.Refused(tc.err); got != tc.want {
			t.Errorf("%s: Refused(%v) = %v, want %v", tc.name, tc.err, got, tc.want)
		}
	}
}
