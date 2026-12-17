package support

import (
	"io"

	"github.com/MustardSeedNetworks/foundation/pkg/supportbundle"
)

// File is one document in a support bundle. A structured document (the
// config) is redacted by its caller first; every file is scrubbed again on
// the way into the archive.
type File struct {
	Name string
	Text string
}

// WriteBundle writes files to w as a gzipped tar through foundation's bundle
// writer, which refuses a name that could escape the directory the bundle is
// unpacked into and passes every file through the redactor after removing
// each of secrets wherever it appears. Secrets shorter than minScrubLen are
// left to the structural redaction: removing "on" or "1" by value would
// rewrite unrelated words.
func WriteBundle(w io.Writer, files []File, secrets []string) error {
	bundle := supportbundle.NewBundle(w, nil)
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
