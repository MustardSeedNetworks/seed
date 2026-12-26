// SPDX-License-Identifier: BUSL-1.1

package addresshelper

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/user"
	"strconv"
	"time"

	"golang.org/x/sys/unix"

	"github.com/MustardSeedNetworks/seed/internal/ifaddress"
	"github.com/MustardSeedNetworks/seed/internal/ifapproval"
)

const readTimeout = 10 * time.Second

// Answer answers the one connection that systemd passes as standard input, from
// Seed's account only, and logs every change. A refused request is answered,
// not an error, so that no unit stays failed.
func Answer(ctx context.Context, stdin *os.File, logger *slog.Logger) error {
	account, err := user.Lookup(ifapproval.ServiceAccount)
	if err != nil {
		return err
	}
	uid, err := strconv.ParseUint(account.Uid, 10, 32)
	if err != nil {
		return err
	}
	found, err := net.FileConn(stdin)
	if err != nil {
		return fmt.Errorf("standard input is not the connection that systemd passes: %w", err)
	}
	defer func() { _ = found.Close() }()
	conn, ok := found.(*net.UnixConn)
	if !ok {
		return errors.New("standard input is not a unix socket")
	}
	return serve(ctx, New(), conn, uint32(uid), logger)
}

func serve(ctx context.Context, h Helper, conn *net.UnixConn, allowed uint32, logger *slog.Logger) error {
	peer, err := peerOf(conn)
	if err != nil {
		return err
	}
	if err = conn.SetReadDeadline(time.Now().Add(readTimeout)); err != nil {
		return err
	}
	var answer ifaddress.Reply
	var request ifaddress.Request
	if peer.Uid != allowed {
		answer.Code, err = ifaddress.ErrRefused, errors.New("only Seed's account may ask")
	} else if request, err = readRequest(conn); err != nil {
		answer.Code = ifaddress.ErrInvalid
	} else {
		answer, err = h.Do(ctx, request)
	}
	if request.Op != ifaddress.Status {
		level, reason := slog.LevelInfo, ""
		if err != nil {
			level, reason = slog.LevelWarn, err.Error()
		}
		logger.Log(ctx, level, "Interface address request answered", "event", "interface.address_helper",
			"op", string(request.Op), "interface", request.Interface, "address", request.Address,
			"gateway", request.Gateway, "dns", fmt.Sprint(request.DNS),
			"uid", peer.Uid, "pid", peer.Pid, "outcome", cmp.Or(string(answer.Code), "done"), "reason", reason)
	}
	line, err := json.Marshal(answer)
	if err != nil {
		return err
	}
	// The peer may be gone. The change is made and logged all the same.
	_, _ = conn.Write(append(line, '\n'))
	return nil
}

func readRequest(conn io.Reader) (ifaddress.Request, error) {
	line, err := bufio.NewReader(io.LimitReader(conn, ifaddress.MaxRequestBytes)).ReadBytes('\n')
	if err != nil {
		return ifaddress.Request{}, errors.New("the request is not one line, or too long")
	}
	return ifaddress.ParseRequest(line)
}

func peerOf(conn *net.UnixConn) (*unix.Ucred, error) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return nil, err
	}
	var peer *unix.Ucred
	var peerErr error
	if err = raw.Control(func(fd uintptr) {
		peer, peerErr = unix.GetsockoptUcred(int(fd), unix.SOL_SOCKET, unix.SO_PEERCRED)
	}); err != nil {
		return nil, err
	}
	return peer, peerErr
}
