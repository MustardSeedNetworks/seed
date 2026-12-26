// SPDX-License-Identifier: BUSL-1.1

package ifaddress

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"time"
)

const (
	dialTimeout = 5 * time.Second
	// AnswerTimeout is as long as the helper may run, for a change and the way back over Wi-Fi.
	AnswerTimeout = 4 * time.Minute
)

// Ask has the helper carry out one request and returns what Seed has set on the
// interface then. An error has a [CodeError]. The helper goes on when ctx ends:
// a change can cut the very connection that asked for it.
func Ask(ctx context.Context, r Request) (State, error) { return askAt(ctx, SocketPath, r) }

func askAt(ctx context.Context, path string, r Request) (State, error) {
	line, err := json.Marshal(r)
	if err != nil {
		return State{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if _, err = ParseRequest(line); err != nil {
		return State{}, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), AnswerTimeout)
	defer cancel()
	conn, err := (&net.Dialer{Timeout: dialTimeout}).DialContext(ctx, "unix", path)
	if err != nil {
		return State{}, fmt.Errorf("%w: %w", ErrNoHelper, err)
	}
	defer func() { _ = conn.Close() }()
	if deadline, ok := ctx.Deadline(); ok {
		if err = conn.SetDeadline(deadline); err != nil {
			return State{}, fmt.Errorf("%w: %w", ErrFailed, err)
		}
	}
	if _, err = conn.Write(append(line, '\n')); err != nil {
		return State{}, fmt.Errorf("%w: %w", ErrFailed, err)
	}
	line, err = bufio.NewReader(conn).ReadBytes('\n')
	if err != nil {
		return State{}, fmt.Errorf("%w: the helper did not answer: %w", ErrFailed, err)
	}
	var answer Reply
	if err = json.Unmarshal(line, &answer); err != nil {
		return State{}, fmt.Errorf("%w: read the helper's answer: %w", ErrFailed, err)
	}
	if answer.Code != "" {
		return answer.State, answer.Code
	}
	return answer.State, nil
}
