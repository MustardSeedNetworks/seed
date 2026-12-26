package reporting

// services_document.go is what every rendered report shares: its texts in the
// language it was asked for in, and the PDF they are printed on.

import (
	"bytes"
	"embed"
	"fmt"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/pdfdoc"
	"github.com/MustardSeedNetworks/roots/pkg/reporttext"
)

// locales is what the reports say, in a file for each language.
//
//go:embed locales/*.json
var locales embed.FS

// texts is the reports' texts in the language p names. Naming none is an error:
// whoever asks for a report knows its reader, and this package does not.
func (p *ReportParams) texts() (*reporttext.Texts, error) {
	file, err := locales.ReadFile("locales/" + string(p.Language) + ".json")
	if err != nil {
		return nil, reporttext.ErrLanguage
	}
	return reporttext.New(p.Language, file)
}

// reportName is what a report made at now is called in the list and on its
// cover.
func reportName(words *reporttext.Texts, reportType ReportType, now time.Time) string {
	return words.Say("name", "type", words.Code("type", string(reportType)), "date", words.Date(now))
}

// exactDecimals is how many decimals a rate or a measured mean is printed with.
const exactDecimals = 2

// document is a report being printed.
type document struct {
	*pdfdoc.Document

	words *reporttext.Texts
}

func newDocument(report *Report) (*document, error) {
	words, err := report.Parameters.texts()
	if err != nil {
		return nil, err
	}
	pdf, err := pdfdoc.New()
	if err != nil {
		return nil, err
	}
	pdf.SetAutoPageBreak(true, pdfPageMarginBottom)
	return &document{Document: pdf, words: words}, nil
}

// bytes is the finished PDF. A report that lacked a text is an error, never a
// file with a gap in it.
func (d *document) bytes() ([]byte, error) {
	if err := d.words.Err(); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := d.Output(&buf); err != nil {
		return nil, fmt.Errorf("pdf output: %w", err)
	}
	return buf.Bytes(), nil
}

func (d *document) percent(v float64) string { return d.words.Percent(v, 1) }
