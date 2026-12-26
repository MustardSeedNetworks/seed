package reporting

// services_capacity.go contains the capacity forecast: each interface's daily
// busy hour, the straight-line trend through it, and when that trend reaches
// the planning threshold, with its PDF and JSON renderers. The method is
// internal/timeseries/forecast: least squares and a 95% confidence band, with
// nothing learned or tuned.

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/reporttext"

	"github.com/MustardSeedNetworks/seed/internal/timeseries/forecast"
)

const (
	// capacityHistory is how far back a forecast reads: the longest the
	// retention engine keeps hourly rollups (Pro). A shorter retention
	// leaves less history, and the forecast's horizon shrinks with it.
	capacityHistory = 90 * hoursPerDay * time.Hour
	// CapacityThreshold is the busy-hour utilization, in percent of line
	// rate, that a forecast estimates the arrival of.
	CapacityThreshold = 80.0
	// forecastConfidence is the share of the trend's confidence band, in
	// percent, that internal/timeseries/forecast computes.
	forecastConfidence = 95
)

// InterfaceUtilization is one interface's hourly utilization. Each point is
// an hour's mean in whichever direction ran busier, timed at the middle of
// the hour.
type InterfaceUtilization struct {
	// TargetID is the polling target's id; Target is its name.
	TargetID string
	Target   string
	IfIndex  uint32
	IfName   string
	Hours    []forecast.Point
}

// CapacityForecast is the forecast for every interface with enough history.
// Interfaces are ordered most pressing first: over the threshold, then
// reaching it soonest, then rising past the horizon, then the rest by trend.
type CapacityForecast struct {
	Window DateRange `json:"window"`
	// Group names the device group the forecast is scoped to, if any.
	Group string `json:"group,omitempty"`
	// Threshold is CapacityThreshold, carried so the JSON reads alone.
	Threshold  float64             `json:"threshold"`
	Interfaces []InterfaceForecast `json:"interfaces"`
	// ShortHistory counts the interfaces rated in the window on fewer than
	// forecast.MinPoints days, which get no forecast.
	ShortHistory int `json:"shortHistory"`
}

// InterfaceForecast is one interface's trend and when it reaches the
// threshold. BusyHour is its last day's busiest hour; Level is where the
// trend line stands on that day. The crossing is forecast no later than
// Horizon, which is as far past the last day as the history reaches back.
type InterfaceForecast struct {
	forecast.Crossing

	Target      string    `json:"target"`
	IfIndex     uint32    `json:"ifIndex"`
	IfName      string    `json:"ifName,omitempty"`
	Days        int       `json:"days"`
	BusyHour    float64   `json:"busyHour"`
	Level       float64   `json:"level"`
	TrendPerDay float64   `json:"trendPerDay"`
	Horizon     time.Time `json:"horizon"`
}

func (f *InterfaceForecast) label() string {
	return interfaceLabel(f.Target, f.IfName, f.IfIndex)
}

// capacityWindowEnding is the history a forecast generated at now reads:
// whole UTC days up to the start of today, so a day still in progress does
// not pull its busy hour down.
func capacityWindowEnding(now time.Time) DateRange {
	end := now.UTC().Truncate(hoursPerDay * time.Hour)
	return DateRange{Start: end.Add(-capacityHistory), End: end}
}

// Forecast reads the window's interface utilization and forecasts each
// interface, or only the group's members' interfaces when group is not nil.
func (s *AggregatorService) Forecast(
	ctx context.Context,
	window DateRange,
	group *GroupScope,
) (*CapacityForecast, error) {
	history, err := s.metrics.InterfaceUtilizationHistory(ctx, window)
	if err != nil {
		return nil, fmt.Errorf("reading interface utilization: %w", err)
	}

	out := &CapacityForecast{Window: window, Threshold: CapacityThreshold, Interfaces: []InterfaceForecast{}}
	if group != nil {
		out.Group = group.Name
	}
	for _, u := range history {
		if group != nil && !slices.Contains(group.Targets, u.TargetID) {
			continue
		}
		days := busyHours(u.Hours)
		trend, fitErr := forecast.Fit(days)
		if fitErr != nil {
			out.ShortHistory++
			continue
		}
		out.Interfaces = append(out.Interfaces, InterfaceForecast{
			Target:      u.Target,
			IfIndex:     u.IfIndex,
			IfName:      u.IfName,
			Days:        len(days),
			BusyHour:    days[len(days)-1].Value,
			Level:       trend.Level,
			TrendPerDay: trend.PerDay,
			Horizon:     trend.Horizon(),
			Crossing:    trend.Crossing(CapacityThreshold),
		})
	}
	slices.SortFunc(out.Interfaces, comparePressing)
	return out, nil
}

// busyHours returns each UTC day's busiest hour from hours, which are in time
// order, in day order.
func busyHours(hours []forecast.Point) []forecast.Point {
	var days []forecast.Point
	for _, h := range hours {
		last := len(days) - 1
		switch {
		case last < 0 || !sameUTCDay(days[last].At, h.At):
			days = append(days, h)
		case h.Value > days[last].Value:
			days[last] = h
		}
	}
	return days
}

func sameUTCDay(a, b time.Time) bool {
	return a.UTC().Truncate(hoursPerDay * time.Hour).Equal(b.UTC().Truncate(hoursPerDay * time.Hour))
}

func comparePressing(a, b InterfaceForecast) int {
	rank := func(o forecast.Outlook) int {
		return slices.Index([]forecast.Outlook{forecast.Above, forecast.Rising, forecast.Beyond, forecast.Steady}, o)
	}
	if c := cmp.Compare(rank(a.Outlook), rank(b.Outlook)); c != 0 {
		return c
	}
	var c int
	switch a.Outlook {
	case forecast.Above:
		c = cmp.Compare(b.Level, a.Level)
	case forecast.Rising:
		c = a.Estimate.Compare(*b.Estimate)
	case forecast.Beyond, forecast.Steady:
		c = cmp.Compare(b.TrendPerDay, a.TrendPerDay)
	}
	return cmp.Or(c, cmp.Compare(a.Target, b.Target), cmp.Compare(a.IfIndex, b.IfIndex))
}

// generateCapacity renders the forecast for the window generateReport stamped
// on report.
func (s *GeneratorService) generateCapacity(ctx context.Context, report *Report) ([]byte, error) {
	fc, err := s.aggregator.Forecast(ctx, *report.Parameters.DateRange, report.Parameters.Group)
	if err != nil {
		return nil, fmt.Errorf("forecast failed: %w", err)
	}

	switch report.Format {
	case FormatPDF:
		return s.generateCapacityPDF(report, fc)
	case FormatJSON:
		return marshalWindowedJSON(report, "forecast", fc)
	case FormatHTML, FormatCSV, FormatExcel, FormatMarkdown:
	}
	return nil, fmt.Errorf("unsupported format for a capacity forecast: %s", report.Format)
}

func (s *GeneratorService) generateCapacityPDF(report *Report, fc *CapacityForecast) ([]byte, error) {
	pdf, err := newDocument(report)
	if err != nil {
		return nil, err
	}

	pdf.AddPage()
	s.addPDFCover(pdf, report)

	share, threshold := pdf.words.Percent(forecastConfidence, 0), pdf.percent(fc.Threshold)
	counts := make(map[forecast.Outlook]int)
	for _, f := range fc.Interfaces {
		counts[f.Outlook]++
	}
	metrics := []pdfMetric{
		{pdf.words.Say("capacity.history"), pdf.words.Say(
			"range", "from", pdf.words.Date(fc.Window.Start), "to", pdf.words.Date(fc.Window.End),
		)},
	}
	if fc.Group != "" {
		metrics = append(metrics, pdfMetric{pdf.words.Say("summary.group"), fc.Group})
	}
	metrics = append(
		metrics,
		pdfMetric{
			pdf.words.Say("capacity.threshold"),
			pdf.words.Say("capacity.thresholdValue", "threshold", threshold),
		},
		pdfMetric{pdf.words.Say("capacity.forecast"), pdf.words.Int(len(fc.Interfaces))},
		pdfMetric{pdf.words.Say("capacity.over"), pdf.words.Int(counts[forecast.Above])},
		pdfMetric{pdf.words.Say("capacity.reaching"), pdf.words.Int(counts[forecast.Rising])},
		pdfMetric{pdf.words.Say("capacity.short"), pdf.words.Int(fc.ShortHistory)},
	)
	pdf.AddPage()
	s.addPDFSectionHeader(pdf, pdf.words.Say("capacity.title"))
	addPDFMetrics(pdf, metrics)

	addPDFSubsection(pdf, pdf.words.Say("capacity.pressing"))
	rows := make([][]string, 0, summaryListLimit)
	for _, f := range fc.Interfaces[:min(len(fc.Interfaces), summaryListLimit)] {
		reaches, between := capacityCells(pdf.words, &f)
		rows = append(rows, []string{
			f.label(), pdf.percent(f.BusyHour), signed(pdf.words, f.TrendPerDay), reaches, between,
		})
	}
	addPDFTable(pdf, []float64{70, 22, 22, 32, 44},
		[]string{
			pdf.words.Say("interfaces.interface"),
			pdf.words.Say("capacity.busyHour"),
			pdf.words.Say("capacity.trend"),
			pdf.words.Say(
				"capacity.reaches",
				"threshold",
				threshold,
			),
			pdf.words.Say("capacity.confidence", "share", share),
		},
		rows, pdf.words.Say("capacity.none", "days", pdf.words.Int(forecast.MinPoints)))
	addPDFMore(pdf, len(fc.Interfaces))

	pdf.Ln(pdfSectionSpacingSmall)
	pdf.SetFont("I", pdfFontSizeSmall)
	pdf.SetTextColor(pdfColorGrayMid, pdfColorGrayMid, pdfColorGrayMid)
	pdf.MultiCell(0, pdfCellHeightSeverity, pdf.words.Say("capacity.method", "share", share),
		"", "L", false)

	return pdf.bytes()
}

// capacityCells returns the cells of f that say when it reaches the threshold,
// and the range of that day.
func capacityCells(words *reporttext.Texts, f *InterfaceForecast) (string, string) {
	day := func(t time.Time) string { return words.ShortDate(t.UTC()) }
	switch f.Outlook {
	case forecast.Above:
		return words.Say("capacity.alreadyOver"), "-"
	case forecast.Rising:
		if f.Latest == nil {
			return day(*f.Estimate), words.Say("capacity.fromDay", "day", day(*f.Earliest))
		}
		return day(*f.Estimate), words.Say("range", "from", day(*f.Earliest), "to", day(*f.Latest))
	case forecast.Beyond:
		return words.Say("capacity.afterDay", "day", day(f.Horizon)), "-"
	case forecast.Steady:
	}
	return words.Say("capacity.steady"), "-"
}

// signed is v with its sign, to tell a trend from a level.
func signed(words *reporttext.Texts, v float64) string {
	if v < 0 {
		return words.Number(v, exactDecimals)
	}
	return "+" + words.Number(v, exactDecimals)
}
