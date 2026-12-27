package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/diagnostics/qos"
	"github.com/MustardSeedNetworks/seed/internal/license"
	"github.com/MustardSeedNetworks/seed/internal/license/licensetest"
	"github.com/MustardSeedNetworks/seed/internal/platform/jobs"
)

// fakeQoS records what each half was handed and, when hold is set, keeps the
// listen open until the job is cancelled, returning what it "read" as the
// real listen does.
type fakeQoS struct {
	sent  qos.SendRequest
	heard qos.ListenRequest
	local qos.SingleHostRequest
	hold  bool
	err   error
}

func (f *fakeQoS) send(_ context.Context, req qos.SendRequest) (*qos.SendResult, error) {
	f.sent = req
	if f.err != nil {
		return nil, f.err
	}
	return &qos.SendResult{Target: req.Target, Port: req.Port, RunID: "0000000000000001", Marked: true}, nil
}

func (f *fakeQoS) listen(ctx context.Context, req qos.ListenRequest) (*qos.ListenResult, error) {
	f.heard = req
	if f.err != nil {
		return nil, f.err
	}
	if f.hold {
		<-ctx.Done()
	}
	return &qos.ListenResult{Port: req.Port, Probes: 30, DSCPObserved: true}, nil
}

func (f *fakeQoS) singleHost(_ context.Context, req qos.SingleHostRequest) (*qos.SingleHostResult, error) {
	f.local = req
	if f.err != nil {
		return nil, f.err
	}
	return &qos.SingleHostResult{SendInterface: req.SendInterface, Probes: 12, Preserved: true}, nil
}

func submitQoS(t *testing.T, fake *fakeQoS, kind, params string) (*jobs.Runner, string) {
	t.Helper()
	srv, runner := newJobsTestServer(t, jobs.Config{})
	srv.registerQoSKinds(fake.send, fake.listen, fake.singleHost)
	id, err := runner.Submit(kind, json.RawMessage(params))
	if err != nil {
		t.Fatalf("Submit %s: %v", kind, err)
	}
	return runner, id
}

func TestQoSKindsPassTheRequestThrough(t *testing.T) {
	t.Parallel()

	fake := &fakeQoS{}
	runner, id := submitQoS(t, fake, qosSendJobKind,
		`{"target":"192.0.2.7","port":5004,"dscp":[46,0],"count":3}`)
	j := waitForState(t, runner, id, jobs.StateSucceeded)
	wantSend := qos.SendRequest{Target: "192.0.2.7", Port: 5004, DSCP: []int{46, 0}, Count: 3}
	if !reflect.DeepEqual(fake.sent, wantSend) {
		t.Fatalf("send got %+v, want %+v", fake.sent, wantSend)
	}
	if res, ok := j.Result.(*qos.SendResult); !ok || res.RunID != "0000000000000001" {
		t.Fatalf("send result = %#v", j.Result)
	}

	runner, id = submitQoS(t, fake, qosListenJobKind, `{"port":5004,"family":"ipv6","durationSeconds":20}`)
	j = waitForState(t, runner, id, jobs.StateSucceeded)
	if want := (qos.ListenRequest{Port: 5004, Family: "ipv6", DurationSeconds: 20}); fake.heard != want {
		t.Fatalf("listen got %+v, want %+v", fake.heard, want)
	}
	if res, ok := j.Result.(*qos.ListenResult); !ok || res.Probes != 30 {
		t.Fatalf("listen result = %#v", j.Result)
	}

	runner, id = submitQoS(t, fake, qosSingleHostJobKind,
		`{"sendInterface":"wlan0","captureInterface":"eth0","dscp":[46],"count":4}`)
	j = waitForState(t, runner, id, jobs.StateSucceeded)
	wantLocal := qos.SingleHostRequest{SendInterface: "wlan0", CaptureInterface: "eth0", DSCP: []int{46}, Count: 4}
	if !reflect.DeepEqual(fake.local, wantLocal) {
		t.Fatalf("single-host got %+v, want %+v", fake.local, wantLocal)
	}
	if res, ok := j.Result.(*qos.SingleHostResult); !ok || res.Probes != 12 {
		t.Fatalf("single-host result = %#v", j.Result)
	}
}

// Stopping a listen is how the operator says the far side has finished, so a
// cancelled listen succeeds with what it read rather than discarding it.
func TestCancelledQoSListenKeepsItsResult(t *testing.T) {
	t.Parallel()

	runner, id := submitQoS(t, &fakeQoS{hold: true}, qosListenJobKind, `{"port":5004}`)
	waitForState(t, runner, id, jobs.StateRunning)
	if err := runner.Cancel(id); err != nil {
		t.Fatalf("Cancel: %v", err)
	}
	j := waitForState(t, runner, id, jobs.StateSucceeded)
	if res, ok := j.Result.(*qos.ListenResult); !ok || res.Probes != 30 {
		t.Fatalf("result = %#v, want the partial listen", j.Result)
	}
}

func TestQoSKindsRejectBadParams(t *testing.T) {
	t.Parallel()

	cases := map[string]struct{ kind, params string }{
		"send missing":         {qosSendJobKind, ``},
		"send not json":        {qosSendJobKind, `{`},
		"send unknown field":   {qosSendJobKind, `{"target":"192.0.2.7","port":5004,"ttl":4}`},
		"listen missing":       {qosListenJobKind, ``},
		"listen unknown field": {qosListenJobKind, `{"port":5004,"interface":"en0"}`},
		"single-host missing":  {qosSingleHostJobKind, ``},
		"single-host unknown": {
			qosSingleHostJobKind,
			`{"sendInterface":"wlan0","captureInterface":"eth0","port":5004}`,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			runner, id := submitQoS(t, &fakeQoS{}, tc.kind, tc.params)
			if j := waitForState(t, runner, id, jobs.StateFailed); !strings.Contains(j.Err, "qos") {
				t.Fatalf("Err = %q, want it to name the kind", j.Err)
			}
		})
	}
}

func TestQoSKindsReportTheirError(t *testing.T) {
	t.Parallel()

	runner, id := submitQoS(t, &fakeQoS{err: qos.ErrTarget}, qosSendJobKind, `{"target":"239.1.1.1","port":5004}`)
	if j := waitForState(t, runner, id, jobs.StateFailed); !strings.Contains(j.Err, qos.ErrTarget.Error()) {
		t.Fatalf("Err = %q, want %q", j.Err, qos.ErrTarget)
	}
}

// The production registration, not a test double: each half refuses a bad
// request before any socket opens, which proves the kinds are wired to
// the qos package's checks rather than being unknown kinds.
func TestServerRegistersTheQoSKinds(t *testing.T) {
	t.Parallel()

	for kind, tc := range map[string]struct {
		params string
		want   error
	}{
		qosSendJobKind:       {`{"target":"239.1.1.1","port":5004}`, qos.ErrTarget},
		qosListenJobKind:     {`{"port":0}`, qos.ErrPort},
		qosSingleHostJobKind: {`{"sendInterface":"eth0","captureInterface":"eth0"}`, qos.ErrInterfaces},
	} {
		srv, runner := newJobsTestServer(t, jobs.Config{})
		srv.registerJobKinds()
		id, err := runner.Submit(kind, json.RawMessage(tc.params))
		if err != nil {
			t.Fatalf("Submit %s: %v", kind, err)
		}
		if j := waitForState(t, runner, id, jobs.StateFailed); !strings.Contains(j.Err, tc.want.Error()) {
			t.Fatalf("%s Err = %q, want %q", kind, j.Err, tc.want)
		}
	}
}

// managerFor is a manager with a test license for tier, or none for Free.
func managerFor(t *testing.T, tier license.Tier) *license.Manager {
	t.Helper()
	issuer := licensetest.NewIssuer(t)
	mgr, err := license.NewManagerWith(issuer.Verifier, t.TempDir())
	if err != nil {
		t.Fatalf("license manager: %v", err)
	}
	if tier != license.TierFree {
		if res := mgr.Activate(issuer.Key(t, tier, time.Time{})); !res.Success {
			t.Fatalf("activate: %s", res.Message)
		}
	}
	return mgr
}

// newLicensedJobsServer is a jobs server with the fake QoS halves and an
// ungated echo kind registered, running under a license for tier.
func newLicensedJobsServer(t *testing.T, tier license.Tier) *Server {
	t.Helper()
	srv, runner := newJobsTestServer(t, jobs.Config{})
	ApproveInterfacesForTest(t, srv, "wlan0", "eth0")
	fake := &fakeQoS{}
	srv.registerQoSKinds(fake.send, fake.listen, fake.singleHost)
	if err := runner.Register("echo", okKind("ok")); err != nil {
		t.Fatalf("Register: %v", err)
	}
	srv.licenseMgr = managerFor(t, tier)
	return srv
}

// The DSCP check is sold at Pro (owner 2026-09-24). Both halves arrive through
// POST /jobs, which every tier reaches, so the kind is the boundary: the route
// gate cannot express it. The fake halves are registered on every tier, so a
// missing gate shows up as a created job.
func TestQoSKindsRequireDSCPVerification(t *testing.T) {
	t.Parallel()

	const (
		send   = `{"target":"192.0.2.7","port":5004}`
		listen = `{"port":5004}`
		local  = `{"sendInterface":"wlan0","captureInterface":"eth0"}`
	)
	cases := []struct {
		name         string
		tier         license.Tier
		kind, params string
		gated        bool
	}{
		{"free send", license.TierFree, qosSendJobKind, send, true},
		{"free listen", license.TierFree, qosListenJobKind, listen, true},
		{"free single-host", license.TierFree, qosSingleHostJobKind, local, true},
		{"free echo", license.TierFree, "echo", `{}`, false},
		{"starter send", license.TierStarter, qosSendJobKind, send, true},
		{"starter listen", license.TierStarter, qosListenJobKind, listen, true},
		{"starter single-host", license.TierStarter, qosSingleHostJobKind, local, true},
		{"starter echo", license.TierStarter, "echo", `{}`, false},
		{"pro send", license.TierPro, qosSendJobKind, send, false},
		{"pro listen", license.TierPro, qosListenJobKind, listen, false},
		{"pro single-host", license.TierPro, qosSingleHostJobKind, local, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			srv := newLicensedJobsServer(t, tc.tier)
			body, _ := json.Marshal(CreateJobRequest{Kind: tc.kind, Params: json.RawMessage(tc.params)})
			w := httptest.NewRecorder()
			srv.handleJobs(w, httptest.NewRequest(http.MethodPost, APIVersionPrefix+"/jobs", bytes.NewReader(body)))

			if !tc.gated {
				if w.Code != http.StatusCreated {
					t.Fatalf("status = %d, want 201; body=%s", w.Code, w.Body.String())
				}
				return
			}
			if w.Code != http.StatusUnprocessableEntity {
				t.Fatalf("status = %d, want 422; body=%s", w.Code, w.Body.String())
			}
			var gate featureGate
			if err := json.NewDecoder(w.Body).Decode(&gate); err != nil {
				t.Fatalf("decode 422 body: %v", err)
			}
			if gate.RequiredFeature != dscpVerificationFeature {
				t.Errorf("requiredFeature = %q, want %q", gate.RequiredFeature, dscpVerificationFeature)
			}
			// Location is set only once Submit has created the job.
			if loc := w.Header().Get("Location"); loc != "" {
				t.Errorf("refused with 422 but created %s", loc)
			}
		})
	}
}
