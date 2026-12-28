package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/instance"

	"github.com/MustardSeedNetworks/seed/internal/api"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
)

// startedWork is what the daemon logs for each part that saves something, whether the
// part could start on this host or not.
func startedWork() []string {
	return []string{
		"Link monitor started|Link monitor failed to start",
		"Watching the listed interfaces|Not every listed interface can be watched",
		"Discovery service started|Discovery service failed to start|Background listener not started",
		"engine registry started|engine registry start failed",
		"Removed the settings this version no longer has",
		"Background components started",
	}
}

func logged(log, either string) bool {
	return slices.ContainsFunc(strings.Split(either, "|"), func(line string) bool {
		return strings.Contains(log, line)
	})
}

// While the updater's mark is there, an update that was cut off may be undone without a
// copy of the data. So the real daemon saves nothing before it has taken the mark back,
// and if it cannot do that it answers nobody and ends with an error.
func TestNothingIsSavedBeforeSeedMayAnswer(t *testing.T) {
	if testing.Short() {
		t.Skip("starts a real daemon; -short skips it")
	}
	bin := buildSeedBinary(t)
	for i, mayAnswer := range []bool{true, false} {
		t.Run(fmt.Sprintf("may answer %v", mayAnswer), func(t *testing.T) {
			checkFirstAnswer(t, bin, 19644+20*i, mayAnswer)
		})
	}
}

func checkFirstAnswer(t *testing.T, bin string, port int, mayAnswer bool) {
	t.Helper()
	runDir := t.TempDir()
	settings := filepath.Join(runDir, "seed.json")
	writeQuietConfig(t, settings, port)
	addInterfaceSettings(t, settings)
	before := readLog(settings)
	copyDatabase(t, filepath.Join(runDir, "seed.db"), false)
	cli := updateCLI(layout{
		DBPath: filepath.Join(runDir, "seed.db"), ConfigPath: filepath.Join(runDir, "seed.json"),
	}, io.Discard, io.Discard)
	mark := markUnanswered(t, bin, cli.DataDir, mayAnswer)

	run := startUntilItAnswers(t, bin, runDir, port)
	_, err := os.Lstat(mark)
	if taken := os.IsNotExist(err); run.answered != mayAnswer || taken != mayAnswer {
		t.Errorf("answered = %v, mark taken = %v, want both %v\n%s", run.answered, taken, mayAnswer, run.log)
	}
	if !mayAnswer && run.status <= 0 {
		t.Errorf("exit status = %d, want an error", run.status)
	}
	if _, err = os.Stat(filepath.Join(cli.LockDir, instance.LockFileName)); err != nil {
		t.Errorf("the updater looks for the instance lock elsewhere: %v", err)
	}
	if kept := readLog(settings) == before; kept == mayAnswer {
		t.Errorf("the settings file was kept = %v, want %v", kept, !mayAnswer)
	}
	_, err = os.Stat(filepath.Join(cli.DataDir, api.InterfaceInUseFile))
	if noted := err == nil; noted != mayAnswer {
		t.Errorf("the interface in use was noted = %v, want %v", noted, mayAnswer)
	}
	for _, line := range startedWork() {
		if logged(run.log, line) != mayAnswer {
			t.Errorf("%q logged = %v, want %v\n%s", line, !mayAnswer, mayAnswer, run.log)
		}
	}
}

// addInterfaceSettings puts a setting into the file at path that an earlier version had,
// and interfaces to watch: without a license Seed watches one of a kind, and the one in
// use counts, so one of the two is left whatever this host uses.
func addInterfaceSettings(t *testing.T, path string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	added := `{"interface": {"default": "eth0", "monitored": [{"name": "wired9"}, {"name": "wireless9", "wireless": true}]},`
	data = append([]byte(added), bytes.TrimPrefix(data, []byte("{"))...)
	if err = os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// markUnanswered leaves the updater's mark in dataDir. Unless mayAnswer, the mark cannot be
// taken back: the name it would get belongs to something else.
func markUnanswered(t *testing.T, bin, dataDir string, mayAnswer bool) string {
	t.Helper()
	mark := filepath.Join(dataDir, "update-unanswered.json")
	raw, err := json.Marshal(map[string]string{"version": builtVersion(t, bin)})
	if err == nil {
		err = os.WriteFile(mark, raw, 0o600)
	}
	if err == nil && !mayAnswer {
		err = os.MkdirAll(filepath.Join(dataDir, "update-answered.json", "in the way"), 0o700)
	}
	if err != nil {
		t.Fatal(err)
	}
	return mark
}

// daemonRun is how a run of the daemon went. status is only one if it ended by itself.
type daemonRun struct {
	answered bool
	status   int
	log      string
}

// startUntilItAnswers runs the daemon until it has answered a request and started its
// work, or until it ends.
func startUntilItAnswers(t *testing.T, bin, runDir string, port int) daemonRun {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	cmd := daemonCommand(ctx, bin, runDir)
	output, err := os.Create(filepath.Join(runDir, "daemon.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer output.Close()
	cmd.Stdout, cmd.Stderr = output, output
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() {
		_ = cmd.Wait()
		close(ended)
	}()
	last, answered := startedWork()[len(startedWork())-1], false
	for {
		if !answered {
			answered = answers(ctx, runDir, port)
		}
		if answered && logged(readLog(output.Name()), last) {
			cancel()
			<-ended
			return daemonRun{answered: true, log: readLog(output.Name())}
		}
		select {
		case <-ended:
			if ctx.Err() != nil {
				t.Fatalf("it neither answered nor ended\n%s", readLog(output.Name()))
			}
			return daemonRun{answered, cmd.ProcessState.ExitCode(), readLog(output.Name())}
		case <-time.After(5 * time.Millisecond):
		}
	}
}

func answers(ctx context.Context, runDir string, port int) bool {
	transport, err := trustOnly(filepath.Join(runDir, "certs", "server.crt"))
	if err != nil {
		return false // not made yet
	}
	defer transport.CloseIdleConnections()
	url := fmt.Sprintf("https://localhost:%d/__version", port)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false
	}
	resp, err := (&http.Client{Transport: transport, Timeout: time.Second}).Do(req)
	if err != nil {
		return false
	}
	return resp.Body.Close() == nil
}

func trustOnly(certFile string) (*http.Transport, error) {
	cert, err := os.ReadFile(certFile)
	if err != nil {
		return nil, err
	}
	trusted := x509.NewCertPool()
	if !trusted.AppendCertsFromPEM(cert) {
		return nil, errors.New("no certificate in " + certFile)
	}
	return &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: trusted}}, nil
}

// copyDatabase puts a database of this version at path. behind takes the record of
// its last migration out, so that a start has one to run.
func copyDatabase(t *testing.T, path string, behind bool) {
	t.Helper()
	db := dbtest.Open(t)
	if behind {
		if _, err := db.Exec(t.Context(),
			"DELETE FROM goose_db_version WHERE id = (SELECT MAX(id) FROM goose_db_version)"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.Exec(t.Context(), "VACUUM INTO ?", path); err != nil {
		t.Fatal(err)
	}
}

// builtVersion is the version of the program bin. The test's own is another one: only
// the built program has the commit in it.
func builtVersion(t *testing.T, bin string) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), bin, "version", "--json").Output()
	if err != nil {
		t.Fatal(err)
	}
	var built struct {
		Version string `json:"version"`
	}
	if err = json.Unmarshal(out, &built); err != nil || built.Version == "" {
		t.Fatalf("seed version --json: %v\n%s", err, out)
	}
	return strings.TrimPrefix(built.Version, "v")
}
