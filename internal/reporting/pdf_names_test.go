package reporting_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/roots/pkg/pdfdoc/pdfdoctest"
	"github.com/MustardSeedNetworks/roots/pkg/reporttext"

	"github.com/MustardSeedNetworks/seed/internal/reporting"
	"github.com/MustardSeedNetworks/seed/internal/timeseries/forecast"
)

// namedPDFs is the text of each kind of PDF, whose names are all name.
func namedPDFs(t *testing.T, name string) map[string][]string {
	t.Helper()
	return namedPDFsIn(t, reporttext.English, name)
}

func namedPDFsIn(t *testing.T, language reporttext.Language, name string) map[string][]string {
	t.Helper()
	at := time.Date(2026, time.December, 1, 9, 0, 0, 0, time.UTC)
	window := reporting.DateRange{Start: at.AddDate(0, 0, -30), End: at}
	report := &reporting.Report{
		Name: name, Type: reporting.ReportTypeDetailed, Parameters: reporting.ReportParams{Language: language},
	}
	gen := &reporting.GeneratorService{}

	network, err := gen.ExportGeneratePDF(report, &reporting.AggregatedData{
		StartDate: window.Start, EndDate: window.End,
		TopIssues: []reporting.IssueSummary{{Description: name, Count: 2}},
	})
	require.NoError(t, err)

	health := []reporting.InterfaceHealth{{Target: name, IfName: name, PeakUtilization: 100, InErrors: 12345.67}}
	links := []reporting.TopologyLink{{
		Source: name, SourceInterface: name, Target: name, TargetInterface: name, Type: "lldp", FirstSeen: at,
	}}
	summary, err := gen.ExportGenerateSummaryPDF(report, &reporting.NetworkSummary{
		Window: window, Group: name,
		Interfaces: reporting.InterfaceSummary{Rated: 1, Faulty: 1, Busiest: health, Faulted: health},
		Topology: reporting.TopologyChanges{
			NewNodes: []reporting.TopologyNode{{
				Name: name, Address: "2001:db8:1234:5678:9abc:def0:1234:5678", FirstSeen: at,
			}},
			NewLinks: links,
		},
		Probes: reporting.ProbeSummary{
			Probes: 1, Checks: 10000,
			Outcomes: []reporting.ProbeOutcome{{Name: name, Kind: "http", Checks: 10000, AvgLatencyMs: 1234.5}},
		},
	})
	require.NoError(t, err)

	later := at.AddDate(0, 0, 20)
	capacity, err := gen.ExportGenerateCapacityPDF(report, &reporting.CapacityForecast{
		Window: window, Group: name, Threshold: 80,
		Interfaces: []reporting.InterfaceForecast{{
			Outlook: forecast.Rising, Estimate: &later, Earliest: &at, Latest: &later,
			Target: name, IfName: name, BusyHour: 71.5, TrendPerDay: 0.42,
		}},
	})
	require.NoError(t, err)

	return map[string][]string{
		"network":  pdfdoctest.Text(t, network),
		"summary":  pdfdoctest.Text(t, summary),
		"capacity": pdfdoctest.Text(t, capacity),
	}
}

func TestPDFsPrintNamesAsTheyAreWritten(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]string{
		"Edificio Núñez": "Edificio Núñez",
		"Café ñ":         "Café ñ",
		"Сеть":           "Сеть",
		"家📶":             `\u{5bb6}\u{1f4f6}`,
	} {
		t.Run(want, func(t *testing.T) {
			t.Parallel()
			pdfs := namedPDFs(t, name)
			pair := want + " " + want
			for kind, texts := range map[string][]string{
				"network":  {want, "1. " + want + " (devices: 2)"},
				"summary":  {want, pair},
				"capacity": {want, pair},
			} {
				for _, text := range texts {
					assert.Contains(t, pdfs[kind], text, "the %s report", kind)
				}
				for _, line := range pdfs[kind] {
					assert.False(
						t,
						strings.HasSuffix(line, "…"),
						"%q does not fit its cell in the %s report",
						line,
						kind,
					)
				}
			}
		})
	}
}

// A long name is printed whole, on several lines: two interfaces of a device
// differ only at the end.
func TestPDFsPrintALongNameWhole(t *testing.T) {
	t.Parallel()
	const words = 12
	pdfs := namedPDFs(t, strings.Repeat("Ñandú ", words))
	for kind, names := range map[string]int{
		"network":  2,  // title, issue
		"summary":  12, // title, group, 2 interfaces, device, link, probe; an interface has the name twice, a link four times
		"capacity": 4,  // title, group, interface
	} {
		text := strings.Join(pdfs[kind], " ")
		assert.Equal(t, names*words, strings.Count(text, "Ñandú"), "the %s report:\n%s", kind, text)
		assert.NotContains(t, text, "…", "the %s report", kind)
	}
	// Without a space to break at, a line ends inside the name.
	for kind, text := range namedPDFs(t, strings.Repeat("x", 100)) {
		assert.NotContains(t, strings.Join(text, " "), "…", "the %s report", kind)
	}
}

// An emoji that reached fpdf would end the program, so one is in every text of
// a report, those with a fixed vocabulary included.
func TestPDFsSurviveAnEmojiInEveryText(t *testing.T) {
	t.Parallel()
	const emoji = "📶"
	params := reporting.ReportParams{Language: reporttext.English}
	report := &reporting.Report{ID: emoji, Name: emoji, Type: emoji, Parameters: params}
	gen := &reporting.GeneratorService{}
	network, err := gen.ExportGeneratePDF(
		&reporting.Report{Name: emoji, Type: reporting.ReportTypeDetailed, Parameters: params},
		&reporting.AggregatedData{
			TopIssues: []reporting.IssueSummary{{Category: emoji, Description: emoji, Severity: emoji}},
		},
	)
	require.NoError(t, err)
	health := []reporting.InterfaceHealth{{Target: emoji, IfName: emoji}}
	summary, err := gen.ExportGenerateSummaryPDF(report, &reporting.NetworkSummary{
		Group:      emoji,
		Interfaces: reporting.InterfaceSummary{Busiest: health, Faulted: health},
		Topology: reporting.TopologyChanges{
			NewNodes: []reporting.TopologyNode{{Name: emoji, Address: emoji}},
			NewLinks: []reporting.TopologyLink{{
				Source: emoji, SourceInterface: emoji, Target: emoji, TargetInterface: emoji, Type: emoji,
			}},
		},
		Probes: reporting.ProbeSummary{Outcomes: []reporting.ProbeOutcome{{Name: emoji, Kind: emoji, Checks: 1}}},
	})
	require.NoError(t, err)
	capacity, err := gen.ExportGenerateCapacityPDF(report, &reporting.CapacityForecast{
		Group: emoji, Interfaces: []reporting.InterfaceForecast{{Target: emoji, IfName: emoji}},
	})
	require.NoError(t, err)

	for kind, want := range map[string]struct {
		pdf   []byte
		codes int
	}{"network": {network, 2}, "summary": {summary, 16}, "capacity": {capacity, 5}} {
		text := strings.Join(pdfdoctest.Text(t, want.pdf), "\n")
		assert.NotContains(t, text, emoji, "the %s report", kind)
		assert.Equal(t, want.codes, strings.Count(text, `\u{1f4f6}`), "the %s report:\n%s", kind, text)
	}
}

// A heading is on the page of the lines it is about, wherever the table above
// it ends.
func TestSummaryLeavesNoHeadingAlone(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	name := strings.Repeat("Conmutador del Edificio Núñez, planta 1, ", 3)
	for language, headings := range map[reporttext.Language][]string{
		reporttext.English: {
			"Topology Changes", "New links", "Probe Results",
			"Network Summary", "Interface Health", "Alerts", "New devices",
			"Busiest interfaces (utilization of line rate)", "Interfaces with errors or discards (mean per second)",
			// The last cell of each table's header.
			"Mean out", "Out discards", "First seen", "Mean latency",
		},
		reporttext.Spanish: {
			"Cambios en la topología", "Enlaces nuevos", "Resultados de las sondas",
			"Resumen de la red", "Estado de las interfaces", "Alertas", "Dispositivos nuevos",
			"Interfaces más ocupadas (uso de la velocidad de línea)",
			"Interfaces con errores o descartes (media por segundo)",
			"Media de salida", "salida", "Visto por primera vez", "vez", "Latencia media",
		},
	} {
		t.Run(string(language), func(t *testing.T) {
			t.Parallel()
			report := &reporting.Report{Name: "Pages", Parameters: reporting.ReportParams{Language: language}}
			moved := map[string]bool{}
			for rows := range 40 {
				health := slices.Repeat(
					[]reporting.InterfaceHealth{{Target: "switch", IfName: "Gi1/0/1", InErrors: 1}}, rows)
				sum := &reporting.NetworkSummary{
					Window:     reporting.DateRange{Start: at, End: at},
					Interfaces: reporting.InterfaceSummary{Busiest: health, Faulted: health[:min(rows, 1)]},
					Topology: reporting.TopologyChanges{
						NewNodes: []reporting.TopologyNode{{Name: name, Address: "192.0.2.1", FirstSeen: at}},
						NewLinks: []reporting.TopologyLink{
							{Source: name, Target: "switch", Type: "lldp", FirstSeen: at},
						},
					},
					Probes: reporting.ProbeSummary{
						Outcomes: []reporting.ProbeOutcome{{Name: name, Kind: "http", Checks: 1}},
					},
				}
				pdf, err := (&reporting.GeneratorService{}).ExportGenerateSummaryPDF(report, sum)
				require.NoError(t, err)
				for _, page := range pdfdoctest.Pages(t, pdf) {
					assert.NotContains(t, headings, page[len(page)-1], "with %d rows a page ends with a heading", rows)
					moved[page[0]] = true
				}
			}
			for _, heading := range headings[:3] {
				assert.True(t, moved[heading], "%q never had to move, so this proves nothing for it", heading)
			}
		})
	}
}
