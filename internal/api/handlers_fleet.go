package api

import (
	"net/http"

	"github.com/MustardSeedNetworks/roots/pkg/fleet"
	"github.com/MustardSeedNetworks/roots/pkg/httpserver/route"
)

// FleetSiblingsResponse is GET /api/v1/fleet/siblings, the body roots' fleet
// handler writes.
type FleetSiblingsResponse struct {
	Siblings []fleet.Instance `json:"siblings"`
}

// fleetRoutes registers the sibling lookup behind the rail's app switcher.
// It is a read for any signed-in role: it names only products running on
// this host, and each probe is bound to the request's own hostname.
func (s *Server) fleetRoutes() []route.Route {
	return []route.Route{
		{Path: fleet.SiblingsPath, Handler: s.fleet.Handler().ServeHTTP, Methods: []string{http.MethodGet}, Auth: true},
	}
}
