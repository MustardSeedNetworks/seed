package ifapproval

import (
	"github.com/MustardSeedNetworks/roots/pkg/ifpolicy"

	"github.com/MustardSeedNetworks/seed/internal/platform/winnet"
)

// codec: adapters are often renamed on Windows, so an approval holds the
// adapter's GUID.
func codec() ifpolicy.Codec[string] { return guidCodec{} }

func hostAdapters() func() ([]adapter, error) {
	return func() ([]adapter, error) {
		found, err := winnet.Adapters()
		adapters := make([]adapter, len(found))
		for i, a := range found {
			adapters[i] = adapter{name: a.Name, guid: a.GUID}
		}
		return adapters, err
	}
}
