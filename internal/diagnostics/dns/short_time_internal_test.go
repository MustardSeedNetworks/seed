// SPDX-License-Identifier: BUSL-1.1

package dns

import (
	"context"
	"net"
	"testing"

	"golang.org/x/net/dns/dnsmessage"
)

// A resolver on this computer or its network answers in less than one millisecond, which
// is a time and not none.
func TestAShortLookupHasATime(t *testing.T) {
	t.Parallel()
	var config net.ListenConfig
	server, err := config.ListenPacket(t.Context(), "udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	go answerEveryQuestion(server)

	tester := NewTester("127.0.0.1", "host.example.", DefaultThresholds())
	tester.resolver = &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, "udp4", server.LocalAddr().String())
	}}
	for range 50 {
		got := tester.ForwardLookupIPv4(t.Context(), "")
		if got.Outcome != OutcomeResolved || got.TimeMs <= 0 || got.TimeMs != milliseconds(got.Time) {
			t.Fatalf("lookup = %+v, want one that took a time", got)
		}
	}
}

func answerEveryQuestion(server net.PacketConn) {
	buffer := make([]byte, 512)
	for {
		n, from, err := server.ReadFrom(buffer)
		if err != nil {
			return
		}
		var query dnsmessage.Message
		if query.Unpack(buffer[:n]) != nil || len(query.Questions) == 0 {
			continue
		}
		name := query.Questions[0].Name
		answer, err := (&dnsmessage.Message{
			ID: query.ID, Response: true,
			Questions: query.Questions[:1],
			Answers: []dnsmessage.Resource{{
				Header: dnsmessage.ResourceHeader{Name: name, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET},
				Body:   &dnsmessage.AResource{A: [4]byte{192, 0, 2, 1}},
			}},
		}).Pack()
		if err == nil {
			_, _ = server.WriteTo(answer, from)
		}
	}
}
