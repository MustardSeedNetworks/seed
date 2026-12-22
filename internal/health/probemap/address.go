package probemap

import (
	"encoding/json"
	"fmt"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/probe"
)

// addressParam names the param that holds the address of each kind that takes a
// whole address rather than a host.
func addressParam(kind string) string {
	return map[string]string{
		probe.KindHTTP:  "url",
		probe.KindFHIR:  "base_url",
		probe.KindLTI:   "launch_url",
		probe.KindRTSP:  "url",
		probe.KindOPCUA: "endpoint_url",
	}[kind]
}

// signsIn reports whether checks of kind send credentials.
func signsIn(kind string) bool {
	return kind == probe.KindHTTP || kind == probe.KindFHIR || kind == probe.KindLTI
}

// CleanAddress takes the user name and password out of p's address, and out of
// its name, which is the address for a check nobody named. It reports whether
// there was one. Params that cannot be read may hold it too, so then only the
// address and the name are kept.
func CleanAddress(p *probe.Probe) (bool, error) {
	param := addressParam(p.Kind)
	if param == "" {
		return false, nil
	}
	address := config.CleanAddress(p.Target)
	name := config.CleanText(p.DisplayName)
	if p.DisplayName == p.Target {
		name = address
	}
	params, err := decodeParams(*p)
	if err != nil {
		params = map[string]json.RawMessage{}
	}
	var shownAddress, shownName string
	_ = json.Unmarshal(params[param], &shownAddress)
	_ = json.Unmarshal(params["name"], &shownName)
	if address == p.Target && name == p.DisplayName &&
		config.CleanAddress(shownAddress) == shownAddress && config.CleanText(shownName) == shownName {
		return false, nil
	}
	for key, value := range map[string]string{param: address, "name": name} {
		if params[key], err = json.Marshal(value); err != nil {
			return false, fmt.Errorf("marshal %s probe params: %w", p.Kind, err)
		}
	}
	p.Target, p.DisplayName = address, name
	return true, encodeParams(p, params)
}
