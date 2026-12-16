package autotest_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/seed/internal/diagnostics/autotest"
)

func TestSpecValidateLabels(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		spec autotest.Spec
		ok   bool
	}{
		{"empty", autotest.Spec{}, true},
		{"typical", autotest.Spec{JackLabel: "B2-3F-R301-P07", AssetTag: "PP-0042"}, true},
		{"64 characters of UTF-8", autotest.Spec{JackLabel: strings.Repeat("é", 64)}, true},
		{"65 characters", autotest.Spec{AssetTag: strings.Repeat("x", 65)}, false},
		{"control character", autotest.Spec{JackLabel: "a\nb"}, false},
		{"invalid UTF-8", autotest.Spec{JackLabel: "\xff"}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if err := tc.spec.Validate(); (err == nil) != tc.ok {
				t.Fatalf("Validate() = %v, want ok=%v", err, tc.ok)
			}
		})
	}
}

// A run's JSON parses back into the same record.
func TestParseRecordRoundTrip(t *testing.T) {
	t.Parallel()

	stages := []autotest.Stage{
		fixed(autotest.StageLink, autotest.OutcomePass),
		fixed(autotest.StageDNS, autotest.OutcomeWarn),
	}
	rep := autotest.Run(t.Context(), "eth0", autotest.Spec{JackLabel: "J1", AssetTag: "A1"}, stages, func(float64) {})
	data, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	got, err := autotest.ParseRecord(data)
	if err != nil {
		t.Fatalf("ParseRecord: %v", err)
	}
	again, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if string(again) != string(data) {
		t.Fatalf("round trip changed the record:\n got %s\nwant %s", again, data)
	}
}

func TestParseRecordRefusesTrailingData(t *testing.T) {
	t.Parallel()

	rep := autotest.Run(t.Context(), "eth0", autotest.Spec{}, nil, func(float64) {})
	data, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = autotest.ParseRecord(append(data, data...)); err == nil {
		t.Fatal("ParseRecord accepted two records")
	}
}

func TestParseRecordGradesUnknown(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		stages  []autotest.Stage
		edit    func(*autotest.Report)
		wantErr bool
	}{
		{
			name: "an errored stage is unknown",
			stages: []autotest.Stage{
				fixed(autotest.StageLink, autotest.OutcomePass),
				fixed(autotest.StageDNS, autotest.OutcomeUnknown),
			},
		},
		{
			name:   "nothing answered is unknown",
			stages: []autotest.Stage{fixed(autotest.StageVLAN, autotest.OutcomeSkipped)},
		},
		{
			name:    "unknown claimed as pass",
			stages:  []autotest.Stage{fixed(autotest.StageDNS, autotest.OutcomeUnknown)},
			edit:    func(r *autotest.Report) { r.Verdict = autotest.OutcomePass },
			wantErr: true,
		},
		{
			name:    "all skipped claimed as pass",
			stages:  []autotest.Stage{fixed(autotest.StageVLAN, autotest.OutcomeSkipped)},
			edit:    func(r *autotest.Report) { r.Verdict = autotest.OutcomePass },
			wantErr: true,
		},
		{
			name:    "previousId on an unlabelled record",
			stages:  []autotest.Stage{fixed(autotest.StageDNS, autotest.OutcomeUnknown)},
			edit:    func(r *autotest.Report) { r.PreviousID = "6f1c1d3e-0000-4000-8000-000000000001" },
			wantErr: true,
		},
		{
			name:    "previousId naming the record itself",
			stages:  []autotest.Stage{fixed(autotest.StageDNS, autotest.OutcomeUnknown)},
			edit:    func(r *autotest.Report) { r.JackLabel, r.PreviousID = "J1", r.ID },
			wantErr: true,
		},
		{
			name:    "previousId that is not a uuid",
			stages:  []autotest.Stage{fixed(autotest.StageDNS, autotest.OutcomeUnknown)},
			edit:    func(r *autotest.Report) { r.JackLabel, r.PreviousID = "J1", "earlier" },
			wantErr: true,
		},
		{
			name:   "previousId on a labelled record",
			stages: []autotest.Stage{fixed(autotest.StageDNS, autotest.OutcomeUnknown)},
			edit: func(r *autotest.Report) {
				r.JackLabel, r.PreviousID = "J1", "6f1c1d3e-0000-4000-8000-000000000001"
			},
		},
		{
			name:    "an outcome no run reports",
			stages:  []autotest.Stage{fixed(autotest.StageDNS, autotest.OutcomePass)},
			edit:    func(r *autotest.Report) { r.Stages[0].Outcome = "maybe" },
			wantErr: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			rep := autotest.Run(t.Context(), "eth0", autotest.Spec{}, tc.stages, func(float64) {})
			if tc.edit != nil {
				tc.edit(rep)
			}
			data, err := json.Marshal(rep)
			if err != nil {
				t.Fatal(err)
			}
			got, err := autotest.ParseRecord(data)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ParseRecord error = %v, want error %v", err, tc.wantErr)
			}
			if err == nil && got.Verdict != autotest.OutcomeUnknown {
				t.Fatalf("verdict = %q, want unknown", got.Verdict)
			}
		})
	}
}
