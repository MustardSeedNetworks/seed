// SPDX-License-Identifier: BUSL-1.1

package ifaddress

import (
	"bufio"
	"errors"
	"net"
	"net/netip"
	"path/filepath"
	"testing"
)

func TestAsk(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "s")
	request := Request{Op: Set, Interface: "eth0", Address: netip.MustParsePrefix("10.0.0.5/24")}
	if _, err := askAt(t.Context(), path, request); !errors.Is(err, ErrNoHelper) {
		t.Errorf("without a helper: %v", err)
	}
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	for name, tc := range map[string]struct {
		answer string
		want   error
		state  State
	}{
		"done": {
			`{"state":{"onTrial":true,"address":"10.0.0.5/24","secondsLeft":300}}` + "\n", nil,
			State{OnTrial: true, Address: request.Address, SecondsLeft: 300},
		},
		"refused":   {`{"code":"trial_running","state":{"onTrial":true}}` + "\n", ErrTrialRunning, State{OnTrial: true}},
		"no answer": {"", ErrFailed, State{}},
		"not JSON":  {"hello\n", ErrFailed, State{}},
	} {
		got := make(chan string, 1)
		go func() {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				got <- acceptErr.Error()
				return
			}
			line, _ := bufio.NewReader(conn).ReadString('\n')
			_, _ = conn.Write([]byte(tc.answer))
			_ = conn.Close()
			got <- line
		}()
		state, askErr := askAt(t.Context(), path, request)
		if !errors.Is(askErr, tc.want) || state != tc.state {
			t.Errorf("%s: %+v, %v", name, state, askErr)
		}
		if sent, parseErr := ParseRequest([]byte(<-got)); parseErr != nil || sent.Address != request.Address {
			t.Errorf("%s: the helper would read %+v, %v", name, sent, parseErr)
		}
	}
}
