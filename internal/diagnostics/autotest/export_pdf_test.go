package autotest_test

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/roots/pkg/pdfdoc/pdfdoctest"
	"github.com/MustardSeedNetworks/roots/pkg/reporttext"
	"github.com/MustardSeedNetworks/roots/pkg/reporttext/reporttexttest"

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
			pdf, err := autotest.PDF(run, run, reporttext.English)
			require.NoError(t, err)
			text := pdfdoctest.Text(t, pdf)

			// Interface, jack label, asset tag and message on lines of their
			// own, and one reading; a long name takes several lines.
			assert.Equal(t, 5, strings.Count(strings.Join(text, " "), want), "%q", text)
			assert.Contains(t, strings.Join(text, " "), "Network (SSID): "+want)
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
	pdf, err := autotest.PDF(run, run, reporttext.English)
	require.NoError(t, err)
	text := strings.Join(pdfdoctest.Text(t, pdf), "\n")
	assert.NotContains(t, text, emoji)
	assert.Equal(t, 14, strings.Count(text, `\u{1f4f6}`), "%s", text)
}

// The sheet words the codes as the AutoTest page does, in both languages.
func TestThePrintedResultSaysWhatThePageSays(t *testing.T) {
	t.Parallel()
	files := map[string][]byte{}
	for _, language := range []string{"en", "es"} {
		file, err := os.ReadFile(filepath.Join("locales", language+".json"))
		require.NoError(t, err)
		files[language] = file
		var sheet map[string]any
		require.NoError(t, json.Unmarshal(file, &sheet))

		file, err = os.ReadFile(filepath.Join("..", "..", "i18n", "locales", language, "pages.json"))
		require.NoError(t, err)
		var page struct {
			Autotest map[string]any `json:"autotest"`
		}
		require.NoError(t, json.Unmarshal(file, &page))
		for _, group := range []string{"stage", "outcome", "reason", "reading", "cause"} {
			assert.Equal(t, page.Autotest[group], sheet[group], "%s: %s", language, group)
		}
	}
	reporttexttest.SameTexts(t, files["en"], files["es"],
		"stage.wifi", "stage.cable", "stage.dhcp", "stage.dns", "stage.vlan", "stage.internet", "reading.snr")
}

// everyCode is a run with every stage, outcome, reason and reading the page has
// a text for, and a measured value of each form.
func everyCode(t *testing.T) *autotest.Report {
	t.Helper()
	file, err := os.ReadFile(filepath.Join("locales", "en.json"))
	require.NoError(t, err)
	words, err := reporttext.Read(file)
	require.NoError(t, err)
	codes := func(group string) []string {
		var found []string
		for _, key := range slices.Sorted(maps.Keys(words)) {
			if code, ok := strings.CutPrefix(key, group+"."); ok {
				found = append(found, code)
			}
		}
		return found
	}
	run := &autotest.Report{
		ID: "1", Interface: "zyx", StartedAt: time.Date(2026, time.September, 2, 7, 5, 0, 0, time.UTC),
		Verdict: autotest.OutcomeFail, DurationMs: 12345,
	}
	stages, outcomes := codes("stage"), codes("outcome")
	for i, reason := range codes("reason") {
		run.Stages = append(run.Stages, autotest.StageReport{
			Stage:   autotest.StageName(stages[i%len(stages)]),
			Outcome: autotest.Outcome(outcomes[i%len(outcomes)]),
			Reason:  autotest.Reason(reason), DurationMs: 12,
		})
	}
	for _, cause := range codes("cause") {
		run.Stages = append(run.Stages, autotest.StageReport{
			Stage: autotest.StageDNS, Outcome: autotest.OutcomeFail, Reason: autotest.ReasonError,
			Message: "what the check said", Cause: autotest.Cause(cause),
		})
	}
	run.Stages = append(run.Stages,
		autotest.StageReport{
			Stage: autotest.StageCable, Outcome: autotest.OutcomeFail, Reason: autotest.ReasonCableFault,
			Message: "Pair A (1-2): open",
		},
		autotest.StageReport{
			Stage: autotest.StageDHCP, Outcome: autotest.OutcomeUnknown, Reason: autotest.ReasonError, Message: "zyx",
		},
	)
	readings := []autotest.Reading{
		{Label: "pair 1-2", Value: "open 12.5 m"},
		{Label: "zyx (192.0.2.1)", Value: "unreachable"},
		{Label: "zyx (192.0.2.2)", Value: "3.4 ms"},
	}
	for _, label := range codes("reading") {
		readings = append(readings, autotest.Reading{Label: label, Value: "1"})
	}
	for _, value := range codes("value") {
		readings = append(readings, autotest.Reading{Label: "duplex", Value: value})
	}
	run.Stages[0].Readings = readings
	run.Stages[1].Readings = []autotest.Reading{{Label: "ssid", Value: "full 2.4"}, {Label: "band", Value: "2.4GHz"}}
	return run
}

func TestTheSpanishSheetHasNoEnglishInIt(t *testing.T) {
	t.Parallel()
	run := everyCode(t)
	sheet := func(language reporttext.Language) []string {
		pdf, err := autotest.PDF(run, run, language)
		require.NoError(t, err)
		return pdfdoctest.Text(t, pdf)
	}
	english, spanish := sheet(reporttext.English), sheet(reporttext.Spanish)
	both := []string{
		"autotest",
		"bssid",
		"cable",
		"dhcp",
		"dns",
		"fi",
		"full",
		"ghz",
		"internet",
		"macos",
		"ms",
		"no",
		"ok",
		"original",
		"ping",
		"seed",
		"snr",
		"ssid",
		"switch",
		"utc",
		"vlan",
		"wi",
		"windows",
		"wlan",
		"zyx",
	}
	for _, word := range reporttexttest.SharedWords(english, spanish) {
		assert.Contains(t, both, word, "the Spanish sheet says %q, as the English one does", word)
	}
	for _, line := range slices.Concat(english, spanish) {
		assert.False(t, strings.HasSuffix(line, "…"), "%q does not fit its cell", line)
	}
	for _, want := range []string{
		"2 de septiembre de 2026, 07:05 UTC", "12,3 s", "FALLO", "Par 1-2: abierto 12,5 m",
		"zyx (192.0.2.1): sin respuesta", "zyx (192.0.2.2): 3,4 ms", "Red (SSID): full 2.4",
		"Banda: 2,4 GHz", "Mensaje original: zyx", "No se encontró ninguna concesión DHCP",
	} {
		assert.Contains(t, spanish, want)
	}
}
