package api

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/MustardSeedNetworks/seed/internal/reporting"
)

func TestAScheduleSaysHowItsLastRunWent(t *testing.T) {
	t.Parallel()
	due := time.Date(2026, time.December, 1, 6, 0, 0, 0, time.UTC)
	sr := &reporting.ScheduledReport{}
	assert.Nil(t, toReportScheduleInfo(sr).LastOutcome)
	sr.Outcome = &reporting.RunOutcome{
		Result:   reporting.RunFailed,
		ReportID: "r1",
		Due:      &due,
		Reason:   reporting.ReasonNotWritable,
		Path:     "/var/reports",
	}
	assert.Equal(t, &ReportRunOutcome{
		Result: "failed", Due: "2026-12-01T06:00:00Z", Reason: "notWritable", Path: "/var/reports",
	}, toReportScheduleInfo(sr).LastOutcome)
}
