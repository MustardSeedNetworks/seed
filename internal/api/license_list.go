package api

import (
	"errors"
	"io/fs"
)

// licenseListFile names the software by others that is built into Seed, with its
// licenses. A release writes it beside the page, and scripts/built-in-software.toml
// says how; a build by hand has none.
const licenseListFile = "licenses.txt"

// ErrNoLicenseList is what [LicenseList] returns in a build without the list.
var ErrNoLicenseList = errors.New(
	"this build of Seed was made without its list of licenses; every release from the download page has it",
)

// LicenseList is the list as text.
func LicenseList() ([]byte, error) {
	ui, err := getUIFS()
	if err != nil {
		return nil, err
	}
	return licenseList(ui)
}

func licenseList(ui fs.FS) ([]byte, error) {
	list, err := fs.ReadFile(ui, licenseListFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNoLicenseList
	}
	return list, err
}
