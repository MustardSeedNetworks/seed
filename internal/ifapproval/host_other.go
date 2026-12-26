//go:build !windows && !linux

package ifapproval

import "github.com/MustardSeedNetworks/roots/pkg/ifpolicy"

// codec: only root renames an interface here, and root can edit the approvals
// file itself, so an approval holds the name.
func codec() ifpolicy.Codec[string] { return ifpolicy.Names{} }

func hostAdapters() func() ([]adapter, error) { return nil }
