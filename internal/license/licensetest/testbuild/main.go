// SPDX-License-Identifier: BUSL-1.1

// Command testbuild prepares a seed for the package tests that accepts a license
// signed with a throwaway key; scripts/build-license-test.sh builds it. The
// accepted key is swapped in the build overlay it writes, so nothing in the
// shipped source can change which key signs a license.
package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/license"
	"github.com/MustardSeedNetworks/seed/internal/license/licensetest"
)

const (
	dir        = "dist/license-test"
	source     = "internal/license/license.go"
	production = "fnd.NewProductionVerifier(Policy())"
)

func main() {
	if err := prepare(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// prepare writes dir/overlay.json for `go build -overlay` and dir/key, the Pro
// license that build accepts. It runs in the repository's root.
func prepare() error {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return err
	}
	key, err := licensetest.Key(priv, license.TierPro, time.Time{})
	if err != nil {
		return err
	}
	code, err := os.ReadFile(source)
	if err != nil {
		return err
	}
	if bytes.Count(code, []byte(production)) != 1 {
		return errors.New(source + " no longer names the production key once; update " + production + " here")
	}
	code = bytes.Replace(code, []byte(production), fmt.Appendf(nil, "fnd.NewVerifier(%#v, Policy())", []byte(pub)), 1)

	from, err := filepath.Abs(source)
	if err != nil {
		return err
	}
	replacement, err := filepath.Abs(filepath.Join(dir, "license.go"))
	if err != nil {
		return err
	}
	overlay, err := json.Marshal(map[string]map[string]string{"Replace": {from: replacement}})
	if err != nil {
		return err
	}
	for name, content := range map[string][]byte{"license.go": code, "overlay.json": overlay, "key": []byte(key)} {
		if err = os.WriteFile(filepath.Join(dir, name), content, 0o600); err != nil {
			return err
		}
	}
	return nil
}
