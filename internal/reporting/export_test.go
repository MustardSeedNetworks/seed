package reporting

import (
	"context"
	"time"
)

// Export internal functions and methods for testing.

// ExportCalculateNextRun exposes the internal calculateNextRun function for testing.
func ExportCalculateNextRun(schedule *Schedule, now time.Time) *time.Time {
	return calculateNextRun(schedule, now)
}

// ExportGenerateHTML exposes the generateHTML method for testing.
func (s *GeneratorService) ExportGenerateHTML(report *Report, data *AggregatedData) ([]byte, error) {
	return s.generateHTML(report, data)
}

// ExportGenerateCSV exposes the generateCSV method for testing.
func (s *GeneratorService) ExportGenerateCSV(report *Report, data *AggregatedData) ([]byte, error) {
	return s.generateCSV(report, data)
}

// ExportGenerateJSON exposes the generateJSON method for testing.
func (s *GeneratorService) ExportGenerateJSON(report *Report, data *AggregatedData) ([]byte, error) {
	return s.generateJSON(report, data)
}

// ExportGeneratePDF exposes the generatePDF method for testing.
func (s *GeneratorService) ExportGeneratePDF(report *Report, data *AggregatedData) ([]byte, error) {
	return s.generatePDF(report, data)
}

// ExportGenerateSummaryPDF exposes the generateSummaryPDF method for testing.
func (s *GeneratorService) ExportGenerateSummaryPDF(report *Report, sum *NetworkSummary) ([]byte, error) {
	return s.generateSummaryPDF(report, sum)
}

// ExportGenerateCapacityPDF exposes the generateCapacityPDF method for testing.
func (s *GeneratorService) ExportGenerateCapacityPDF(report *Report, fc *CapacityForecast) ([]byte, error) {
	return s.generateCapacityPDF(report, fc)
}

// ExportSaveReportFile exposes the saveReportFile method for testing.
func (s *GeneratorService) ExportSaveReportFile(report *Report, content []byte) error {
	return s.saveReportFile(report, content)
}

// ExportFailReport exposes the failReport method for testing.
func (s *GeneratorService) ExportFailReport(ctx context.Context, report *Report, cause error) {
	s.failReport(ctx, report, cause)
}

// ExportSaveReport exposes the saveReport method for testing.
func (s *GeneratorService) ExportSaveReport(ctx context.Context, report *Report) error {
	return s.saveReport(ctx, report)
}

// ExportAggregateVulnerabilities exposes the aggregateVulnerabilities method for testing.
func (s *AggregatorService) ExportAggregateVulnerabilities(
	ctx context.Context,
	data *AggregatedData,
	since time.Time,
) error {
	return s.aggregateVulnerabilities(ctx, data, since)
}

// ExportLoadSchedules exposes the loadSchedules method for testing.
func (s *SchedulerService) ExportLoadSchedules(ctx context.Context) error {
	return s.loadSchedules(ctx)
}

// ExportCheckSchedules exposes the checkSchedules method for testing.
func (s *SchedulerService) ExportCheckSchedules(ctx context.Context) {
	s.checkSchedules(ctx)
}

// ExportRunScheduledReport exposes the runScheduledReport method for testing.
func (s *SchedulerService) ExportRunScheduledReport(ctx context.Context, schedule *ScheduledReport) {
	s.runScheduledReport(ctx, schedule)
}

// ExportGenerateScheduled starts a run of schedule without noting it.
func (s *SchedulerService) ExportGenerateScheduled(ctx context.Context, schedule *ScheduledReport) error {
	_, err := s.startScheduled(ctx, schedule, func(error) {})
	return err
}

// ExportSaveSchedule exposes the saveSchedule method for testing.
func (s *SchedulerService) ExportSaveSchedule(ctx context.Context, sr *ScheduledReport) error {
	return s.saveSchedule(ctx, sr)
}

// ExportLoadBuiltInTemplates exposes the loadBuiltInTemplates method for testing.
func (s *TemplateService) ExportLoadBuiltInTemplates() {
	s.loadBuiltInTemplates()
}

// SetReportsPath allows setting a custom reports path for testing.
func (s *GeneratorService) SetReportsPath(path string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.reportsPath = path
}

// GetReportsPath returns the current reports path.
func (s *GeneratorService) GetReportsPath() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.reportsPath
}

// ExportTemplate looks up a template through the scheduler's generator.
func (s *SchedulerService) ExportTemplate(id string) (*Template, bool) {
	return s.generator.templates.Get(id)
}

// ExportFailedRun exposes failedRun for testing.
func ExportFailedRun(cause error) *RunOutcome { return failedRun(cause) }
