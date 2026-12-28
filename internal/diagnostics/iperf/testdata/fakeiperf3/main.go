// Command fakeiperf3 stands in for the iperf3 binary in Manager tests.
//
// It is a real, separate process that really listens on the port it is given
// and then prints iperf3's listening banner, so StartServer's process spawn,
// readiness wait, PID capture, Wait monitoring and Kill on stop are all
// exercised for real. Like iperf3 writing into a pipe, it prints the banner
// only when given --forceflush. What it does not do
// is speak the iperf3 protocol — a genuine transfer belongs in the
// iperf3-required CI job, not in a test every developer runs.
//
// Behaviour is driven by argv and by FAKE_IPERF3_MODE so a single binary can
// play the failure cases too:
//
//	(unset) or "listen" — bind 127.0.0.1:<port> and block until killed
//	"exit-nonzero"      — exit 1 immediately, as a missing-permission iperf3 would
//	"never-listen"      — stay alive but never bind, so the readiness wait times out
//
// It answers --version, so that an installed Seed that searches for iperf3 takes it.
//
// FAKE_IPERF3_PIDFILE, when set, receives this process's pid before it does
// anything else, so a test can assert the parent really killed it.
// FAKE_IPERF3_CONNFILE, when set, gets the remote address of every connection
// accepted, one per line, so a test can see who dialed the server.
package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"
)

// ownerOnly is the mode of the files that a test reads back.
const ownerOnly = 0o600

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "fakeiperf3: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if slices.Contains(args, "--version") {
		_, err := fmt.Fprintln(os.Stdout, "iperf 3.22.2 (stand-in)")
		return err
	}
	if pidFile := os.Getenv("FAKE_IPERF3_PIDFILE"); pidFile != "" {
		if err := appendTo(pidFile, strconv.Itoa(os.Getpid())); err != nil {
			return fmt.Errorf("write pidfile: %w", err)
		}
	}

	switch os.Getenv("FAKE_IPERF3_MODE") {
	case "exit-nonzero":
		return errors.New("refusing to start")
	case "never-listen":
		// Alive, but nothing is ever bound: the readiness wait must give up
		// and StartServer must kill this process rather than leave it running.
		time.Sleep(time.Hour)
		return nil
	}

	at := slices.Index(args, "-p") + 1
	if at == 0 || at == len(args) {
		return errors.New("no -p <port> given")
	}
	return serve(args[at], slices.Contains(args, "--forceflush"))
}

func serve(port string, forceFlush bool) error {
	var config net.ListenConfig
	listener, err := config.Listen(context.Background(), "tcp", "127.0.0.1:"+port)
	if err != nil {
		return err
	}
	defer func() { _ = listener.Close() }()

	if forceFlush {
		if _, err = fmt.Fprintf(os.Stdout, "-----------------------------------------------------------\n"+
			"Server listening on %s (test #1)\n", port); err != nil {
			return err
		}
	}

	// Accept and immediately close. Blocks until the parent kills the process.
	connFile := os.Getenv("FAKE_IPERF3_CONNFILE")
	for {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			return acceptErr
		}
		if connFile != "" {
			if err = appendTo(connFile, conn.RemoteAddr().String()); err != nil {
				return fmt.Errorf("write connfile: %w", err)
			}
		}
		_ = conn.Close()
	}
}

// appendTo adds a line to the file at path.
func appendTo(path, line string) error {
	folder, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer func() { _ = folder.Close() }()
	f, err := folder.OpenFile(filepath.Base(path), os.O_APPEND|os.O_CREATE|os.O_WRONLY, ownerOnly)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(f, line)
	return errors.Join(err, f.Close())
}
