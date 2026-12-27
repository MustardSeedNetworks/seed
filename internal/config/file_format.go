package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/fileformat"

	"github.com/MustardSeedNetworks/seed/internal/fsutil"
)

// fileFormat is how this Seed numbers the settings file and its copies. The file is
// outside the data directory, so going back to an earlier version leaves it as the
// later one wrote it. A later file that names this format, or an earlier one, in its
// readable_from is read without the settings this version does not know.
func fileFormat() fileformat.Format {
	return fileformat.Format{
		Product: "Seed", Field: "version", Number: ConfigVersion, Reads: MinSupportedVersion,
	}
}

// errNoNumber is a file that somebody wrote by hand: Seed itself always writes the number.
var errNoNumber = fmt.Errorf(`%w: it does not say which format it has. Add the line "version": %d, after its first {`,
	fileformat.ErrUnreadable, ConfigVersion)

// Unusable reports whether err says that this version cannot use the settings file
// itself: a later version wrote it, or it cannot be read.
func Unusable(err error) bool {
	return errors.Is(err, fileformat.ErrNewer) || errors.Is(err, fileformat.ErrUnreadable)
}

// decode reads a settings file or a copy of one into cfg, and returns the settings in it
// that this version no longer has. The number comes first: a file that this version must
// not read is neither converted nor decoded.
func decode(data []byte, cfg *Config) ([]removedKey, error) {
	if err := checkNumber(data); err != nil {
		return nil, err
	}
	var dropped []removedKey
	var err error
	if OfLaterVersion(data) {
		err = json.Unmarshal(data, (*configJSON)(cfg))
	} else {
		dropped, err = decodeAndMigrate(data, cfg)
	}
	if err != nil {
		return nil, fmt.Errorf("%w: %w", fileformat.ErrUnreadable, err)
	}
	cfg.Version = ConfigVersion
	return dropped, nil
}

func checkNumber(data []byte) error {
	var fields map[string]json.RawMessage
	err := fileFormat().Decode(data, &fields)
	if err == nil || json.Unmarshal(data, &fields) != nil || fields == nil {
		return err
	}
	if _, ok := fields["version"]; !ok {
		return errNoNumber
	}
	return err
}

func numberOf(data []byte) int {
	var file struct {
		Version int `json:"version"`
	}
	if json.Unmarshal(data, &file) != nil {
		return 0
	}
	return file.Version
}

// OfLaterVersion reports whether a later Seed wrote the settings file in data, so that
// it can hold a secret under a name that this version does not know.
func OfLaterVersion(data []byte) bool {
	return numberOf(data) > ConfigVersion
}

// MayReplace refuses to save over a settings file that this version cannot use.
// [SetAside] moves such a file out of the way, when somebody asked for that. It is a check
// before a write: the command line must not save while Seed runs.
func MayReplace(path string) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err == nil {
		_, err = decode(data, &Config{})
	}
	if err != nil {
		return fmt.Errorf("the settings file was not replaced: %w", err)
	}
	return nil
}

// SetAsideFiles lists the files that [SetAside] made of the settings file at path, the
// newest first.
func SetAsideFiles(path string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Dir(path))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("list the settings files that were set aside: %w", err)
	}
	var files []string
	for _, entry := range entries {
		if entry.Type().IsRegular() && strings.HasPrefix(entry.Name(), filepath.Base(path)+fileformat.UnreadMark) {
			files = append(files, filepath.Join(filepath.Dir(path), entry.Name()))
		}
	}
	slices.Reverse(files) // the name holds the time, and the list came sorted by name
	return files, nil
}

// SetAside renames the settings file at path to a free name beside it, and returns the
// new path.
func SetAside(path string) (string, error) {
	root, name, err := fsutil.RootAt(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()
	aside, err := fileformat.SetAside(root, name)
	if err != nil {
		return "", err
	}
	return filepath.Join(root.Name(), aside), nil
}

// advice is what to do about a settings file that [Unusable] names.
func advice(err error) string {
	if errors.Is(err, errNoNumber) {
		return "Then start Seed again"
	}
	if errors.Is(err, fileformat.ErrNewer) {
		return "Install the later version again, or run 'seed reset-config' to start with the default settings: " +
			"it keeps this file beside the new one"
	}
	return "Correct the file, or run 'seed reset-config' to start with the default settings: " +
		"it keeps this file beside the new one"
}
