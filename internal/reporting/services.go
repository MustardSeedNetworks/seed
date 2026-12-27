package reporting

// services.go holds the reporting-package constants and the GeneratorService
// struct + orchestration: Generate (async entry), generateReport (the worker
// goroutine), saveReportFile, failReport, and saveReport. The PDF rendering,
// HTML/CSV/JSON renderers, report-record CRUD, bulk Export, plus the
// Template / Scheduler / Aggregator services each live in their own
// services_*.go file.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/apierr/classify"
	"github.com/MustardSeedNetworks/roots/pkg/supervise"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// DefaultReportsPath is the default directory for storing generated reports.
const DefaultReportsPath = "data/reports"

// DefaultReportTTL is how long reports are kept before expiring.
const DefaultReportTTL = 7 * 24 * time.Hour

// defaultReportTimeLimit is how long one report may take to generate. It keeps
// a report that cannot finish from holding up the ones behind it.
const defaultReportTimeLimit = 5 * time.Minute

// Period constants for report aggregation.
const (
	PeriodDaily   = "daily"
	PeriodWeekly  = "weekly"
	PeriodMonthly = "monthly"
)

// PDF layout and formatting constants.
const (
	// Page margins and spacing.
	pdfPageMarginBottom    = 15  // Bottom margin for auto page break
	pdfCoverTopMargin      = 60  // Top margin on cover page
	pdfSectionSpacingSmall = 5   // Small vertical spacing between sections
	pdfSectionSpacingMed   = 10  // Medium vertical spacing between sections
	pdfSectionSpacingLarge = 20  // Large vertical spacing between sections
	pdfLineStartX          = 10  // X coordinate for horizontal line start
	pdfLineEndX            = 200 // X coordinate for horizontal line end

	// Font sizes.
	pdfFontSizeCoverTitle = 28 // Cover page title font size
	pdfFontSizeCoverName  = 16 // Cover page report name font size
	pdfFontSizeCoverMeta  = 12 // Cover page metadata font size
	pdfFontSizeSection    = 14 // Section header font size
	pdfFontSizeSubsection = 11 // Subsection header font size
	pdfFontSizeBody       = 10 // Body text font size
	pdfFontSizeSmall      = 9  // Small text font size

	// Cell dimensions.
	pdfCellHeightTitle    = 15 // Height for title cells
	pdfCellHeightSubtitle = 10 // Height for subtitle/name cells
	pdfCellHeightBody     = 8  // Height for body text cells
	pdfCellHeightMetric   = 7  // Height for metric rows
	pdfCellHeightSeverity = 6  // Height for severity list items
	pdfLabelColumnWidth   = 80 // Width for label columns in metric tables
	pdfSeverityLabelWidth = 30 // Width for severity labels

	// pdfSubsectionStart is a subsection's heading with the first lines below
	// it: a table's header and a name that takes three lines.
	pdfSubsectionStart = pdfSectionSpacingSmall + pdfCellHeightBody + 4*pdfCellHeightSeverity

	// Colors (RGB components).
	pdfColorGrayLight = 200 // Light gray for divider lines
	pdfColorGrayMid   = 100 // Medium gray for metadata text
	pdfColorGrayDark  = 80  // Dark gray for label text
)

// Date calculation constants.
const (
	hoursPerDay           = 24 // Hours in a day for period calculations
	monthlyThresholdDays  = 30 // Days threshold for monthly period
	daysInWeek            = 7  // Days in a week for modular arithmetic
	topIssuesDisplayLimit = 5  // Maximum top issues to display in reports
)

// Reporting entity-name constants used as switch discriminators across
// template section IDs.
const (
	entityDevices = "devices"
)

// Template section order constants.
const (
	sectionOrderOverview    = 1 // Order for overview/summary sections
	sectionOrderSecondary   = 2 // Order for secondary sections (security, critical, devices)
	sectionOrderTertiary    = 3 // Order for tertiary sections (performance, high severity, software)
	sectionOrderQuaternary  = 4 // Order for fourth sections (recommendations, medium severity, changes)
	sectionOrderQuinary     = 5 // Order for fifth sections (low severity)
	sectionOrderRemediation = 6 // Order for remediation section
)

// GeneratorService generates reports in various formats. It is persistence-free:
// report records go through the ReportRepo port.
type GeneratorService struct {
	cfg         *config.Config
	reports     ReportRepo
	templates   *TemplateService
	aggregator  *AggregatorService
	reportsPath string
	timeLimit   time.Duration
	mu          sync.RWMutex

	// slot holds the one report being generated. The rest wait as pending: two
	// heavy reports at once would starve everything else that reads the disk.
	slot chan struct{}
}

// GeneratorOption customises a [GeneratorService].
type GeneratorOption func(*GeneratorService)

// WithReportTimeLimit replaces how long one report may take.
func WithReportTimeLimit(d time.Duration) GeneratorOption {
	return func(s *GeneratorService) { s.timeLimit = d }
}

// NewGeneratorService creates a new generator service.
func NewGeneratorService(
	cfg *config.Config,
	reports ReportRepo,
	templates *TemplateService,
	aggregator *AggregatorService,
	opts ...GeneratorOption,
) *GeneratorService {
	s := &GeneratorService{
		cfg:         cfg,
		reports:     reports,
		templates:   templates,
		aggregator:  aggregator,
		reportsPath: DefaultReportsPath,
		timeLimit:   defaultReportTimeLimit,
		slot:        make(chan struct{}, 1),
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// Load fails the reports the last run left waiting or half done. Nothing
// resumes them, so they would otherwise show as being generated for good.
func (s *GeneratorService) Load(ctx context.Context) error {
	n, err := s.reports.FailUnfinished(ctx, unfinishedReport)
	if err != nil {
		return err
	}
	if n > 0 {
		logging.FromContext(ctx).WarnContext(ctx, "reports left unfinished by the last run",
			"event", "report.generate.interrupted", "count", n)
	}
	return nil
}

// Generate creates a report with the given parameters.
func (s *GeneratorService) Generate(
	ctx context.Context,
	reportType ReportType,
	format ExportFormat,
	params ReportParams,
) (*Report, error) {
	return s.start(ctx, reportType, format, params, func(error) {})
}

// unfinishedReport is the error of a report that Seed stopped in the middle of.
const unfinishedReport = "Seed stopped before the report was finished. Generate it again."

// endOf is how the report of a run that was unfinished when Seed stopped went.
// Seed can stop after the report ended and before its schedule noted that.
func (s *GeneratorService) endOf(ctx context.Context, reportID string) error {
	report, err := s.GetReport(ctx, reportID)
	switch {
	case err != nil:
		return fmt.Errorf("%w: %w", errInterrupted, err)
	case report.Status == StatusComplete:
		return nil
	case report.Status == StatusFailed && report.Error != unfinishedReport:
		return errors.New(report.Error)
	default:
		return errInterrupted
	}
}

// errReportDeleted ends the generation of a report somebody deleted meanwhile.
var errReportDeleted = errors.New("the report was deleted before it was finished")

// start is Generate, and calls done once the report returned here is finished:
// with nil when its file is there, or with what stopped it.
func (s *GeneratorService) start(
	ctx context.Context, reportType ReportType, format ExportFormat, params ReportParams, done func(error),
) (*Report, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	words, err := params.texts()
	if err != nil {
		return nil, err
	}

	// Create report record
	report := &Report{
		ID:         uuid.New().String(),
		Name:       reportName(words, reportType, time.Now()),
		Parameters: params,
		Type:       reportType,
		Format:     format,
		Status:     StatusPending,
		CreatedAt:  time.Now(),
	}
	if err = words.Err(); err != nil {
		return nil, err
	}

	// Save initial report record
	if err = s.saveReport(ctx, report); err != nil {
		return nil, fmt.Errorf("saving report: %w", err)
	}

	// Generate report asynchronously. Return a snapshot to the caller so they
	// can observe the initial pending state without racing the goroutine's
	// later writes to Status / CompletedAt / ExpiresAt / FileSize. Callers
	// wanting to observe progress should use GetReport(id), which reads
	// through s.mu.
	// WithoutCancel inherits logging values from the caller but detaches
	// lifecycle so the generation outlives the originating request/op.
	go func() { done(s.generateReport(context.WithoutCancel(ctx), report)) }()

	snapshot := *report
	return &snapshot, nil
}

// generateReport performs the actual report generation, once the reports asked
// for before it are done.
func (s *GeneratorService) generateReport(ctx context.Context, report *Report) error {
	s.slot <- struct{}{}
	defer func() { <-s.slot }()

	s.mu.Lock()
	report.Status = StatusGenerating
	// A summary and a forecast cover an exact window, recorded on the report
	// so their numbers can be checked against the stores for the same window.
	generate := s.generateAggregate
	switch report.Type {
	case ReportTypeSummary:
		window := summaryWindowEnding(time.Now())
		report.Parameters.DateRange = &window
		generate = s.generateSummary
	case ReportTypeCapacity:
		window := capacityWindowEnding(time.Now())
		report.Parameters.DateRange = &window
		generate = s.generateCapacity
	case ReportTypeExecutive, ReportTypeDetailed, ReportTypeVulnerability, ReportTypeCompliance,
		ReportTypeInventory, ReportTypePerformance, ReportTypeIncident, ReportTypeCustom:
	}
	err := s.updateReport(ctx, report)
	s.mu.Unlock()

	// Deleted between Generate returning and its turn: stop
	// rather than do the work and write a row nobody asked to keep.
	if err != nil {
		return err
	}

	size, err := s.supervised(ctx, report, generate)
	if err != nil {
		s.failReport(ctx, report, err)
		return err
	}

	// Update report status
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	expires := now.Add(DefaultReportTTL)
	report.Status = StatusComplete
	report.CompletedAt = &now
	report.ExpiresAt = &expires
	report.FileSize = size

	return s.updateReport(ctx, report)
}

type generateFunc func(context.Context, *Report) ([]byte, error)

// supervised writes the report's file and returns its size. A panic on the way is
// this report's failure: nothing above this goroutine would recover it, and it
// would end Seed.
func (s *GeneratorService) supervised(ctx context.Context, report *Report, generate generateFunc) (int64, error) {
	var size int64
	var err error
	group := supervise.New(logging.FromContext(ctx))
	group.Add("report:"+report.ID, supervise.Fatal, func(ctx context.Context) error {
		size, err = s.writeReport(ctx, report, generate)
		return nil // failReport logs err
	})
	// A supervisor whose context is cancelled takes a panic for part of the stop
	// and reports none, so it gets one that cannot be.
	group.Start(context.WithoutCancel(ctx))
	if panicked := group.Wait(); panicked != nil {
		return 0, panicked
	}
	return size, err
}

func (s *GeneratorService) writeReport(ctx context.Context, report *Report, generate generateFunc) (int64, error) {
	content, err := s.withinTimeLimit(ctx, report, generate)
	if err != nil {
		return 0, fmt.Errorf("rendering report: %w", err)
	}
	if err = s.saveReportFile(report, content); err != nil {
		return 0, fmt.Errorf("saving report file: %w", err)
	}
	return int64(len(content)), nil
}

// withinTimeLimit runs generate for at most the time limit. The limit's own
// error replaces the one it caused, which names whichever query was cut off.
func (s *GeneratorService) withinTimeLimit(
	ctx context.Context, report *Report, generate generateFunc,
) ([]byte, error) {
	limited, cancel := context.WithTimeout(ctx, s.timeLimit)
	defer cancel()
	content, err := generate(limited, report)
	if err != nil && errors.Is(limited.Err(), context.DeadlineExceeded) {
		return nil, apierr.Wrap(&timeLimitError{after: s.timeLimit, cause: err}, apierr.Unavailable,
			fmt.Sprintf("it took too long and was stopped after %s.", limitText(s.timeLimit)),
			"Try again when Seed is less busy. Capacity and summary reports can also be limited to one device group.")
	}
	return content, err
}

// limitText is a time limit as an operator reads it.
func limitText(d time.Duration) string {
	if d%time.Minute == 0 {
		return fmt.Sprintf("%d minutes", int(d.Minutes()))
	}
	return d.String()
}

// generateAggregate renders every report type but the summary and the
// capacity forecast from the period aggregate.
func (s *GeneratorService) generateAggregate(ctx context.Context, report *Report) ([]byte, error) {
	dateRange := PeriodWeekly
	if report.Parameters.DateRange != nil {
		days := report.Parameters.DateRange.End.Sub(report.Parameters.DateRange.Start).Hours() / hoursPerDay
		if days > monthlyThresholdDays {
			dateRange = PeriodMonthly
		} else if days <= 1 {
			dateRange = PeriodDaily
		}
	}

	data, err := s.aggregator.Aggregate(ctx, dateRange, "", "")
	if err != nil {
		return nil, fmt.Errorf("aggregation failed: %w", err)
	}

	var content []byte
	switch report.Format {
	case FormatPDF:
		content, err = s.generatePDF(report, data)
	case FormatHTML:
		content, err = s.generateHTML(report, data)
	case FormatCSV:
		content, err = s.generateCSV(report, data)
	case FormatJSON:
		content, err = s.generateJSON(report, data)
	case FormatExcel, FormatMarkdown:
		err = fmt.Errorf("unsupported format: %s", report.Format)
	}

	if err != nil {
		return nil, fmt.Errorf("generation failed: %w", err)
	}
	return content, nil
}

func (s *GeneratorService) saveReportFile(report *Report, content []byte) error {
	// Ensure reports directory exists
	if err := os.MkdirAll(s.reportsPath, 0o750); err != nil {
		return fmt.Errorf("creating reports directory: %w", err)
	}

	// Generate filename
	ext := string(report.Format)
	filename := fmt.Sprintf("%s.%s", report.ID, ext)
	filepath := filepath.Join(s.reportsPath, filename)

	// Write file
	if err := os.WriteFile(filepath, content, 0o600); err != nil {
		return fmt.Errorf("writing report file: %w", err)
	}

	report.FilePath = filepath
	return nil
}

// failReport records a generation that failed. The cause is logged, never
// stored: Error is what the operator reads in the report list, so it says what
// happened and the next step (a report directory the service cannot write
// names the directory and how to check it).
func (s *GeneratorService) failReport(ctx context.Context, report *Report, cause error) {
	logging.FromContext(ctx).ErrorContext(ctx, "report generation failed",
		"event", "report.generate.failed", "report_id", report.ID, "error", cause)

	text := "The report could not be generated. Generate it again; if it fails again, the service log has " +
		"the cause under event=report.generate.failed, report_id=" + report.ID + "."
	// An *apierr.Error is already written for the operator; classify returns
	// it unchanged.
	if e := classify.Cause(cause); e != nil {
		text = "The report could not be generated: " + e.Message + " " + e.Hint
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	report.Status = StatusFailed
	report.Error = text
	_ = s.updateReport(ctx, report) // logged there
}

func (s *GeneratorService) saveReport(ctx context.Context, report *Report) error {
	return s.reports.SaveReport(ctx, report)
}

// updateReport persists a status change from the generation goroutine. It
// returns errReportDeleted when the report is gone: generation outlives the request
// that started it, so a caller may have deleted the report in between. Writing it
// back with SaveReport would resurrect the row (#2154).
func (s *GeneratorService) updateReport(ctx context.Context, report *Report) error {
	live, err := s.reports.UpdateReport(ctx, report)
	if err != nil {
		logging.FromContext(ctx).ErrorContext(ctx, "persisting report status failed",
			"event", "report.update.failed",
			"report_id", report.ID,
			"status", string(report.Status),
			"error", err)
		return fmt.Errorf("saving the report's state: %w", err)
	}
	if !live {
		return errReportDeleted
	}
	return nil
}
