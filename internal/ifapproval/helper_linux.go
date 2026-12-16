//go:build linux

package ifapproval

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/user"
	"strconv"

	"github.com/MustardSeedNetworks/foundation/pkg/ifpolicy"
)

// platformHelper records through the root helper's socket (ADR 0036): the
// Linux package runs the daemon as the seed account, which cannot write the
// root-owned file.
func platformHelper() sender {
	return func(ctx context.Context, request ifpolicy.Request[string]) (ifpolicy.Reply, error) {
		return ifpolicy.Send(ctx, SocketPath, ifpolicy.Names{}, request)
	}
}

// RecordFromSocket is the root helper: seed-interface-approve@.service runs
// it for one connection, which systemd passes as stdin and stdout. A refused
// request is logged and answered, not an error, so a bad request does not
// leave a failed unit behind.
func RecordFromSocket(stdin, stdout *os.File, logger *slog.Logger) error {
	conn, err := net.FileConn(stdin)
	if err != nil {
		return fmt.Errorf("stdin is not the socket connection systemd passes "+
			"(seed-interface-approve@.service runs this): %w", err)
	}
	unixConn, ok := conn.(*net.UnixConn)
	if !ok {
		_ = conn.Close()
		return errors.New("stdin is not a unix socket connection")
	}

	var peer ifpolicy.Peer
	var request string
	var reply ifpolicy.Reply
	if recorder, setupErr := recorder(); setupErr != nil {
		reply = ifpolicy.Answer(unixConn, ifpolicy.Reply{Verdict: ifpolicy.VerdictFailed, Message: setupErr.Error()})
	} else {
		peer, request, reply = recorder.Serve(unixConn)
	}
	// The daemon sees the reply end only once every descriptor on the
	// connection is closed: the copy FileConn made, stdin and stdout.
	_ = unixConn.Close()
	_ = stdin.Close()
	_ = stdout.Close()

	level := slog.LevelInfo
	if !reply.Done() {
		level = slog.LevelWarn
	}
	logger.Log(context.Background(), level, "Interface approval request answered",
		"event", "interface.approval_helper",
		"request", strconv.Quote(request), "uid", peer.UID, "pid", peer.PID,
		"outcome", string(reply.Verdict), "message", reply.Message)
	return nil
}

// recorder is the installed helper's recorder: the root-owned file, root
// trust, and the seed account as the only peer.
func recorder() (ifpolicy.Recorder[string], error) {
	if os.Geteuid() != 0 {
		return ifpolicy.Recorder[string]{}, errors.New(
			"the approval helper writes the root-owned interface approvals file and must run as root")
	}
	account, err := user.Lookup(ServiceAccount)
	if err != nil {
		return ifpolicy.Recorder[string]{}, fmt.Errorf("look up the %s service account: %w", ServiceAccount, err)
	}
	uid, err := strconv.ParseUint(account.Uid, 10, 32)
	if err != nil {
		return ifpolicy.Recorder[string]{}, fmt.Errorf("uid %q of the %s account: %w", account.Uid, ServiceAccount, err)
	}
	return ifpolicy.Recorder[string]{
		File:       newFile(DefaultPath(), ifpolicy.OperatorTrust()),
		AllowedUID: uint32(uid),
		Interfaces: ifpolicy.HostInterfaces,
	}, nil
}
