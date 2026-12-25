package reporting

// services_aggregator.go contains AggregatorService: rolls up devices,
// vulnerabilities, performance, and top issues over a period.

import (
	"context"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/config"
)

// AggregatorService aggregates data for reports. It reads metrics through the
// MetricsRepo port and owns the severity-bucket / category semantics.
type AggregatorService struct {
	cfg     *config.Config
	metrics MetricsRepo
}

// NewAggregatorService creates a new aggregator service.
func NewAggregatorService(cfg *config.Config, metrics MetricsRepo) *AggregatorService {
	return &AggregatorService{
		cfg:     cfg,
		metrics: metrics,
	}
}

// Aggregate collects and aggregates data for a time period.
func (s *AggregatorService) Aggregate(
	ctx context.Context,
	period, _, _ string,
) (*AggregatedData, error) {
	// Calculate date range based on period
	now := time.Now()
	var startDate time.Time

	switch period {
	case PeriodDaily:
		startDate = now.AddDate(0, 0, -1)
	case PeriodWeekly:
		startDate = now.AddDate(0, 0, -7)
	case PeriodMonthly:
		startDate = now.AddDate(0, -1, 0)
	default:
		startDate = now.AddDate(0, 0, -7) // Default to weekly
	}

	data := &AggregatedData{
		Period:    period,
		StartDate: startDate,
		EndDate:   now,
	}

	// A failed read fails the report: a section left at zero would read as a
	// network with nothing to report.
	var err error
	if data.DeviceCount, err = s.metrics.CountDevices(ctx, startDate); err != nil {
		return nil, err
	}
	if err = s.aggregateVulnerabilities(ctx, data, startDate); err != nil {
		return nil, err
	}
	if data.Performance, err = s.metrics.PerformanceMetrics(ctx, startDate); err != nil {
		return nil, err
	}
	if data.TopIssues, err = s.metrics.TopIssues(ctx, startDate); err != nil {
		return nil, err
	}
	return data, nil
}

func (s *AggregatorService) aggregateVulnerabilities(
	ctx context.Context,
	data *AggregatedData,
	since time.Time,
) error {
	// The domain owns the meaning of each severity bucket; the repo returns the
	// raw severity → count.
	counts, err := s.metrics.VulnerabilitySeverityCounts(ctx, since)
	if err != nil {
		return err
	}
	for severity, count := range counts {
		switch severity {
		case statusCritical:
			data.VulnCount.Critical = count
		case "high":
			data.VulnCount.High = count
		case "medium":
			data.VulnCount.Medium = count
		case "low":
			data.VulnCount.Low = count
		}
		data.VulnCount.Total += count
	}
	return nil
}
