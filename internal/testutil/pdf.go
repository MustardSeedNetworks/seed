package testutil

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"io"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"
)

var (
	pdfStream = regexp.MustCompile(`/Length (\d+)>>\r?\nstream\r?\n`)
	pdfShown  = regexp.MustCompile(`(?s)Td \(((?:[^()\\]|\\.)*)\)\s*Tj`)
)

// PDFText is every string pdf prints, in drawing order. It reads what fpdf
// writes for an embedded font: UTF-16 text in compressed streams. Each stream is
// taken by its /Length, not up to the next "endstream": compressed bytes can end
// in a CR, and trimming it as a line ending dropped that page's text (#3138).
func PDFText(t *testing.T, pdf []byte) []string {
	t.Helper()
	unescape := strings.NewReplacer(`\\`, `\`, `\(`, "(", `\)`, ")", `\r`, "\r")
	var text []string
	for _, at := range pdfStream.FindAllSubmatchIndex(pdf, -1) {
		length, err := strconv.Atoi(string(pdf[at[2]:at[3]]))
		if err != nil || at[1]+length > len(pdf) {
			t.Fatalf("a stream runs past the end of the file: %v", err)
		}
		r, err := zlib.NewReader(bytes.NewReader(pdf[at[1] : at[1]+length]))
		if err != nil {
			continue // a letter map, stored as it is
		}
		content, err := io.ReadAll(r)
		if err != nil {
			t.Fatalf("read a page: %v", err)
		}
		for _, m := range pdfShown.FindAllSubmatch(content, -1) {
			raw := []byte(unescape.Replace(string(m[1])))
			units := make([]uint16, len(raw)/binary.Size(uint16(0)))
			if _, err = binary.Decode(raw, binary.BigEndian, units); err != nil {
				t.Fatalf("read a text: %v", err)
			}
			text = append(text, string(utf16.Decode(units)))
		}
	}
	if len(text) == 0 {
		t.Fatal("the file prints no text")
	}
	return text
}
