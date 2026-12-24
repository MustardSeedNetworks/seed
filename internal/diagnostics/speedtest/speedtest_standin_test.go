package speedtest_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/diagnostics/speedtest"
)

// standIn answers what a run asks of speedtest.net and of the server it picks.
type standIn struct {
	url       *url.URL
	noData    atomic.Bool // refuse downloads
	noUploads atomic.Bool
	slowUp    atomic.Bool // answer an upload only once it is the only one
	uploading atomic.Int32
	asked     atomic.Value // the server ID asked for
	loading   chan struct{}
}

func newStandIn(t *testing.T) *standIn {
	t.Helper()
	s := &standIn{loading: make(chan struct{}, 1)}
	srv := httptest.NewServer(s)
	t.Cleanup(srv.Close)
	s.url, _ = url.Parse(srv.URL)
	return s
}

func (s *standIn) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	upload := s.url.String() + "/speedtest/upload.php"
	switch {
	case r.URL.Path == "/api/js/servers":
		_, _ = fmt.Fprintf(w,
			`[{"id":"1","url":%q,"host":%q,"name":"Nearest","sponsor":"Stand-in","country":"Nowhere"}]`,
			upload, s.url.Host)
	case r.URL.Path == "/api/ios-config.php":
		id := r.URL.Query().Get("serverid")
		s.asked.Store(id)
		_, _ = fmt.Fprintf(
			w,
			`<settings><servers><server id="42" url=%q host=%q name="Chosen" sponsor="Stand-in" country="Nowhere"/></servers></settings>`,
			upload,
			s.url.Host,
		)
	case strings.HasSuffix(r.URL.Path, "/latency.txt"):
		_, _ = io.WriteString(w, "test=test")
	case r.Method == http.MethodGet && !s.noData.Load():
		select {
		case s.loading <- struct{}{}:
		default:
		}
		_, _ = w.Write(make([]byte, 1<<20))
	case r.Method == http.MethodPost && !s.noUploads.Load():
		s.uploading.Add(1)
		defer s.uploading.Add(-1)
		_, _ = io.Copy(io.Discard, r.Body)
		for s.slowUp.Load() && r.Context().Err() == nil {
			time.Sleep(50 * time.Millisecond)
			if s.uploading.Load() == 1 {
				return
			}
		}
	default:
		http.Error(w, "refused, with a page that is not a measurement", http.StatusServiceUnavailable)
	}
}

// RoundTrip sends every request to the stand-in, whatever host it names.
func (s *standIn) RoundTrip(req *http.Request) (*http.Response, error) {
	req = req.Clone(req.Context())
	req.URL.Scheme, req.URL.Host = s.url.Scheme, s.url.Host
	return http.DefaultTransport.RoundTrip(req)
}

// These tests do not run in parallel: the library's constructor writes to
// [http.DefaultClient].
const standInCapture = 500 * time.Millisecond

func TestRunTestMeasuresTheNearestServer(t *testing.T) {
	s := newStandIn(t)
	result, err := speedtest.NewTesterVia("", s, standInCapture).RunTest(t.Context())
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
	if result.Download <= 0 || result.Upload <= 0 || result.Server != "Nearest" {
		t.Errorf("result = %+v, want both rates above zero from Nearest", result)
	}
}

func TestRunTestUsesTheConfiguredServer(t *testing.T) {
	s := newStandIn(t)
	result, err := speedtest.NewTesterVia("42", s, standInCapture).RunTest(t.Context())
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
	if result.Server != "Chosen" || s.asked.Load() != "42" {
		t.Errorf("tested %q after asking for %v, want Chosen and 42", result.Server, s.asked.Load())
	}

	_, err = speedtest.NewTesterVia("43", s, standInCapture).RunTest(t.Context())
	if err == nil || !strings.Contains(err.Error(), "43") {
		t.Errorf("an unknown server ID: err = %v, want it named", err)
	}
}

func TestRunTestMeasuresASlowUplink(t *testing.T) {
	s := newStandIn(t)
	s.slowUp.Store(true)
	result, err := speedtest.NewTesterVia("", s, standInCapture).RunTest(t.Context())
	if err != nil {
		t.Fatalf("RunTest: %v", err)
	}
	if result.Upload <= 0 {
		t.Errorf("Upload = %v, want a rate above zero", result.Upload)
	}
}

func TestRunTestFailsWhenNothingWasMeasured(t *testing.T) {
	for name, refuse := range map[string]func(*standIn){
		"downloaded from": func(s *standIn) { s.noData.Store(true) },
		"uploaded to":     func(s *standIn) { s.noUploads.Store(true) },
	} {
		t.Run(name, func(t *testing.T) {
			s := newStandIn(t)
			refuse(s)
			tester := speedtest.NewTesterVia("", s, standInCapture)
			result, err := tester.RunTest(t.Context())
			if err == nil {
				t.Fatalf("RunTest = %+v, want an error", result)
			}
			if !strings.Contains(err.Error(), name) {
				t.Errorf("err = %v, want it to say what could not be %s", err, name)
			}
			if st := tester.GetStatus(); st.Running || st.Phase != "idle" {
				t.Errorf("status after a failure = %+v, want idle", st)
			}
		})
	}
}

func TestRunTestStopsMidMeasurement(t *testing.T) {
	s := newStandIn(t)
	tester := speedtest.NewTesterVia("", s, time.Minute)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := tester.RunTest(ctx)
		done <- err
	}()
	<-s.loading
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the run kept measuring after it was cancelled")
	}
	if st := tester.GetStatus(); st.Running || st.CurrentDownload != 0 {
		t.Errorf("status after a cancel = %+v, want nothing running", st)
	}
}

type brokenProxy struct{}

func (brokenProxy) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New(`invalid proxy address "http://user:SENTINEL@proxy"`)
}

func TestRunTestErrorOmitsTheProxy(t *testing.T) {
	_, err := speedtest.NewTesterVia("42", brokenProxy{}, standInCapture).RunTest(t.Context())
	if err == nil || strings.Contains(err.Error(), "SENTINEL") || !strings.Contains(err.Error(), "could not be read") {
		t.Errorf("err = %v, want the failure without the proxy's address", err)
	}
}
