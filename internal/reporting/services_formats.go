package reporting

// services_formats.go contains the non-PDF report renderers: HTML (a single
// inline-styled template), CSV (label/value rows), and JSON.

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"html/template"
	"strconv"
	"time"
)

// htmlReport is the HTML report as a template, which escapes what it is filled
// with.
const htmlReport = `<!DOCTYPE html>
<html lang="{{.Language}}">
<head>
    <meta charset="utf-8">
    <title>{{.Name}}</title>
    <style>
        body { font-family: Arial, sans-serif; max-width: 800px; margin: 0 auto; padding: 20px; }
        h1 { color: #333; border-bottom: 2px solid #d4a017; padding-bottom: 10px; }
        h2 { color: #666; margin-top: 30px; }
        .metric { display: flex; justify-content: space-between; padding: 8px 0; border-bottom: 1px solid #eee; }
        .metric-label { color: #666; }
        .metric-value { font-weight: bold; }
        .severity-critical { color: #dc3545; }
        .severity-high { color: #ff8000; }
        .severity-medium { color: #ffc107; }
        .severity-low { color: #28a745; }
    </style>
</head>
<body>
    <h1>{{.Name}}</h1>
    <p>{{.Generated}}</p>
{{- range .Sections}}

    <h2>{{.Title}}</h2>
{{- range .Metrics}}
    <div class="metric"><span class="metric-label{{with .Class}} {{.}}{{end}}">{{.Label}}</span>` +
	`<span class="metric-value">{{.Value}}</span></div>
{{- end}}
{{- end}}
</body>
</html>
`

type htmlMetric struct{ Label, Value, Class string }

type htmlSection struct {
	Title   string
	Metrics []htmlMetric
}

// generateHTML creates an HTML report.
func (s *GeneratorService) generateHTML(report *Report, data *AggregatedData) ([]byte, error) {
	words, err := report.Parameters.texts()
	if err != nil {
		return nil, err
	}
	perf, found := data.Performance, data.VulnCount
	latency := htmlMetric{
		Label: words.Say("period.latency"),
		Value: words.Number(perf.AvgLatencyMs, exactDecimals) + " ms",
	}
	severity := func(name string, n int) htmlMetric {
		return htmlMetric{Label: words.Say("vulnerability." + name), Value: words.Int(n), Class: "severity-" + name}
	}
	page := struct {
		Language, Name, Generated string
		Sections                  []htmlSection
	}{
		Language:  string(words.Language()),
		Name:      report.Name,
		Generated: words.Say("cover.generated", "moment", words.Moment(time.Now())),
		Sections: []htmlSection{
			{words.Say("period.title"), []htmlMetric{
				{Label: words.Say("period.label"), Value: words.Say(
					"range", "from", words.Date(data.StartDate), "to", words.Date(data.EndDate),
				)},
				{Label: words.Say("period.devices"), Value: words.Int(data.DeviceCount)},
				{Label: words.Say("period.vulnerabilities"), Value: words.Int(found.Total)},
				latency,
				{Label: words.Say("period.uptime"), Value: words.Percent(perf.UptimePercent, exactDecimals)},
			}},
			{words.Say("vulnerability.title"), []htmlMetric{
				severity("critical", found.Critical), severity("high", found.High),
				severity("medium", found.Medium), severity("low", found.Low),
			}},
			{
				words.Say("performance.title"),
				[]htmlMetric{
					latency,
					{Label: words.Say("performance.loss"), Value: words.Percent(perf.AvgPacketLoss, exactDecimals)},
					{
						Label: words.Say("performance.bandwidth"),
						Value: words.Number(perf.AvgBandwidthMbps, exactDecimals) + " Mbps",
					},
				},
			},
		},
	}
	if err = words.Err(); err != nil {
		return nil, err
	}
	layout, err := template.New("report").Parse(htmlReport)
	if err != nil {
		return nil, fmt.Errorf("reading the HTML layout: %w", err)
	}
	var buf bytes.Buffer
	if err = layout.Execute(&buf, page); err != nil {
		return nil, fmt.Errorf("writing HTML report: %w", err)
	}
	return buf.Bytes(), nil
}

// generateCSV creates a CSV report. A program reads it, so its labels, numbers
// and dates are the same in every language, as in the JSON.
func (s *GeneratorService) generateCSV(report *Report, data *AggregatedData) ([]byte, error) {
	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)

	// Header
	_ = writer.Write([]string{"Metric", "Value"})

	// Data rows
	rows := [][]string{
		{"Report Name", report.Name},
		{"Generated", time.Now().Format(time.RFC3339)},
		{"Period Start", data.StartDate.Format(time.RFC3339)},
		{"Period End", data.EndDate.Format(time.RFC3339)},
		{labelDevices, strconv.Itoa(data.DeviceCount)},
		{labelFindings, strconv.Itoa(data.VulnCount.Total)},
		{"Critical Vulnerabilities", strconv.Itoa(data.VulnCount.Critical)},
		{"High Vulnerabilities", strconv.Itoa(data.VulnCount.High)},
		{"Medium Vulnerabilities", strconv.Itoa(data.VulnCount.Medium)},
		{"Low Vulnerabilities", strconv.Itoa(data.VulnCount.Low)},
		{"Average Latency (ms)", fmt.Sprintf("%.2f", data.Performance.AvgLatencyMs)},
		{"Packet Loss (%)", fmt.Sprintf("%.2f", data.Performance.AvgPacketLoss)},
		{"Bandwidth (Mbps)", fmt.Sprintf("%.2f", data.Performance.AvgBandwidthMbps)},
		{"Uptime (%)", fmt.Sprintf("%.2f", data.Performance.UptimePercent)},
	}

	for _, row := range rows {
		_ = writer.Write(row)
	}

	writer.Flush()
	return buf.Bytes(), writer.Error()
}

// generateJSON creates a JSON report.
func (s *GeneratorService) generateJSON(report *Report, data *AggregatedData) ([]byte, error) {
	output := map[string]any{
		"report": map[string]any{
			"id":        report.ID,
			"name":      report.Name,
			"type":      report.Type,
			"generated": time.Now().Format(time.RFC3339),
		},
		"data": data,
	}

	result, err := json.MarshalIndent(output, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshaling JSON report: %w", err)
	}
	return result, nil
}
