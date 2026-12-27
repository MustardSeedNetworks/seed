//go:build windows

package fsutil

import "os"

// GiveToOwnerOf does nothing: a file takes its access rules from the directory.
func GiveToOwnerOf(*os.File, os.FileInfo) error { return nil }
