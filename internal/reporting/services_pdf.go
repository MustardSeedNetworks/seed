package reporting

// services_pdf.go contains the PDF rendering pipeline for GeneratorService:
// generatePDF orchestrates a multi-page report; each addPDFXxx helper renders
// one section.

import (
	"strconv"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/reporttext"
)

// generatePDF creates a PDF report.
func (s *GeneratorService) generatePDF(report *Report, data *AggregatedData) ([]byte, error) {
	pdf, err := newDocument(report)
	if err != nil {
		return nil, err
	}

	// Cover page
	pdf.AddPage()
	s.addPDFCover(pdf, report)

	// Executive summary
	pdf.AddPage()
	s.addPDFExecutiveSummary(pdf, data)

	// Device inventory section
	pdf.AddPage()
	s.addPDFDeviceSection(pdf, data)

	// Vulnerability section (if applicable)
	if report.Type == ReportTypeVulnerability || report.Type == ReportTypeExecutive ||
		report.Type == ReportTypeDetailed {
		pdf.AddPage()
		s.addPDFVulnerabilitySection(pdf, data)
	}

	// Performance section
	if report.Type == ReportTypePerformance || report.Type == ReportTypeExecutive ||
		report.Type == ReportTypeDetailed {
		pdf.AddPage()
		s.addPDFPerformanceSection(pdf, data)
	}

	return pdf.bytes()
}

func (s *GeneratorService) addPDFCover(pdf *document, report *Report) {
	pdf.SetFont("B", pdfFontSizeCoverTitle)
	pdf.Ln(pdfCoverTopMargin)
	pdf.CellFormat(0, pdfCellHeightTitle, pdf.words.Say("cover.title"), "", 1, "C", false, 0, "")

	pdf.SetFont("", pdfFontSizeCoverName)
	pdf.Ln(pdfSectionSpacingMed)
	pdf.MultiCell(0, pdfCellHeightSubtitle, report.Name, "", "C", false)

	pdf.SetFont("", pdfFontSizeCoverMeta)
	pdf.Ln(pdfSectionSpacingLarge)
	pdf.SetTextColor(pdfColorGrayMid, pdfColorGrayMid, pdfColorGrayMid)
	pdf.CellFormat(
		0,
		pdfCellHeightBody,
		pdf.words.Say("cover.generated", "moment", pdf.words.Moment(time.Now())),
		"",
		1,
		"C",
		false,
		0,
		"",
	)
	kind := pdf.words.Say("cover.type", "type", pdf.words.Code("type", string(report.Type)))
	pdf.CellFormat(0, pdfCellHeightBody, kind, "", 1, "C", false, 0, "")
}

func (s *GeneratorService) addPDFExecutiveSummary(pdf *document, data *AggregatedData) {
	s.addPDFSectionHeader(pdf, pdf.words.Say("period.title"))

	pdf.SetFont("", pdfFontSizeBody)
	pdf.SetTextColor(0, 0, 0)

	metrics := []struct {
		label string
		value string
	}{
		{
			pdf.words.Say("period.label"),
			pdf.words.Say("range", "from", pdf.words.Date(data.StartDate), "to", pdf.words.Date(data.EndDate)),
		},
		{pdf.words.Say("period.devices"), pdf.words.Int(data.DeviceCount)},
		{pdf.words.Say("period.vulnerabilities"), pdf.words.Int(data.VulnCount.Total)},
		{pdf.words.Say("period.critical"), pdf.words.Int(data.VulnCount.Critical)},
		{pdf.words.Say("period.latency"), pdf.words.Number(data.Performance.AvgLatencyMs, 1) + " ms"},
		{pdf.words.Say("period.uptime"), pdf.percent(data.Performance.UptimePercent)},
	}

	for _, m := range metrics {
		pdf.SetTextColor(pdfColorGrayDark, pdfColorGrayDark, pdfColorGrayDark)
		pdf.CellFormat(pdfLabelColumnWidth, pdfCellHeightMetric, m.label+":", "", 0, "L", false, 0, "")
		pdf.SetTextColor(0, 0, 0)
		pdf.CellFormat(0, pdfCellHeightMetric, m.value, "", 1, "L", false, 0, "")
	}
}

func (s *GeneratorService) addPDFDeviceSection(pdf *document, data *AggregatedData) {
	s.addPDFSectionHeader(pdf, pdf.words.Say("period.inventory"))

	pdf.SetFont("", pdfFontSizeBody)
	pdf.SetTextColor(0, 0, 0)
	pdf.CellFormat(
		0,
		pdfCellHeightBody,
		pdf.words.Say("period.devices")+": "+pdf.words.Int(data.DeviceCount),
		"",
		1,
		"L",
		false,
		0,
		"",
	)
}

func (s *GeneratorService) addPDFVulnerabilitySection(pdf *document, data *AggregatedData) {
	s.addPDFSectionHeader(pdf, pdf.words.Say("vulnerability.title"))

	// Severity breakdown
	pdf.SetFont("B", pdfFontSizeSubsection)
	pdf.CellFormat(0, pdfCellHeightBody, pdf.words.Say("vulnerability.severities"), "", 1, "L", false, 0, "")

	pdf.SetFont("", pdfFontSizeBody)
	severities := []struct {
		label string
		count int
		color []int
	}{
		{pdf.words.Say("vulnerability.critical"), data.VulnCount.Critical, []int{220, 53, 69}},
		{pdf.words.Say("vulnerability.high"), data.VulnCount.High, []int{255, 128, 0}},
		{pdf.words.Say("vulnerability.medium"), data.VulnCount.Medium, []int{255, 193, 7}},
		{pdf.words.Say("vulnerability.low"), data.VulnCount.Low, []int{40, 167, 69}},
	}

	for _, sev := range severities {
		pdf.SetTextColor(sev.color[0], sev.color[1], sev.color[2])
		pdf.CellFormat(pdfSeverityLabelWidth, pdfCellHeightSeverity, sev.label+":", "", 0, "L", false, 0, "")
		pdf.SetTextColor(0, 0, 0)
		pdf.CellFormat(0, pdfCellHeightSeverity, pdf.words.Int(sev.count), "", 1, "L", false, 0, "")
	}

	// Top issues
	if len(data.TopIssues) > 0 {
		addPDFSubsection(pdf, pdf.words.Say("vulnerability.top"))
		pdf.SetFont("", pdfFontSizeSmall)
		for i, issue := range data.TopIssues {
			if i >= topIssuesDisplayLimit {
				break
			}
			pdf.MultiCell(0, pdfCellHeightSeverity, pdf.words.Say("vulnerability.issue",
				"number", strconv.Itoa(i+1), "issue", issue.Description, "devices", pdf.words.Int(issue.Count),
			), "", "L", false)
		}
		if pdf.words.Language() != reporttext.English {
			pdf.MultiCell(0, pdfCellHeightSeverity, pdf.words.Say("vulnerability.descriptions"), "", "L", false)
		}
	}
}

func (s *GeneratorService) addPDFPerformanceSection(pdf *document, data *AggregatedData) {
	s.addPDFSectionHeader(pdf, pdf.words.Say("performance.title"))

	pdf.SetFont("", pdfFontSizeBody)
	pdf.SetTextColor(0, 0, 0)

	metrics := []struct {
		label string
		value string
	}{
		{pdf.words.Say("period.latency"), pdf.words.Number(data.Performance.AvgLatencyMs, exactDecimals) + " ms"},
		{pdf.words.Say("performance.loss"), pdf.words.Percent(data.Performance.AvgPacketLoss, exactDecimals)},
		{
			pdf.words.Say("performance.bandwidth"),
			pdf.words.Number(data.Performance.AvgBandwidthMbps, exactDecimals) + " Mbps",
		},
		{pdf.words.Say("period.uptime"), pdf.words.Percent(data.Performance.UptimePercent, exactDecimals)},
	}

	for _, m := range metrics {
		pdf.SetTextColor(pdfColorGrayDark, pdfColorGrayDark, pdfColorGrayDark)
		pdf.CellFormat(pdfLabelColumnWidth, pdfCellHeightMetric, m.label+":", "", 0, "L", false, 0, "")
		pdf.SetTextColor(0, 0, 0)
		pdf.CellFormat(0, pdfCellHeightMetric, m.value, "", 1, "L", false, 0, "")
	}
}

// addPDFSectionHeader prints title with room below it for the start of a
// subsection.
func (s *GeneratorService) addPDFSectionHeader(pdf *document, title string) {
	pdf.KeepTogether(pdfCellHeightSubtitle + pdfSectionSpacingSmall + pdfSubsectionStart)
	pdf.SetFont("B", pdfFontSizeSection)
	pdf.SetTextColor(0, 0, 0)
	pdf.CellFormat(0, pdfCellHeightSubtitle, title, "", 1, "L", false, 0, "")

	pdf.SetDrawColor(pdfColorGrayLight, pdfColorGrayLight, pdfColorGrayLight)
	pdf.Line(pdfLineStartX, pdf.GetY(), pdfLineEndX, pdf.GetY())
	pdf.Ln(pdfSectionSpacingSmall)
}
