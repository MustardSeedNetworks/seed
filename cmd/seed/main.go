// Package main is the entry point for Seed by Mustard Seed Networks.
package main

import (
	"fmt"
	"os"

	"github.com/MustardSeedNetworks/roots/pkg/securedir"
)

func main() {
	// Before any command writes: on Windows a file left in the service's data
	// directory by an administrator's own account would stop the service.
	if err := securedir.OwnFilesAsAdministrators(); err != nil {
		fmt.Fprintf(os.Stderr, "seed: set the owner of new files: %v\n", err)
		os.Exit(1)
	}
	Execute()
}
