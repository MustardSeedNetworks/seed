package support

import (
	"io"
	"regexp"

	"github.com/MustardSeedNetworks/roots/pkg/redact"
	"github.com/MustardSeedNetworks/roots/pkg/supportbundle"

	"github.com/MustardSeedNetworks/seed/internal/identity/tokenshape"
)

// minScrubLen is the shortest secret value scrubbed from free text by value.
// Shorter values ("on", "1") would rewrite unrelated log words; they are still
// removed from the structured config by key.
const minScrubLen = 4

// File is one document in a support bundle. A structured document (the
// config) is redacted by its caller first; every file is scrubbed again on
// the way into the archive.
type File struct {
	Name string
	Text string
}

// WriteBundle writes files to w as a gzipped tar through roots' bundle
// writer, which refuses a name that could escape the directory the bundle is
// unpacked into and passes every file through the redactor after removing
// each of secrets, and every API token, wherever it appears. Secrets shorter
// than minScrubLen are left to the structural redaction: removing "on" or "1"
// by value would rewrite unrelated words.
func WriteBundle(w io.Writer, files []File, secrets []string) error {
	bundle := supportbundle.NewBundle(w, redact.New(redact.Options{Shapes: []*regexp.Regexp{tokenshape.Shape}}))
	for _, file := range files {
		if err := bundle.Add(file.Name, file.Text); err != nil {
			return err
		}
	}
	for _, secret := range secrets {
		if len(secret) >= minScrubLen {
			bundle.Secrets(secret)
		}
	}
	return bundle.Close()
}
