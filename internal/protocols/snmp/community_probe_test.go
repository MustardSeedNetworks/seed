package snmp_test

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/protocols/snmp"
)

func TestAnswersCommunityStopsAtTheFirstAnswer(t *testing.T) {
	t.Parallel()
	errRefused := errors.New("no answer")
	communities := []snmp.Community{{ID: "a", String: "first"}, {ID: "b", String: "second"}, {ID: "c", String: "third"}}
	tests := []struct {
		name        string
		communities []snmp.Community
		answering   string
		cancelled   bool
		want        bool
		wantSent    []string
	}{
		{name: "no community configured sends nothing"},
		{
			name: "stops at the first community the agent answers", communities: communities,
			answering: "second", want: true, wantSent: []string{"first", "second"},
		},
		{
			name: "no community answers", communities: communities,
			wantSent: []string{"first", "second", "third"},
		},
		{name: "a cancelled context sends nothing", communities: communities, answering: "first", cancelled: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			if tt.cancelled {
				cancel()
			}
			var sent []string
			got := snmp.AnswersCommunityWith(ctx, tt.communities, func(_ context.Context, community string) error {
				sent = append(sent, community)
				if community == tt.answering {
					return nil
				}
				return errRefused
			})
			require.Equal(t, tt.want, got)
			require.Equal(t, tt.wantSent, sent)
		})
	}
}

// TestAnswersCommunitySendsNothingWithoutACommunity listens where the probe
// would send and asserts no datagram arrives: with no community configured
// the probe never guesses one.
func TestAnswersCommunitySendsNothingWithoutACommunity(t *testing.T) {
	t.Parallel()
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	port := conn.LocalAddr().(*net.UDPAddr).Port

	cfg := &snmp.Session{
		Port:          port,
		Timeout:       time.Second,
		V3Credentials: []snmp.V3Credential{{Name: "ops", Username: "ops"}},
	}
	require.False(t, snmp.AnswersCommunity(t.Context(), "127.0.0.1", cfg))

	require.NoError(t, conn.SetReadDeadline(time.Now().Add(200*time.Millisecond)))
	_, _, err = conn.ReadFrom(make([]byte, 1500))
	var netErr net.Error
	require.ErrorAs(t, err, &netErr)
	require.True(t, netErr.Timeout(), "the probe sent a datagram with no community configured")
}

// TestAnswersCommunitySendsOneGetPerCommunity listens as a silent agent, one
// that accepts no community, and counts the requests: one per configured
// community, no retries.
func TestAnswersCommunitySendsOneGetPerCommunity(t *testing.T) {
	t.Parallel()
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()
	port := conn.LocalAddr().(*net.UDPAddr).Port

	received := make(chan struct{}, 8)
	go func() {
		buf := make([]byte, 1500)
		for {
			if _, _, readErr := conn.ReadFrom(buf); readErr != nil {
				return
			}
			received <- struct{}{}
		}
	}()

	cfg := &snmp.Session{
		Port:        port,
		Timeout:     time.Minute,
		Retries:     5,
		Communities: []snmp.Community{{String: "first"}, {String: "second"}},
	}
	require.False(t, snmp.AnswersCommunity(t.Context(), "127.0.0.1", cfg))
	require.Len(t, received, 2)
}
