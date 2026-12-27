package autotest

// export_pdf.go prints a record in the reader's language (P-E2).

import (
	"bytes"
	"embed"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/pdfdoc"
	"github.com/MustardSeedNetworks/roots/pkg/reporttext"
)

// locales is what the printed result says, in a file for each language.
//
//go:embed locales/*.json
var locales embed.FS

func resultTexts(language reporttext.Language) (*reporttext.Texts, error) {
	file, err := locales.ReadFile("locales/" + string(language) + ".json")
	if err != nil {
		return nil, reporttext.ErrLanguage
	}
	return reporttext.New(language, file)
}

// PDF layout, in millimetres on A4 portrait.
const (
	pdfMargin      = 15.0
	pdfLineH       = 6.0
	pdfTitleH      = 12.0
	pdfDetailH     = 4.0
	pdfLabelW      = 38.0
	pdfStageW      = 34.0
	pdfOutcomeW    = 26.0
	pdfDurationW   = 24.0
	pdfTitleSize   = 18.0
	pdfHeadingSize = 12.0
	pdfBodySize    = 10.0
	pdfDetailSize  = 8.0
)

// PDF renders r as a printable result in language: the labels first, since they
// are what ties the sheet to a port, then the verdict and every stage. With
// prev, the run r re-tests, each stage also shows its earlier outcome.
func PDF(r, prev *Report, language reporttext.Language) ([]byte, error) {
	words, err := resultTexts(language)
	if err != nil {
		return nil, err
	}
	pdf, err := pdfdoc.New()
	if err != nil {
		return nil, err
	}
	pdf.SetMargins(pdfMargin, pdfMargin, pdfMargin)
	pdf.SetAutoPageBreak(true, pdfMargin)
	pdf.AddPage()

	pdf.SetFont("B", pdfTitleSize)
	pdf.CellFormat(0, pdfTitleH, words.Say("title"), "", 1, "L", false, 0, "")

	verdict := func(r *Report) string { return strings.ToUpper(words.Code("outcome", string(r.Verdict))) }
	fields := [][2]string{
		{words.Say("record.jack"), r.JackLabel},
		{words.Say("record.asset"), r.AssetTag},
		{words.Say("record.interface"), r.Interface},
		{words.Say("record.started"), words.Moment(r.StartedAt.UTC())},
		{words.Say("record.duration"), durationText(words, r.DurationMs)},
		{words.Say("record.verdict"), verdict(r)},
		{words.Say("record.id"), r.ID},
	}
	if prev != nil {
		fields = append(fields, [2]string{words.Say("record.previous"), words.Say("record.previousValue",
			"id", prev.ID, "started", words.Moment(prev.StartedAt.UTC()), "verdict", verdict(prev))})
	}
	pdf.SetFont("", pdfBodySize)
	for _, f := range fields {
		pdf.CellFormat(pdfLabelW, pdfLineH, f[0], "", 0, "L", false, 0, "")
		pdf.MultiCell(0, pdfLineH, f[1], "", "L", false)
	}

	pdf.Ln(pdfLineH)
	addStages(pdf, words, r, prev)

	if err = words.Err(); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err = pdf.Output(&buf); err != nil {
		return nil, fmt.Errorf("render pdf: %w", err)
	}
	return buf.Bytes(), nil
}

// addStages prints the table of stages. The reason is the last column, because
// it is a sentence and may take several lines.
func addStages(pdf *pdfdoc.Document, words *reporttext.Texts, r, prev *Report) {
	pdf.SetFont("B", pdfHeadingSize)
	pdf.CellFormat(0, pdfLineH, words.Say("column.stages"), "", 1, "L", false, 0, "")

	row := func(border, stage, before, outcome, duration, reason string) {
		pdf.CellFormat(pdfStageW, pdfLineH, stage, border, 0, "L", false, 0, "")
		if prev != nil {
			pdf.CellFormat(pdfOutcomeW, pdfLineH, before, border, 0, "L", false, 0, "")
		}
		pdf.CellFormat(pdfOutcomeW, pdfLineH, outcome, border, 0, "L", false, 0, "")
		pdf.CellFormat(pdfDurationW, pdfLineH, duration, border, 0, "L", false, 0, "")
		pdf.MultiCell(0, pdfLineH, reason, border, "L", false)
	}
	pdf.SetFont("B", pdfBodySize)
	row("B", words.Say("column.stage"), words.Say("column.before"), words.Say("column.outcome"),
		words.Say("column.duration"), words.Say("column.reason"))

	for _, st := range r.Stages {
		before := "-"
		if outcome := prev.outcomeOf(st.Stage); outcome != "" {
			before = words.Code("outcome", string(outcome))
		}
		pdf.SetFont("", pdfBodySize)
		row("", words.Code("stage", string(st.Stage)), before, words.Code("outcome", string(st.Outcome)),
			durationText(words, st.DurationMs), words.Code("reason", string(st.Reason)))

		pdf.SetFont("", pdfDetailSize)
		for _, rd := range st.Readings {
			label, value := readingText(words, rd)
			pdf.SetX(pdfMargin + pdfStageW)
			pdf.MultiCell(0, pdfDetailH, label+": "+value, "", "L", false)
		}
		if text := explanation(words, st); text != "" {
			pdf.SetX(pdfMargin + pdfStageW)
			pdf.MultiCell(0, pdfDetailH, text, "", "L", false)
		}
	}
}

// explanation is what stopped st's check, in the reader's language where the
// record has a code for it. A cable fault's message only repeats the readings
// of its pairs.
func explanation(words *reporttext.Texts, st StageReport) string {
	switch {
	case st.Cause != "":
		return words.Code("cause", string(st.Cause))
	case st.Message == "" || st.Reason == ReasonCableFault:
		return ""
	}
	return words.Say("message", "text", st.Message)
}

// readingText words a reading. Names and addresses are printed as they are:
// only what a check measured or judged has another form in another language.
func readingText(words *reporttext.Texts, rd Reading) (string, string) {
	label := words.Code("reading", rd.Label)
	switch rd.Label {
	case "ssid", "bssid", "server", "address", "subnetMask", "gateway", "dnsServers", "hostname", "resolved":
		return label, rd.Value
	}
	if pair, found := strings.CutPrefix(rd.Label, pairLabel); found {
		label = words.Say("pair", "pair", pair)
	}
	parts := strings.Split(strings.Replace(rd.Value, "GHz", " GHz", 1), " ")
	for i, part := range parts {
		if number, err := strconv.ParseFloat(part, 64); err == nil {
			if _, decimals, found := strings.Cut(part, "."); found {
				parts[i] = words.Number(number, len(decimals))
			}
			continue
		}
		parts[i] = words.Code("value", part)
	}
	return label, strings.Join(parts, " ")
}

// durationText is ms as a person reads it.
func durationText(words *reporttext.Texts, ms int64) string {
	if ms < time.Second.Milliseconds() {
		return strconv.FormatInt(ms, 10) + " ms"
	}
	return words.Number(time.Duration(ms*int64(time.Millisecond)).Seconds(), 1) + " s"
}
