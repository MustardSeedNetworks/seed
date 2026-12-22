//go:build windows

package database

import "os"

// giveToOwnerOf does nothing: a file takes its access rules from the directory.
func giveToOwnerOf(*os.File, os.FileInfo) error { return nil }
