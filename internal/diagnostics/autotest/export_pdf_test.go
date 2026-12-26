package autotest_test

import (
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/roots/pkg/pdfdoc/pdfdoctest"

	"github.com/MustardSeedNetworks/seed/internal/diagnostics/autotest"
)

func TestPDFPrintsNamesAsTheyAreWritten(t *testing.T) {
	t.Parallel()
	long := strings.TrimSpace(strings.Repeat("Ñandú wide ", 5))
	for name, want := range map[string]string{
		"Edificio Núñez": "Edificio Núñez",
		"Café ñ":         "Café ñ",
		"Сеть":           "Сеть",
		"家📶":             `\u{5bb6}\u{1f4f6}`,
		long:             long,
	} {
		t.Run(want, func(t *testing.T) {
			t.Parallel()
			run := &autotest.Report{
				ID: "11111111-2222-3333-4444-555555555555", Interface: name, JackLabel: name, AssetTag: name,
				Verdict: autotest.OutcomeUnknown, StartedAt: time.Now(), DurationMs: 1234567,
				Stages: []autotest.StageReport{{
					Stage: "wifi", Outcome: autotest.OutcomeUnknown, DurationMs: 1234567, Message: name,
					Readings: []autotest.Reading{{Label: "ssid", Value: name}},
				}},
			}
			pdf, err := autotest.PDF(run, run)
			require.NoError(t, err)
			text := pdfdoctest.Text(t, pdf)

			// Interface, jack label, asset tag and message on lines of their
			// own, and one reading; a long name takes several lines.
			assert.Equal(t, 5, strings.Count(strings.Join(text, " "), want), "%q", text)
			assert.Contains(t, strings.Join(text, " "), "ssid: "+want)
			for _, line := range text {
				assert.False(t, strings.HasSuffix(line, "…"), "%q does not fit its cell", line)
			}
		})
	}
}

// An emoji that reached fpdf would end the program, so one is in every text of
// the result, those with a fixed vocabulary included.
func TestPDFSurvivesAnEmojiInEveryText(t *testing.T) {
	t.Parallel()
	const emoji = "📶"
	run := &autotest.Report{
		ID: emoji, Interface: emoji, JackLabel: emoji, AssetTag: emoji, Verdict: emoji, PreviousID: emoji,
		Stages: []autotest.StageReport{{
			Stage: emoji, Outcome: emoji, Reason: emoji, Message: emoji,
			Readings: []autotest.Reading{{Label: emoji, Value: emoji}},
		}},
	}
	pdf, err := autotest.PDF(run, run)
	require.NoError(t, err)
	text := strings.Join(pdfdoctest.Text(t, pdf), "\n")
	assert.NotContains(t, text, emoji)
	assert.Equal(t, 14, strings.Count(text, `\u{1f4f6}`), "%s", text)
}
