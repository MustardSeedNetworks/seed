// SPDX-License-Identifier: BUSL-1.1

package ifapproval

import "github.com/MustardSeedNetworks/roots/pkg/ifpolicy"

// linuxNames are approvals by name, for names that can also be part of a file's
// or a unit's name.
type linuxNames struct{ ifpolicy.Names }

func codec() ifpolicy.Codec[string] { return linuxNames{} }

func (linuxNames) Parse(text string) (string, error) { return text, CheckLinuxName(text) }

func hostAdapters() func() ([]adapter, error) { return nil }
