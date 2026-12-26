package api

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/httpserver"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/database"
	"github.com/MustardSeedNetworks/seed/internal/database/dbtest"
)

// shutdownDrainTimeout bounds the drain in these tests. It is long enough that
// a correct shutdown never reaches it and short enough that a wrong ordering
// fails the test in seconds rather than at the Go test deadline.
const shutdownDrainTimeout = 3 * time.Second

// serveOnLoopback serves handler through roots' Serving on a loopback
// listener and records it as the server's own, which is what Shutdown drains.
// Tests drive real requests against the returned base URL with the client.
func serveOnLoopback(t *testing.T, s *Server, handler http.Handler) (*http.Client, string) {
	t.Helper()

	certDir := t.TempDir()
	ln, err := httpserver.Listen(t.Context(), httpserver.Config{
		Addr: "127.0.0.1:0", CertDir: certDir, Cert: SelfSignedCertOptions(), BeforeServing: s.answering,
	})
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	serving, err := httpserver.Start(&http.Server{Handler: handler, ReadHeaderTimeout: shutdownDrainTimeout}, ln)
	if err != nil {
		t.Fatalf("serve: %v", err)
	}
	s.serving.Store(serving)
	t.Cleanup(func() {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_ = serving.Drain(ctx)
	})

	cert, err := os.ReadFile(filepath.Join(certDir, httpserver.DefaultCertFileName))
	if err != nil {
		t.Fatal(err)
	}
	trusted := x509.NewCertPool()
	trusted.AppendCertsFromPEM(cert)
	_, port, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13, RootCAs: trusted}}
	t.Cleanup(transport.CloseIdleConnections)
	return &http.Client{Transport: transport}, "https://localhost:" + port
}

// get issues a plain GET bound to the test's context. The caller owns the body.
func get(ctx context.Context, client *http.Client, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	return client.Do(req)
}

// TestShutdownCompletesInFlightRequestBeforeClosingTheDatabase is #2748's
// discriminating case. Shutdown used to stop every service and close the
// database *before* it drained the HTTP server, so a request still in a
// handler when SIGTERM arrived ran on torn-down dependencies. The handler here
// parks until the shutdown is under way and only then touches the database:
// on the old ordering that read fails with "sql: database is closed".
func TestShutdownCompletesInFlightRequestBeforeClosingTheDatabase(t *testing.T) {
	s := NewTestServer()
	t.Cleanup(s.Close)
	db := newShutdownTestDB(t)
	SetTestPersistence(s, app.NewPersistence(db))

	entered := make(chan struct{})
	release := make(chan struct{})
	dbErr := make(chan error, 1)

	mux := http.NewServeMux()
	mux.HandleFunc("/inflight", func(w http.ResponseWriter, r *http.Request) {
		close(entered)
		<-release
		dbErr <- db.Ping(r.Context())
		w.WriteHeader(http.StatusOK)
	})
	client, baseURL := serveOnLoopback(t, s, mux)

	responses := make(chan *http.Response, 1)
	go func() {
		resp, err := get(t.Context(), client, baseURL+"/inflight")
		if err != nil {
			t.Errorf("in-flight GET: %v", err)
			responses <- nil
			return
		}
		responses <- resp
	}()

	<-entered // the request is in the handler, exactly where SIGTERM catches one

	shutdownDone := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), shutdownDrainTimeout)
		defer cancel()
		shutdownDone <- stop(ctx, s)
	}()

	// Give Shutdown a moment to get past the point where the old ordering had
	// already closed the database, then let the handler use it.
	time.Sleep(100 * time.Millisecond)
	close(release)

	if err := <-dbErr; err != nil {
		t.Errorf("in-flight handler reached the database: %v, want nil (the drain must precede the teardown)", err)
	}

	resp := <-responses
	if resp == nil {
		t.Fatal("in-flight request did not return a response")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("in-flight response = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	select {
	case err := <-shutdownDone:
		if err != nil {
			t.Errorf("Shutdown = %v, want nil", err)
		}
	case <-time.After(shutdownDrainTimeout):
		t.Fatal("Shutdown did not return")
	}
}

// TestShutdownReleasesSSEClientsSoTheDrainCompletes pins the constraint that
// makes "drain first" workable at all: an SSE handler parks on its client
// channel, so unless the hub is shut down before the drain — and unless the
// handler's unregister can give up once the hub's Run loop has gone — a single
// connected browser tab holds [http.Server.Shutdown] open until its deadline.
func TestShutdownReleasesSSEClientsSoTheDrainCompletes(t *testing.T) {
	s := NewTestServer()
	t.Cleanup(s.Close)
	go s.sseHub().Run()

	token := s.TestAccessToken(t, "admin")

	streaming := make(chan struct{})
	mux := http.NewServeMux()
	mux.HandleFunc("/events", func(w http.ResponseWriter, r *http.Request) {
		close(streaming)
		s.handleSSE(w, r)
	})
	client, baseURL := serveOnLoopback(t, s, mux)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, baseURL+"/events", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("SSE GET: %v", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("SSE response = %d, want %d", resp.StatusCode, http.StatusOK)
	}
	<-streaming

	// Read the initial state so the handler is parked in its event loop rather
	// than still writing.
	buf := make([]byte, 1)
	if _, err = resp.Body.Read(buf); err != nil {
		t.Fatalf("read SSE stream: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), shutdownDrainTimeout)
	defer cancel()

	start := time.Now()
	if err = s.Shutdown(ctx); err != nil {
		t.Errorf("Shutdown with an SSE client connected = %v, want nil", err)
	}
	if elapsed := time.Since(start); elapsed >= shutdownDrainTimeout {
		t.Errorf("Shutdown took %s: it waited out the drain deadline instead of releasing the SSE client", elapsed)
	}
}

// TestUnregisterClientGivesUpAfterTheHubStops covers the unregister half on its
// own. The hub's Run loop is the only reader of the unregister channel and it
// returns on shutdown, so a plain send would park the caller for ever.
func TestUnregisterClientGivesUpAfterTheHubStops(t *testing.T) {
	hub := NewSSEHub()
	go hub.Run()
	client := hub.newClient()
	hub.register <- client

	hub.Shutdown()

	returned := make(chan struct{})
	go func() {
		defer close(returned)
		hub.unregisterClient(client)
	}()

	select {
	case <-returned:
	case <-time.After(shutdownDrainTimeout):
		t.Fatal("unregisterClient blocked after the hub stopped")
	}
}

// stop ends s as the daemon does, with the database last.
func stop(ctx context.Context, s *Server) error {
	defer s.CloseDatabase(ctx)
	return s.Shutdown(ctx)
}

// newShutdownTestDB opens a throwaway SQLite database for the drain tests. It
// is deliberately NOT registered for cleanup close: stop closes it, which is
// part of the behaviour under test.
func newShutdownTestDB(t *testing.T) *database.DB {
	t.Helper()

	db, err := database.Open(dbtest.Path(t))
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	return db
}

// TestShutdownTearsDownEvenWhenTheDrainTimesOut is the other half of the
// ordering: a handler that never returns must not keep the teardown from
// running, or a wedged request would leak every background goroutine. The drain's failure is reported, not swallowed.
func TestShutdownTearsDownEvenWhenTheDrainTimesOut(t *testing.T) {
	s := NewTestServer()
	t.Cleanup(s.Close)
	stopped := make(chan struct{})
	s.maintenanceStopped = stopped
	s.stopMaintenanceLoop = func() { close(stopped) }

	entered := make(chan struct{})
	wedged := make(chan struct{})
	t.Cleanup(func() { close(wedged) })

	mux := http.NewServeMux()
	mux.HandleFunc("/wedged", func(_ http.ResponseWriter, _ *http.Request) {
		close(entered)
		<-wedged
	})
	client, baseURL := serveOnLoopback(t, s, mux)

	go func() {
		resp, getErr := get(t.Context(), client, baseURL+"/wedged")
		if getErr == nil {
			_ = resp.Body.Close()
		}
	}()
	<-entered

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	err := s.Shutdown(ctx)
	if err == nil {
		t.Error("Shutdown = nil, want the drain timeout reported")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Shutdown = %v, want a context.DeadlineExceeded", err)
	}
	select {
	case <-stopped:
	default:
		t.Error("the maintenance loop still runs after a timed-out drain: the teardown was skipped")
	}
}

// TestRegisterClientGivesUpAfterTheHubStops is unregisterClient's twin. The
// register channel is unbuffered with Run() as its only reader too, so an SSE
// request accepted just before the hub stops would park here and hold the drain
// open for the whole deadline.
func TestRegisterClientGivesUpAfterTheHubStops(t *testing.T) {
	hub := NewSSEHub()
	go hub.Run()
	hub.Shutdown()

	registered := make(chan bool, 1)
	go func() {
		registered <- hub.registerClient(hub.newClient())
	}()

	select {
	case took := <-registered:
		if took {
			t.Error("registerClient = true after the hub stopped, want false")
		}
	case <-time.After(shutdownDrainTimeout):
		t.Fatal("registerClient blocked after the hub stopped")
	}
}

// A stop signal can arrive before the listener is bound; the drain then has
// nothing to wait for and must not block or fail the shutdown.
func TestDrainBeforeTheListenerIsBound(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithTimeout(context.Background(), shutdownDrainTimeout)
	defer cancel()
	if err := (&Server{}).drainHTTP(ctx); err != nil {
		t.Fatalf("drainHTTP before bind = %v, want nil", err)
	}
}

// Shutdown used to signal the maintenance loop and close the database at once,
// so a sweep already under way ran on a closed database.
func TestShutdownWaitsForTheMaintenanceLoopBeforeClosingTheDatabase(t *testing.T) {
	s := NewTestServer()
	t.Cleanup(s.Close)
	db := newShutdownTestDB(t)
	SetTestPersistence(s, app.NewPersistence(db))

	stopped := make(chan struct{})
	pinged := make(chan error, 1)
	s.maintenanceStopped = stopped
	s.stopMaintenanceLoop = func() {
		go func() {
			defer close(stopped)
			time.Sleep(100 * time.Millisecond) // the rest of the sweep
			pinged <- db.Ping(context.Background())
		}()
	}

	if err := stop(t.Context(), s); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if err := <-pinged; err != nil {
		t.Errorf("the maintenance loop reached the database: %v, want nil", err)
	}
}

// The loop is mid-pass when shutdown starts: an open transaction holds the one
// write connection its size-cap update needs, so its first pass cannot end. A
// stop it could only see between passes left it running after the server.
func TestShutdownStopsAMaintenanceLoopThatIsBusy(t *testing.T) {
	s := NewTestServer()
	t.Cleanup(s.Close)
	db := newShutdownTestDB(t)
	SetTestPersistence(s, app.NewPersistence(db))
	tx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	s.startMaintenance(0)
	done := make(chan error, 1)
	go func() { done <- s.Shutdown(context.Background()) }()
	select {
	case <-s.maintenanceStopped:
	case <-time.After(shutdownDrainTimeout):
		t.Error("Shutdown did not stop a busy maintenance loop")
	}
	// The close checkpoints on the write connection, so it needs it back.
	_ = tx.Rollback()
	if err = <-done; err != nil {
		t.Errorf("Shutdown: %v", err)
	}
	s.CloseDatabase(context.Background())
}
