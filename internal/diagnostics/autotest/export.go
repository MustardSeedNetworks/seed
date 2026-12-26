package autotest

// export.go renders a record as CSV (P-E2). JSON needs no renderer: the export
// is the Report, which ParseRecord reads back. Both are for programs, so they
// carry the codes; export_pdf.go is the one people read.

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// CSV renders r with one row per stage, each carrying the record's fields so
// a spreadsheet of many exports can be filtered by jack or asset. A record
// with no stages is one row with the stage columns empty. prev is the run r
// re-tests, or nil: its id and each stage's earlier outcome close the row, so
// a fix reads as before and after on the same line.
func CSV(r, prev *Report) ([]byte, error) {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	record := []string{
		r.ID, r.Interface, r.JackLabel, r.AssetTag, r.StartedAt.UTC().Format(time.RFC3339),
		string(r.Verdict), strconv.FormatInt(r.DurationMs, 10),
	}
	prevID := ""
	if prev != nil {
		prevID = prev.ID
	}
	rows := [][]string{{
		"id", "interface", "jackLabel", "assetTag", "startedAt", "verdict", "durationMs",
		"stage", "outcome", "reason", "message", "readings", "stageDurationMs",
		"previousId", "previousOutcome",
	}}
	if len(r.Stages) == 0 {
		rows = append(rows, append(record, "", "", "", "", "", "", prevID, ""))
	}
	for _, st := range r.Stages {
		rows = append(rows, append(slices.Clone(record),
			string(st.Stage), string(st.Outcome), string(st.Reason), st.Message,
			readingsText(st.Readings), strconv.FormatInt(st.DurationMs, 10),
			prevID, string(prev.outcomeOf(st.Stage))))
	}
	for _, row := range rows {
		for i := range row {
			row[i] = neutralizeFormula(row[i])
		}
	}
	if err := w.WriteAll(rows); err != nil {
		return nil, fmt.Errorf("write csv: %w", err)
	}
	return buf.Bytes(), nil
}

// outcomeOf is the outcome r gave a stage, or empty when r is nil or did not
// run it.
func (r *Report) outcomeOf(stage StageName) Outcome {
	if r == nil {
		return ""
	}
	for _, st := range r.Stages {
		if st.Stage == stage {
			return st.Outcome
		}
	}
	return ""
}

func readingsText(rs []Reading) string {
	parts := make([]string, 0, len(rs))
	for _, rd := range rs {
		parts = append(parts, rd.Label+"="+rd.Value)
	}
	return strings.Join(parts, "; ")
}

// neutralizeFormula keeps a spreadsheet from evaluating a cell an operator
// typed (a jack label) or a check echoed (an error message) as a formula, by
// the OWASP CSV-injection rule: a leading = + - @ tab or CR gets a quote.
func neutralizeFormula(v string) string {
	if v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) {
		return "'" + v
	}
	return v
}
