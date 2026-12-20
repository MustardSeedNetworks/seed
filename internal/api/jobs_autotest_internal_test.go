package api

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/diagnostics/autotest"
	"github.com/MustardSeedNetworks/seed/internal/ifapproval"
	"github.com/MustardSeedNetworks/seed/internal/netif"
	"github.com/MustardSeedNetworks/seed/internal/platform/jobs"
	"github.com/MustardSeedNetworks/seed/internal/testutil"
)

// keepStore is the record store a run sees: insert keeps, latest answers the
// re-test lookup (none by default).
type keepStore struct {
	insert func(context.Context, *autotest.Report) error
	latest func(ctx context.Context, jack, asset string) (*autotest.Report, error)
}

func (k keepStore) Insert(ctx context.Context, r *autotest.Report) error { return k.insert(ctx, r) }

func (keepStore) Get(context.Context, string) (*autotest.Report, error) {
	return nil, autotest.ErrNotFound
}

func (keepStore) List(context.Context) ([]autotest.Report, error) { return nil, nil }

func (k keepStore) LatestForLabel(ctx context.Context, jack, asset string) (*autotest.Report, error) {
	if k.latest == nil {
		return nil, autotest.ErrNotFound
	}
	return k.latest(ctx, jack, asset)
}

func submitAutotest(t *testing.T, stages []autotest.Stage, params string) (*jobs.Runner, string) {
	t.Helper()
	return submitAutotestKeeping(t, stages, params, func(context.Context, *autotest.Report) error { return nil })
}

func submitAutotestKeeping(
	t *testing.T,
	stages []autotest.Stage,
	params string,
	keep func(context.Context, *autotest.Report) error,
) (*jobs.Runner, string) {
	t.Helper()
	return submitAutotestTo(t, stages, params, keepStore{insert: keep})
}

func submitAutotestTo(
	t *testing.T,
	stages []autotest.Stage,
	params string,
	store autotest.Store,
) (*jobs.Runner, string) {
	t.Helper()
	_, runner := newJobsTestServer(t, jobs.Config{})
	handler := newAutotestHandler(func() string { return "eth1" }, func(string) error { return nil }, stages, store)
	if err := runner.Register(autotestJobKind, handler); err != nil {
		t.Fatalf("Register: %v", err)
	}
	id, err := runner.Submit(autotestJobKind, json.RawMessage(params))
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	return runner, id
}

func TestAutotestKindRunsEveryStageOnTheSelectedInterface(t *testing.T) {
	t.Parallel()

	var gotIface string
	var gotReq autotest.Spec
	stages := []autotest.Stage{
		{Name: autotest.StageLink, Run: func(context.Context, string, autotest.Spec) autotest.StageReport {
			return autotest.StageReport{Outcome: autotest.OutcomeFail, Reason: autotest.ReasonNoCarrier}
		}},
		{Name: autotest.StageVLAN, Run: func(_ context.Context, iface string, req autotest.Spec) autotest.StageReport {
			gotIface, gotReq = iface, req
			return autotest.StageReport{Outcome: autotest.OutcomePass}
		}},
	}
	runner, id := submitAutotest(t, stages, `{"expectedVlan":10}`)
	j := waitForState(t, runner, id, jobs.StateSucceeded)

	res, ok := j.Result.(*autotest.Report)
	if !ok {
		t.Fatalf("result = %#v, want an AutoTest result", j.Result)
	}
	if res.Verdict != autotest.OutcomeFail || len(res.Stages) != 2 || res.Stages[0].Stage != autotest.StageLink {
		t.Fatalf("result = %+v, want a failed run naming the link stage, with both stages", res)
	}
	if gotIface != "eth1" || gotReq.ExpectedVLAN != 10 {
		t.Fatalf("stage got %q %+v, want eth1 and expectedVlan 10", gotIface, gotReq)
	}
}

// D-SEED-128: a run on an interface no administrator approved fails before
// any stage touches it, with the refusal's code and hint.
func TestAutotestKindRefusesAnUnapprovedInterface(t *testing.T) {
	t.Parallel()

	s, runner := newJobsTestServer(t, jobs.Config{})
	s.interfaces = ifapproval.Own(filepath.Join(t.TempDir(), ifapproval.FileName))
	ran := false
	stages := []autotest.Stage{
		{Name: autotest.StageLink, Run: func(context.Context, string, autotest.Spec) autotest.StageReport {
			ran = true
			return autotest.StageReport{Outcome: autotest.OutcomePass}
		}},
	}
	iface := loopbackName(t)
	handler := newAutotestHandler(func() string { return iface }, s.interfaceGate(actionAutotest), stages,
		keepStore{insert: func(context.Context, *autotest.Report) error { return nil }})
	if err := runner.Register(autotestJobKind, handler); err != nil {
		t.Fatalf("Register: %v", err)
	}
	id, err := runner.Submit(autotestJobKind, json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	j := waitForState(t, runner, id, jobs.StateFailed)
	if j.ErrCode != string(apierr.InterfaceNotApproved) ||
		!strings.Contains(j.ErrHint, "seed interface approve "+iface) {
		t.Fatalf("job failed with %q / %q, want interface_not_approved naming the command", j.ErrCode, j.ErrHint)
	}
	if ran {
		t.Fatal("a stage ran on the unapproved interface")
	}
}

func TestAutotestKindRejectsUnknownParams(t *testing.T) {
	t.Parallel()

	runner, id := submitAutotest(t, nil, `{"bogus":true}`)
	j := waitForState(t, runner, id, jobs.StateFailed)
	if !strings.Contains(j.Err, "invalid autotest params") {
		t.Fatalf("error = %q, want an invalid-params error", j.Err)
	}
}

// P-E2: a run carries its labels and is kept before the job reports it, under
// the id the job hands back.
func TestAutotestKindKeepsTheLabelledRun(t *testing.T) {
	t.Parallel()

	var kept *autotest.Report
	stages := []autotest.Stage{fixedStage(autotest.StageLink, autotest.OutcomePass)}
	runner, id := submitAutotestKeeping(t, stages, `{"jackLabel":"3F-R301-P07","assetTag":"PP-0042"}`,
		func(_ context.Context, r *autotest.Report) error {
			kept = r
			return nil
		})
	j := waitForState(t, runner, id, jobs.StateSucceeded)

	res, ok := j.Result.(*autotest.Report)
	if !ok || kept != res {
		t.Fatalf("result = %#v, kept = %#v, want the kept record", j.Result, kept)
	}
	if res.ID == "" || res.JackLabel != "3F-R301-P07" || res.AssetTag != "PP-0042" {
		t.Fatalf("record = %+v, want an id and both labels", res)
	}
}

func TestAutotestKindFailsWhenTheRunCannotBeKept(t *testing.T) {
	t.Parallel()

	stages := []autotest.Stage{fixedStage(autotest.StageLink, autotest.OutcomePass)}
	runner, id := submitAutotestKeeping(t, stages, `{}`,
		func(context.Context, *autotest.Report) error { return autotest.ErrUnavailable })
	j := waitForState(t, runner, id, jobs.StateFailed)
	if !strings.Contains(j.Err, "keep autotest result") {
		t.Fatalf("error = %q, want the keep failure", j.Err)
	}
}

func TestAutotestKindRejectsABadLabel(t *testing.T) {
	t.Parallel()

	ran := false
	stages := []autotest.Stage{
		{Name: autotest.StageLink, Run: func(context.Context, string, autotest.Spec) autotest.StageReport {
			ran = true
			return autotest.StageReport{Outcome: autotest.OutcomePass}
		}},
	}
	runner, id := submitAutotestKeeping(t, stages, `{"jackLabel":"a\u0007b"}`,
		func(context.Context, *autotest.Report) error { return errors.New("must not be kept") })
	j := waitForState(t, runner, id, jobs.StateFailed)
	if ran || !strings.Contains(j.Err, "invalid autotest params") {
		t.Fatalf("ran = %v, error = %q, want the label refused before any stage", ran, j.Err)
	}
}

// seed#4132: a labelled run names the earlier run of the same label it
// re-tests; an unlabelled run claims none, and a lookup that fails fails the
// run rather than keeping a record that silently lost its link.
func TestAutotestKindLinksTheRunItRetests(t *testing.T) {
	t.Parallel()

	const prevID = "6f1c1d3e-0000-4000-8000-000000000001"
	found := func(_ context.Context, jack, asset string) (*autotest.Report, error) {
		if jack != "J1" || asset != "" {
			return nil, autotest.ErrNotFound
		}
		return &autotest.Report{ID: prevID}, nil
	}
	tests := []struct {
		name     string
		params   string
		latest   func(context.Context, string, string) (*autotest.Report, error)
		wantPrev string
		wantErr  string
	}{
		{name: "re-test of a stored label", params: `{"jackLabel":"J1"}`, latest: found, wantPrev: prevID},
		{name: "first run of a label", params: `{"jackLabel":"J2"}`, latest: found},
		{
			name:   "unlabelled run looks nothing up",
			params: `{}`,
			latest: func(context.Context, string, string) (*autotest.Report, error) {
				return nil, errors.New("must not be called")
			},
		},
		{
			name:   "lookup fails",
			params: `{"jackLabel":"J1"}`,
			latest: func(context.Context, string, string) (*autotest.Report, error) {
				return nil, autotest.ErrUnavailable
			},
			wantErr: "find the previous autotest result",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var kept *autotest.Report
			store := keepStore{
				insert: func(_ context.Context, r *autotest.Report) error { kept = r; return nil },
				latest: tc.latest,
			}
			stages := []autotest.Stage{fixedStage(autotest.StageLink, autotest.OutcomePass)}
			runner, id := submitAutotestTo(t, stages, tc.params, store)
			if tc.wantErr != "" {
				j := waitForState(t, runner, id, jobs.StateFailed)
				if !strings.Contains(j.Err, tc.wantErr) || kept != nil {
					t.Fatalf("error = %q, kept = %v, want %q and nothing kept", j.Err, kept, tc.wantErr)
				}
				return
			}
			waitForState(t, runner, id, jobs.StateSucceeded)
			if kept == nil || kept.PreviousID != tc.wantPrev {
				t.Fatalf("kept = %+v, want previousId %q", kept, tc.wantPrev)
			}
		})
	}
}

func fixedStage(name autotest.StageName, o autotest.Outcome) autotest.Stage {
	return autotest.Stage{Name: name, Run: func(context.Context, string, autotest.Spec) autotest.StageReport {
		return autotest.StageReport{Outcome: o}
	}}
}

// seed#4257: NewServer registered the job kinds before it built the use-case
// stores, so the autotest handler held a nil record store and a run with empty
// params panicked at Insert. A run through the real constructor must end with
// its record kept.
func TestAutotestJobThroughNewServerKeepsItsRecord(t *testing.T) {
	// An interface no host has, so every stage answers at once from the mock
	// link and a socket that cannot open, never from the runner's own network.
	const iface = "seedtest0"
	link := *netif.DefaultMockConfig().Interfaces["eth0"]
	link.Name = iface
	approvals := ifapproval.Own(filepath.Join(t.TempDir(), ifapproval.FileName))
	if _, err := approvals.Approve(t.Context(), iface); err != nil {
		t.Fatalf("approve %s: %v", iface, err)
	}
	s := MustNewServer(t, Deps{
		Config:     testutil.NewConfigBuilder().WithInterface(iface).Build(),
		ConfigPath: filepath.Join(t.TempDir(), "seed.json"),
		NetManager: netif.NewMockManager(netif.MockManagerConfig{
			CurrentInterface: iface,
			Interfaces:       map[string]*netif.InterfaceInfo{iface: &link},
		}),
		Persistence: app.NewPersistence(newTestDB(t)),
		Interfaces:  approvals,
	})
	t.Cleanup(s.Close)

	id, err := s.jobsRunner().Submit(autotestJobKind, json.RawMessage(`{}`))
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	var job jobs.Job
	waitFor(t, "the autotest run ends", func() bool {
		job, _ = s.jobsRunner().Get(id)
		return job.State.Terminal()
	})
	if job.State != jobs.StateSucceeded {
		t.Fatalf("autotest job %s: %s", job.State, job.Err)
	}
	rep, ok := job.Result.(*autotest.Report)
	if !ok {
		t.Fatalf("result is %T, want *autotest.Report", job.Result)
	}
	if _, getErr := s.autotestResults.Get(t.Context(), rep.ID); getErr != nil {
		t.Fatalf("the run's record was not kept: %v", getErr)
	}
}
