package reporting_test

import (
	"html"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/roots/pkg/pdfdoc/pdfdoctest"
	"github.com/MustardSeedNetworks/roots/pkg/reporttext"
	"github.com/MustardSeedNetworks/roots/pkg/reporttext/reporttexttest"

	"github.com/MustardSeedNetworks/seed/internal/reporting"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/forecast"
)

func TestBothLanguagesHaveTheSameReportTexts(t *testing.T) {
	t.Parallel()
	english, err := os.ReadFile("locales/en.json")
	require.NoError(t, err)
	spanish, err := os.ReadFile("locales/es.json")
	require.NoError(t, err)
	reporttexttest.SameTexts(t, english, spanish)
}

// reportsIn is the text of each kind of report in a language, with every row,
// every empty table and every outlook in it, by kind.
func reportsIn(t *testing.T, language reporttext.Language) map[string][]string {
	t.Helper()
	const name = "zyx"
	texts := namedPDFsIn(t, language, name)
	at := time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC)
	window := reporting.DateRange{Start: at.AddDate(0, 0, -30), End: at}
	gen := &reporting.GeneratorService{}
	params := reporting.ReportParams{Language: language}
	read := func(kind string, pdf []byte, err error) {
		t.Helper()
		require.NoError(t, err)
		texts[kind] = pdfdoctest.Text(t, pdf)
	}

	for _, reportType := range []reporting.ReportType{
		reporting.ReportTypeExecutive, reporting.ReportTypeDetailed, reporting.ReportTypeVulnerability,
		reporting.ReportTypeCompliance, reporting.ReportTypeInventory, reporting.ReportTypePerformance,
		reporting.ReportTypeIncident, reporting.ReportTypeCustom, reporting.ReportTypeSummary,
		reporting.ReportTypeCapacity,
	} {
		report := &reporting.Report{Name: name, Type: reportType, Parameters: params}
		data := &reporting.AggregatedData{StartDate: window.Start, EndDate: window.End}
		pdf, err := gen.ExportGeneratePDF(report, data)
		read("aggregate "+string(reportType), pdf, err)
	}
	report := &reporting.Report{Name: name, Type: reporting.ReportTypeSummary, Parameters: params}

	pdf, err := gen.ExportGenerateSummaryPDF(report, &reporting.NetworkSummary{Window: window})
	read("empty summary", pdf, err)
	node := reporting.TopologyNode{Name: name, FirstSeen: at}
	pdf, err = gen.ExportGenerateSummaryPDF(report, &reporting.NetworkSummary{
		Window: window,
		Topology: reporting.TopologyChanges{
			NewNodes: slices.Repeat([]reporting.TopologyNode{node}, 12),
			NewLinks: []reporting.TopologyLink{{Source: name, Target: name, Type: "unknown", FirstSeen: at}},
		},
	})
	read("long summary", pdf, err)

	pdf, err = gen.ExportGenerateCapacityPDF(report, &reporting.CapacityForecast{Window: window, Threshold: 80})
	read("empty capacity", pdf, err)
	later := at.AddDate(0, 0, 20)
	pdf, err = gen.ExportGenerateCapacityPDF(report, &reporting.CapacityForecast{
		Window: window, Threshold: 80,
		Interfaces: []reporting.InterfaceForecast{
			{Outlook: forecast.Above, Target: name, IfName: name},
			{Outlook: forecast.Rising, Estimate: &later, Earliest: &at, Target: name, IfName: name},
			{Outlook: forecast.Beyond, Horizon: later, Target: name, IfName: name},
			{Outlook: forecast.Steady, TrendPerDay: -1.5, Target: name, IfName: name},
		},
	})
	read("capacity outlooks", pdf, err)
	return texts
}

// The Spanish reports share no word with the English ones but names, units,
// codes and the words both languages have.
func TestASpanishReportHasNoEnglishInIt(t *testing.T) {
	t.Parallel()
	zone, _ := time.Now().Zone()
	both := []string{
		"error", "http", "interfaces", "json", "lldp", "mbps", "ms", "no", "nov", "total", "utc", "zyx",
		"abc", "db", "def", // an IPv6 address
		strings.ToLower(zone),
	}
	english, spanish := reportsIn(t, reporttext.English), reportsIn(t, reporttext.Spanish)
	for kind := range english {
		for _, word := range reporttexttest.SharedWords(english[kind], spanish[kind]) {
			assert.Contains(t, both, word, "the Spanish %s report says %q, as the English one does", kind, word)
		}
		for _, line := range slices.Concat(english[kind], spanish[kind]) {
			assert.False(t, strings.HasSuffix(line, "…"), "%q does not fit its cell in the %s report", line, kind)
		}
	}
	assert.Contains(t, spanish["summary"], "1234,5 ms")
	assert.Contains(t, spanish["summary"], "12.345,67")
	assert.Contains(t, spanish["capacity"], "del 1 dic 2026 al 21 dic 2026")
	assert.Contains(t, spanish["capacity outlooks"], "-1,50")
}

func TestTheHTMLReportIsInItsLanguage(t *testing.T) {
	t.Parallel()
	page := func(language reporttext.Language) string {
		out, err := (&reporting.GeneratorService{}).ExportGenerateHTML(&reporting.Report{
			Name: "<b>&", Type: reporting.ReportTypeExecutive, Parameters: reporting.ReportParams{Language: language},
		}, &reporting.AggregatedData{Performance: reporting.PerformanceMetrics{UptimePercent: 99.5}})
		require.NoError(t, err)
		return html.UnescapeString(string(out))
	}
	english, spanish := page(reporttext.English), page(reporttext.Spanish)
	assert.Contains(t, english, `<html lang="en">`)
	assert.Contains(t, english, "<h2>Performance Metrics</h2>")
	assert.Contains(t, english, "99.50%")
	assert.Contains(t, spanish, `<html lang="es">`)
	assert.Contains(t, spanish, "<h2>Métricas de rendimiento</h2>")
	assert.Contains(t, spanish, "99,50\u00a0%")
}

func TestAReportInAnotherLanguageIsRefused(t *testing.T) {
	t.Parallel()
	report := &reporting.Report{Parameters: reporting.ReportParams{Language: "../en"}}
	_, err := (&reporting.GeneratorService{}).Generate(t.Context(), reporting.ReportTypeExecutive,
		reporting.FormatPDF, &reporting.ReportParams{})
	require.ErrorIs(t, err, reporttext.ErrLanguage, "no language")
	_, err = (&reporting.GeneratorService{}).ExportGeneratePDF(report, &reporting.AggregatedData{})
	require.ErrorIs(t, err, reporttext.ErrLanguage)
}
