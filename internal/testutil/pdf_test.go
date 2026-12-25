package testutil_test

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/MustardSeedNetworks/seed/internal/testutil"
)

// TestPDFTextKeepsAStreamEndingInCR: a compressed stream whose last byte is a
// CR still yields its text (#3138).
func TestPDFTextKeepsAStreamEndingInCR(t *testing.T) {
	t.Parallel()
	var shown string
	var compressed bytes.Buffer
	for i := 0; ; i++ {
		shown = fmt.Sprintf("row %d", i)
		compressed.Reset()
		w := zlib.NewWriter(&compressed)
		// The padding makes deflate compress rather than store the text, so
		// the shown string cannot be read off the raw bytes.
		utf16 := "\x00" + strings.Join(strings.Split(shown, ""), "\x00")
		_, err := fmt.Fprintf(w, "%sBT 31.19 79.50 Td (%s)Tj ET\n", strings.Repeat("q 0.392 g Q\n", 20), utf16)
		require.NoError(t, err)
		require.NoError(t, w.Close())
		if bytes.HasSuffix(compressed.Bytes(), []byte("\r")) {
			break
		}
	}
	pdf := fmt.Appendf(nil, "<</Filter /FlateDecode /Length %d>>\nstream\n%s\nendstream\n",
		compressed.Len(), compressed.Bytes())

	assert.Equal(t, []string{shown}, testutil.PDFText(t, pdf))
}
