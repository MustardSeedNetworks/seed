package checkers

import (
	"errors"
	"net/http"

	"github.com/MustardSeedNetworks/seed/internal/outbound"
)

// errAddress is what a check says of an address it cannot use. It leaves the
// address out: errors are kept and shown longer than settings.
var errAddress = errors.New("the address is not valid")

// checkAddress passes on the request made for a check, unless its address cannot
// be used.
func checkAddress(req *http.Request, err error) (*http.Request, error) {
	if err != nil {
		return nil, errAddress
	}
	if scheme := req.URL.Scheme; (scheme != "http" && scheme != "https") || req.URL.Hostname() == "" {
		return nil, errAddress
	}
	return req, nil
}

// requestError is [outbound.RequestError] for a check.
func requestError(err error) string { return outbound.RequestError(err, errRedirects) }
