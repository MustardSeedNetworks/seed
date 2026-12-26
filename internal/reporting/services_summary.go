package reporting

// services_summary.go contains the daily network summary: the window it
// covers, the shaping of the store reads into a NetworkSummary, and its PDF
// and JSON renderers. Unlike the other report types it reads its window
// exactly and fails rather than print a zero for a store it could not read,
// because its numbers are meant to be checked against those stores.

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
)

const (
	// summaryWindow is how far back a summary reaches from the minute it is
	// generated in.
	summaryWindow = 24 * time.Hour
	// summaryListLimit caps each ranked list, in the JSON and in the PDF.
	summaryListLimit = 10
	fullPercent      = 100
)

// NetworkSummary is the daily network summary: how the interfaces ran, what
// alerted, what appeared on the network and how the probes did, all over one
// window.
type NetworkSummary struct {
	Window DateRange `json:"window"`
	// Group names the device group the summary is scoped to, if any.
	Group      string           `json:"group,omitempty"`
	Interfaces InterfaceSummary `json:"interfaces"`
	Alerts     AlertVolume      `json:"alerts"`
	Topology   TopologyChanges  `json:"topology"`
	Probes     ProbeSummary     `json:"probes"`
}

// InterfaceHealth is one interface's rates over the window. Utilization is a
// percentage of line rate and is zero for an interface whose line rate is
// unknown; errors and discards are the mean of the per-second rates.
type InterfaceHealth struct {
	Target            string  `json:"target"`
	IfIndex           uint32  `json:"ifIndex"`
	IfName            string  `json:"ifName,omitempty"`
	PeakUtilization   float64 `json:"peakUtilization"`
	AvgInUtilization  float64 `json:"avgInUtilization"`
	AvgOutUtilization float64 `json:"avgOutUtilization"`
	InErrors          float64 `json:"inErrors"`
	OutErrors         float64 `json:"outErrors"`
	InDiscards        float64 `json:"inDiscards"`
	OutDiscards       float64 `json:"outDiscards"`
}

func (h *InterfaceHealth) faultRate() float64 {
	return h.InErrors + h.OutErrors + h.InDiscards + h.OutDiscards
}

func (h *InterfaceHealth) label() string {
	return interfaceLabel(h.Target, h.IfName, h.IfIndex)
}

// interfaceLabel names an interface by its ifName once the topology has seen
// it, and by ifIndex until then.
func interfaceLabel(target, ifName string, ifIndex uint32) string {
	if ifName != "" {
		return target + " " + ifName
	}
	return target + " ifIndex " + strconv.FormatUint(uint64(ifIndex), 10)
}

// InterfaceSummary ranks the rated interfaces. Busiest holds those with a
// known line rate, by peak utilization; Faulted holds those that counted any
// error or discard, by their combined rate.
type InterfaceSummary struct {
	Rated   int               `json:"rated"`
	Busiest []InterfaceHealth `json:"busiest"`
	Faulty  int               `json:"faulty"`
	Faulted []InterfaceHealth `json:"faulted"`
}

// AlertVolume counts the alerts raised in the window by severity. Open is how
// many of them are still unresolved when the summary is generated.
type AlertVolume struct {
	Total    int `json:"total"`
	Critical int `json:"critical"`
	Error    int `json:"error"`
	Warning  int `json:"warning"`
	Info     int `json:"info"`
	Open     int `json:"open"`
}

// TopologyChanges lists the devices and links first seen in the window.
type TopologyChanges struct {
	NewNodes []TopologyNode `json:"newNodes"`
	NewLinks []TopologyLink `json:"newLinks"`
}

// TopologyNode is a device the topology first saw in the window.
type TopologyNode struct {
	Name      string    `json:"name"`
	Address   string    `json:"address,omitempty"`
	FirstSeen time.Time `json:"firstSeen"`
}

// TopologyLink is a link the topology first saw in the window.
type TopologyLink struct {
	Source          string    `json:"source"`
	SourceInterface string    `json:"sourceInterface,omitempty"`
	Target          string    `json:"target"`
	TargetInterface string    `json:"targetInterface,omitempty"`
	Type            string    `json:"type"`
	FirstSeen       time.Time `json:"firstSeen"`
}

// ProbeOutcome is one probe's checks in the window. AvgLatencyMs averages the
// successful checks only.
type ProbeOutcome struct {
	Name         string  `json:"name"`
	Kind         string  `json:"kind"`
	Checks       int     `json:"checks"`
	Failures     int     `json:"failures"`
	AvgLatencyMs float64 `json:"avgLatencyMs"`
}

func (p *ProbeOutcome) availability() float64 {
	return float64(p.Checks-p.Failures) / float64(p.Checks) * fullPercent
}

// ProbeSummary totals the probes' checks; Outcomes lists every probe that
// ran, the least available first.
type ProbeSummary struct {
	Probes   int            `json:"probes"`
	Checks   int            `json:"checks"`
	Failures int            `json:"failures"`
	Outcomes []ProbeOutcome `json:"outcomes"`
}

// summaryWindowEnding is the window a summary generated at now covers: the
// day up to the start of the current minute, so a run the scheduler fires at
// 06:00:20 covers 06:00 to 06:00.
func summaryWindowEnding(now time.Time) DateRange {
	end := now.UTC().Truncate(time.Minute)
	return DateRange{Start: end.Add(-summaryWindow), End: end}
}

// Summarize reads the network summary for window, or only group's members'
// share of it when group is not nil.
func (s *AggregatorService) Summarize(
	ctx context.Context,
	window DateRange,
	group *GroupScope,
) (*NetworkSummary, error) {
	interfaces, err := s.metrics.InterfaceHealth(ctx, window, group)
	if err != nil {
		return nil, fmt.Errorf("reading interface health: %w", err)
	}
	severities, open, err := s.metrics.AlertSeverityCounts(ctx, window, group)
	if err != nil {
		return nil, fmt.Errorf("reading alerts: %w", err)
	}
	topology, err := s.metrics.TopologyChanges(ctx, window, group)
	if err != nil {
		return nil, fmt.Errorf("reading topology changes: %w", err)
	}
	probes, err := s.metrics.ProbeOutcomes(ctx, window, group)
	if err != nil {
		return nil, fmt.Errorf("reading probe results: %w", err)
	}

	sum := &NetworkSummary{
		Window:     window,
		Interfaces: rankInterfaces(interfaces),
		Alerts:     alertVolume(severities, open),
		Topology:   topology,
		Probes:     summarizeProbes(probes),
	}
	if group != nil {
		sum.Group = group.Name
	}
	return sum, nil
}

func rankInterfaces(all []InterfaceHealth) InterfaceSummary {
	byName := func(a, b InterfaceHealth) int {
		return cmp.Or(cmp.Compare(a.Target, b.Target), cmp.Compare(a.IfIndex, b.IfIndex))
	}

	var busiest, faulted []InterfaceHealth
	for _, h := range all {
		if h.PeakUtilization > 0 {
			busiest = append(busiest, h)
		}
		if h.faultRate() > 0 {
			faulted = append(faulted, h)
		}
	}
	slices.SortFunc(busiest, func(a, b InterfaceHealth) int {
		return cmp.Or(cmp.Compare(b.PeakUtilization, a.PeakUtilization), byName(a, b))
	})
	slices.SortFunc(faulted, func(a, b InterfaceHealth) int {
		return cmp.Or(cmp.Compare(b.faultRate(), a.faultRate()), byName(a, b))
	})

	return InterfaceSummary{
		Rated:   len(all),
		Busiest: busiest[:min(len(busiest), summaryListLimit)],
		Faulty:  len(faulted),
		Faulted: faulted[:min(len(faulted), summaryListLimit)],
	}
}

func alertVolume(severities map[string]int, open int) AlertVolume {
	v := AlertVolume{Open: open}
	for severity, count := range severities {
		switch severity {
		case statusCritical:
			v.Critical = count
		case "error":
			v.Error = count
		case "warning":
			v.Warning = count
		case "info":
			v.Info = count
		}
		v.Total += count
	}
	return v
}

func summarizeProbes(outcomes []ProbeOutcome) ProbeSummary {
	sum := ProbeSummary{Probes: len(outcomes), Outcomes: outcomes}
	for _, o := range outcomes {
		sum.Checks += o.Checks
		sum.Failures += o.Failures
	}
	slices.SortFunc(sum.Outcomes, func(a, b ProbeOutcome) int {
		return cmp.Or(cmp.Compare(a.availability(), b.availability()), cmp.Compare(a.Name, b.Name))
	})
	return sum
}

// generateSummary renders the summary for the window generateReport stamped
// on report.
func (s *GeneratorService) generateSummary(ctx context.Context, report *Report) ([]byte, error) {
	summary, err := s.aggregator.Summarize(ctx, *report.Parameters.DateRange, report.Parameters.Group)
	if err != nil {
		return nil, fmt.Errorf("aggregation failed: %w", err)
	}

	switch report.Format {
	case FormatPDF:
		return s.generateSummaryPDF(report, summary)
	case FormatJSON:
		return marshalWindowedJSON(report, "summary", summary)
	case FormatHTML, FormatCSV, FormatExcel, FormatMarkdown:
	}
	return nil, apierr.New(apierr.InvalidInput,
		fmt.Sprintf("A network summary cannot be rendered as %s.", report.Format),
		"Generate the summary as PDF or JSON.")
}

// marshalWindowedJSON renders a summary or forecast as JSON: the report's
// identity, and body under key.
func marshalWindowedJSON(report *Report, key string, body any) ([]byte, error) {
	out, err := json.MarshalIndent(map[string]any{
		"report": map[string]any{
			"id":        report.ID,
			"name":      report.Name,
			"type":      report.Type,
			"generated": time.Now().Format(time.RFC3339),
		},
		key: body,
	}, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshaling JSON report: %w", err)
	}
	return out, nil
}

func (s *GeneratorService) generateSummaryPDF(report *Report, sum *NetworkSummary) ([]byte, error) {
	pdf, err := newDocument(report)
	if err != nil {
		return nil, err
	}

	pdf.AddPage()
	s.addPDFCover(pdf, report)

	pdf.AddPage()
	s.addPDFSectionHeader(pdf, pdf.words.Say("summary.title"))
	metrics := []pdfMetric{
		{pdf.words.Say("summary.window"), pdf.words.Say(
			"range", "from", pdf.words.ShortMoment(sum.Window.Start), "to", pdf.words.ShortMoment(sum.Window.End),
		)},
	}
	if sum.Group != "" {
		metrics = append(metrics, pdfMetric{pdf.words.Say("summary.group"), sum.Group})
	}
	metrics = append(metrics,
		pdfMetric{pdf.words.Say("summary.rated"), pdf.words.Int(sum.Interfaces.Rated)},
		pdfMetric{pdf.words.Say("summary.faulty"), pdf.words.Int(sum.Interfaces.Faulty)},
		pdfMetric{pdf.words.Say("summary.alerts"), pdf.words.Say(
			"summary.alertsValue", "total", pdf.words.Int(sum.Alerts.Total), "open", pdf.words.Int(sum.Alerts.Open),
		)},
		pdfMetric{pdf.words.Say("summary.devices"), pdf.words.Int(len(sum.Topology.NewNodes))},
		pdfMetric{pdf.words.Say("summary.links"), pdf.words.Int(len(sum.Topology.NewLinks))},
		pdfMetric{
			pdf.words.Say("summary.probes"),
			pdf.words.Say(
				"summary.probesValue",
				"failed",
				pdf.words.Int(sum.Probes.Failures),
				"checks",
				pdf.words.Int(sum.Probes.Checks),
			),
		},
	)
	addPDFMetrics(pdf, metrics)

	pdf.Ln(pdfSectionSpacingMed)
	s.addPDFSectionHeader(pdf, pdf.words.Say("interfaces.title"))
	addSummaryInterfaces(pdf, &sum.Interfaces)

	pdf.Ln(pdfSectionSpacingMed)
	s.addPDFSectionHeader(pdf, pdf.words.Say("alerts.title"))
	addPDFMetrics(pdf, []pdfMetric{
		{pdf.words.Say("alerts.critical"), pdf.words.Int(sum.Alerts.Critical)},
		{pdf.words.Say("alerts.error"), pdf.words.Int(sum.Alerts.Error)},
		{pdf.words.Say("alerts.warning"), pdf.words.Int(sum.Alerts.Warning)},
		{pdf.words.Say("alerts.info"), pdf.words.Int(sum.Alerts.Info)},
		{pdf.words.Say("alerts.open"), pdf.words.Int(sum.Alerts.Open)},
	})

	pdf.Ln(pdfSectionSpacingMed)
	s.addPDFSectionHeader(pdf, pdf.words.Say("topology.title"))
	addSummaryTopology(pdf, &sum.Topology)

	pdf.Ln(pdfSectionSpacingMed)
	s.addPDFSectionHeader(pdf, pdf.words.Say("probes.title"))
	addSummaryProbes(pdf, &sum.Probes)

	return pdf.bytes()
}

// The summary tables' column widths are in mm, and each table's add up to the
// 190 mm between the margins.

func addSummaryInterfaces(pdf *document, sum *InterfaceSummary) {
	addPDFSubsection(pdf, pdf.words.Say("interfaces.busiest"))
	rows := make([][]string, 0, len(sum.Busiest))
	for _, h := range sum.Busiest {
		rows = append(rows, []string{
			h.label(),
			pdf.percent(h.PeakUtilization),
			pdf.percent(h.AvgInUtilization),
			pdf.percent(h.AvgOutUtilization),
		})
	}
	addPDFTable(pdf, []float64{100, 30, 30, 30}, []string{
		pdf.words.Say(
			"interfaces.interface",
		),
		pdf.words.Say("interfaces.peak"),
		pdf.words.Say("interfaces.meanIn"),
		pdf.words.Say("interfaces.meanOut"),
	}, rows,
		pdf.words.Say("interfaces.noneRated"))

	addPDFSubsection(pdf, pdf.words.Say("interfaces.faulted"))
	rows = make([][]string, 0, len(sum.Faulted))
	for _, h := range sum.Faulted {
		rows = append(rows, []string{
			h.label(),
			pdf.words.Number(h.InErrors, exactDecimals),
			pdf.words.Number(h.OutErrors, exactDecimals),
			pdf.words.Number(h.InDiscards, exactDecimals),
			pdf.words.Number(h.OutDiscards, exactDecimals),
		})
	}
	addPDFTable(pdf, []float64{90, 25, 25, 25, 25},
		[]string{
			pdf.words.Say(
				"interfaces.interface",
			),
			pdf.words.Say("interfaces.inErrors"),
			pdf.words.Say("interfaces.outErrors"),
			pdf.words.Say("interfaces.inDiscards"),
			pdf.words.Say("interfaces.outDiscards"),
		},
		rows, pdf.words.Say("interfaces.noneFaulted"))
}

func addSummaryTopology(pdf *document, changes *TopologyChanges) {
	addPDFSubsection(pdf, pdf.words.Say("summary.devices"))
	rows := make([][]string, 0, summaryListLimit)
	for _, n := range changes.NewNodes[:min(len(changes.NewNodes), summaryListLimit)] {
		rows = append(rows, []string{n.Name, n.Address, pdf.words.ShortMoment(n.FirstSeen.UTC())})
	}
	addPDFTable(pdf, []float64{88, 64, 38}, []string{
		pdf.words.Say("topology.device"), pdf.words.Say("topology.address"), pdf.words.Say("topology.seen"),
	}, rows,
		pdf.words.Say("topology.noDevice"))
	addPDFMore(pdf, len(changes.NewNodes))

	addPDFSubsection(pdf, pdf.words.Say("summary.links"))
	rows = make([][]string, 0, summaryListLimit)
	for _, l := range changes.NewLinks[:min(len(changes.NewLinks), summaryListLimit)] {
		rows = append(rows, []string{
			endpoint(l.Source, l.SourceInterface), endpoint(l.Target, l.TargetInterface),
			pdf.words.Code("topology.link", l.Type), pdf.words.ShortMoment(l.FirstSeen.UTC()),
		})
	}
	addPDFTable(pdf, []float64{66, 66, 20, 38}, []string{
		pdf.words.Say(
			"topology.from",
		),
		pdf.words.Say("topology.to"),
		pdf.words.Say("topology.type"),
		pdf.words.Say("topology.seen"),
	}, rows,
		pdf.words.Say("topology.noLink"))
	addPDFMore(pdf, len(changes.NewLinks))
}

func addSummaryProbes(pdf *document, probes *ProbeSummary) {
	rows := make([][]string, 0, summaryListLimit)
	for _, p := range probes.Outcomes[:min(len(probes.Outcomes), summaryListLimit)] {
		latency := "-"
		if p.Failures < p.Checks {
			latency = pdf.words.Number(p.AvgLatencyMs, 1) + " ms"
		}
		rows = append(rows, []string{
			p.Name, p.Kind, pdf.words.Int(p.Checks), pdf.words.Int(p.Failures), pdf.percent(p.availability()), latency,
		})
	}
	addPDFTable(pdf, []float64{60, 30, 20, 20, 30, 30},
		[]string{
			pdf.words.Say(
				"probes.probe",
			),
			pdf.words.Say("probes.kind"),
			pdf.words.Say("probes.checks"),
			pdf.words.Say("probes.failed"),
			pdf.words.Say("probes.available"),
			pdf.words.Say("probes.latency"),
		},
		rows, pdf.words.Say("probes.none"))
	addPDFMore(pdf, len(probes.Outcomes))
}

type pdfMetric struct {
	label string
	value string
}

func addPDFMetrics(pdf *document, metrics []pdfMetric) {
	pdf.SetFont("", pdfFontSizeBody)
	for _, m := range metrics {
		pdf.SetTextColor(pdfColorGrayDark, pdfColorGrayDark, pdfColorGrayDark)
		pdf.CellFormat(pdfLabelColumnWidth, pdfCellHeightMetric, m.label+":", "", 0, "L", false, 0, "")
		pdf.SetTextColor(0, 0, 0)
		pdf.MultiCell(0, pdfCellHeightMetric, m.value, "", "L", false)
	}
}

// addPDFSubsection prints title with room below it for the lines it is about.
func addPDFSubsection(pdf *document, title string) {
	pdf.KeepTogether(pdfSubsectionStart)
	pdf.Ln(pdfSectionSpacingSmall)
	pdf.SetFont("B", pdfFontSizeSubsection)
	pdf.SetTextColor(0, 0, 0)
	pdf.CellFormat(0, pdfCellHeightBody, title, "", 1, "L", false, 0, "")
}

// addPDFTable prints a header row and rows, or empty when there are no rows.
// The first column is left-aligned and the rest right-aligned. A long name takes
// several lines, because an interface is told from its neighbours at the end.
func addPDFTable(pdf *document, widths []float64, header []string, rows [][]string, empty string) {
	if len(rows) == 0 {
		pdf.SetFont("", pdfFontSizeBody)
		pdf.SetTextColor(pdfColorGrayMid, pdfColorGrayMid, pdfColorGrayMid)
		pdf.CellFormat(0, pdfCellHeightSeverity, empty, "", 1, "L", false, 0, "")
		pdf.SetTextColor(0, 0, 0)
		return
	}
	row := func(cells []string) {
		lines := make([][]string, len(cells))
		height := 1
		for i, cell := range cells {
			lines[i] = pdf.Lines(cell, widths[i])
			height = max(height, len(lines[i]))
		}
		pdf.KeepTogether(float64(height * pdfCellHeightSeverity))
		for n := range height {
			for i := range cells {
				text, align := "", "R"
				if n < len(lines[i]) {
					text = lines[i][n]
				}
				if i == 0 {
					align = "L"
				}
				pdf.CellFormat(widths[i], pdfCellHeightSeverity, text, "", 0, align, false, 0, "")
			}
			pdf.Ln(-1)
		}
	}
	pdf.SetFont("B", pdfFontSizeSmall)
	pdf.SetTextColor(pdfColorGrayDark, pdfColorGrayDark, pdfColorGrayDark)
	row(header)
	pdf.SetFont("", pdfFontSizeSmall)
	pdf.SetTextColor(0, 0, 0)
	for _, cells := range rows {
		row(cells)
	}
}

// addPDFMore notes how many of total a capped list left out.
func addPDFMore(pdf *document, total int) {
	if total <= summaryListLimit {
		return
	}
	pdf.SetFont("I", pdfFontSizeSmall)
	pdf.SetTextColor(pdfColorGrayMid, pdfColorGrayMid, pdfColorGrayMid)
	pdf.CellFormat(0, pdfCellHeightSeverity,
		pdf.words.Say("list.more", "count", pdf.words.Int(total-summaryListLimit)),
		"", 1, "L", false, 0, "")
	pdf.SetTextColor(0, 0, 0)
}

func endpoint(node, iface string) string {
	if iface == "" {
		return node
	}
	return node + " " + iface
}
