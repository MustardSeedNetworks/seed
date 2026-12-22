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
// there was one.
func CleanAddress(p *probe.Probe) (bool, error) {
	param := addressParam(p.Kind)
	address, name := config.CleanAddress(p.Target), config.CleanAddress(p.DisplayName)
	if param == "" || (address == p.Target && name == p.DisplayName) {
		return false, nil
	}
	params, err := decodeParams(*p)
	if err != nil {
		return false, err
	}
	for key, value := range map[string]string{param: address, "name": name} {
		if params[key], err = json.Marshal(value); err != nil {
			return false, fmt.Errorf("marshal %s probe params: %w", p.Kind, err)
		}
	}
	p.Target, p.DisplayName = address, name
	return true, encodeParams(p, params)
}
