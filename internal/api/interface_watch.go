package api

// interface_watch.go watches the link of interfaces beside the one in use
// (D-SEED-377). It only reads their state from the system, so they need no approval.

import (
	"net/http"
	"slices"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/license"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/netif"
)

// watchReview is how often Seed looks whether a license that ended, or an adapter with
// a new name, changes what is watched.
const watchReview = 10 * time.Second

// SetMonitoredInterfacesRequest is the PUT /api/v1/interfaces/monitored body: the
// whole list, in the order in which a license that allows fewer keeps them.
type SetMonitoredInterfacesRequest struct {
	Interfaces []string `json:"interfaces" validate:"required"`
}

// MonitoredInterfacesResponse is the GET and PUT /api/v1/interfaces/monitored answer.
type MonitoredInterfacesResponse struct {
	Interfaces []MonitoredInterface `json:"interfaces"`
}

// MonitoredInterface is an interface on the list and what Seed saw of its link.
type MonitoredInterface struct {
	Name     string `json:"name"`
	Wireless bool   `json:"wireless"`
	// Present is false while this computer does not have the interface.
	Present bool `json:"present"`
	InUse   bool `json:"inUse"`
	// NeedsLicense is true when Seed does not watch it because the license allows
	// fewer. The four fields after it are absent then.
	NeedsLicense bool   `json:"needsLicense"`
	State        string `json:"state,omitempty" jsonschema:"enum=up,enum=down,enum=unknown"`
	// Since is when Seed first saw the state, not when the state began: that can be
	// before CountedSince.
	Since time.Time `json:"since,omitzero"`
	// Changes are those since CountedSince. The count is in memory only.
	Changes      int       `json:"changes,omitempty"`
	CountedSince time.Time `json:"countedSince,omitzero"`
}

// watchedInterface is an interface on the list with what counts now.
type watchedInterface struct {
	config.MonitoredInterface

	inUse   bool
	allowed bool
}

// watchList is what the license allows of list. Without `multi_interface` that is one
// Ethernet and one Wi-Fi interface: the one in use, and the first ones on the list.
func (s *Server) watchList(list []config.MonitoredInterface) []watchedInterface {
	current := s.currentInterface()
	unlimited := s.hasFeature("multi_interface")
	out := make([]watchedInterface, len(list))
	taken := map[bool]bool{}
	if current != "" {
		taken[s.isWireless(current)] = true
	}
	for i, entry := range list {
		if s.choice.names != nil {
			if name, err := s.choice.names.NameNow(entry.Name, entry.GUID); err == nil {
				entry.Name = name
			}
		}
		inUse := entry.Name == current
		out[i] = watchedInterface{
			MonitoredInterface: entry,
			inUse:              inUse,
			allowed:            inUse || unlimited || !taken[entry.Wireless],
		}
		taken[entry.Wireless] = true
	}
	return out
}

func (s *Server) isWireless(name string) bool {
	info, err := s.netMgr.GetInterface(name)
	return err == nil && info.Type == netif.InterfaceTypeWiFi
}

func (s *Server) monitoredInterfaces() []config.MonitoredInterface {
	s.config.RLock()
	defer s.config.RUnlock()
	return slices.Clone(s.config.Interface.Monitored)
}

// reconcileLinkMonitors watches what the list and the license say. The interface in
// use has a monitor of its own. The caller holds s.choice.mu, but for the start.
func (s *Server) reconcileLinkMonitors() {
	if s.linkMonPool == nil {
		return
	}
	var names []string
	for _, w := range s.watchList(s.monitoredInterfaces()) {
		if w.allowed && !w.inUse {
			names = append(names, w.Name)
		}
	}
	s.linkMonPool.Reconcile(names)
}

// startInterfaceWatch watches the listed interfaces until the server stops.
func (s *Server) startInterfaceWatch() {
	review := func() {
		s.choice.mu.Lock()
		defer s.choice.mu.Unlock()
		s.reconcileLinkMonitors()
	}
	review()
	if err := s.linkMonPool.Start(); err != nil {
		logging.GetLogger().Warn("Not every listed interface can be watched", "error", err)
	} else if names := s.linkMonPool.Interfaces(); len(names) > 0 {
		logging.GetLogger().Info("Watching the listed interfaces", "interfaces", names)
	}
	stop, done := make(chan struct{}), make(chan struct{})
	s.stopInterfaceWatch = func() {
		close(stop)
		<-done
		s.linkMonPool.Stop()
	}
	go func() {
		defer close(done)
		ticker := time.NewTicker(watchReview)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				review()
			}
		}
	}()
}

// onWatchedLinkChange tells the log and the page about an interface that is not in
// use. No test runs on it, so nothing is scanned again.
func (s *Server) onWatchedLinkChange(event netif.LinkEvent) {
	logging.GetLogger().Info("Link state change", "interface", event.Interface, "state", event.State, "in_use", false)
	s.broadcastLinkState(event)
}

func (s *Server) describeMonitored(list []config.MonitoredInterface) MonitoredInterfacesResponse {
	resp := MonitoredInterfacesResponse{Interfaces: make([]MonitoredInterface, len(list))}
	for i, w := range s.watchList(list) {
		_, err := s.netMgr.GetInterface(w.Name)
		out := MonitoredInterface{
			Name: w.Name, Wireless: w.Wireless, Present: err == nil, InUse: w.inUse, NeedsLicense: !w.allowed,
		}
		monitor := s.linkMonPool.Monitor(w.Name)
		if w.inUse {
			monitor = s.linkMonitor()
		}
		if w.allowed && monitor != nil {
			seen := monitor.Watch()
			out.State, out.Since = seen.State.String(), seen.Since
			out.Changes, out.CountedSince = seen.Changes, seen.CountedSince
		}
		resp.Interfaces[i] = out
	}
	return resp
}

// handleMonitoredInterfaces serves GET and PUT /api/v1/interfaces/monitored.
func (s *Server) handleMonitoredInterfaces(w http.ResponseWriter, r *http.Request) {
	logger := logging.FromContext(r.Context())
	if s.netManager() == nil || s.linkMonPool == nil {
		writeErr(w, r, localErr(r, apierr.Unavailable,
			"errors.network.managerUnavailable", "errors.service.notAvailableHint"))
		return
	}
	var req SetMonitoredInterfacesRequest
	if r.Method == http.MethodPut &&
		!decodeJSONStrictLocalized(w, r, &req, MaxBodySizeJSON, logger, i18n.FromRequest(r)) {
		return
	}
	if r.Method == http.MethodPut && req.Interfaces == nil { // an empty list is one
		writeErr(w, r, localErr(r, apierr.InvalidInput,
			invalidRequestBodyKey, "errors.api.invalidRequestBodyHint").WithField("interfaces"))
		return
	}
	if err := s.netMgr.RefreshInterfaces(); err != nil {
		writeErr(w, r, osErr(r, err, "errors.network.refreshFailed"))
		return
	}
	s.choice.mu.Lock()
	defer s.choice.mu.Unlock()
	if r.Method == http.MethodPut {
		if refusal := s.setMonitored(r, req.Interfaces); refusal != nil {
			writeErr(w, r, refusal)
			return
		}
	}
	apierr.WriteJSON(w, r, logger, http.StatusOK, s.describeMonitored(s.monitoredInterfaces()))
}

// setMonitored makes names the list, saves it and watches it at once.
func (s *Server) setMonitored(r *http.Request, names []string) *apierr.Error {
	before := s.monitoredInterfaces()
	known := s.watchList(before)
	list := make([]config.MonitoredInterface, 0, len(names))
	for _, name := range names {
		if slices.ContainsFunc(list, func(e config.MonitoredInterface) bool { return e.Name == name }) {
			continue
		}
		// One that is on the list may be unplugged now.
		if i := slices.IndexFunc(known, func(w watchedInterface) bool { return w.Name == name }); i >= 0 {
			list = append(list, known[i].MonitoredInterface)
			continue
		}
		entry, refusal := s.identifyMonitored(r, name)
		if refusal != nil {
			return refusal
		}
		list = append(list, entry)
	}
	for _, w := range s.watchList(list) {
		// After a downgrade the list may be longer than allowed. It can still get
		// shorter, so only one that is new is refused.
		added := !slices.ContainsFunc(known, func(k watchedInterface) bool { return k.Name == w.Name })
		if added && !w.allowed {
			return apierr.New(apierr.Precondition, i18n.FromRequest(r).T("errors.network.monitoredNeedsPro"),
				s.upgradeHint(r, license.TierPro)).WithField("interfaces")
		}
	}

	s.setMonitoredConfig(list)
	if err := s.config.Save(s.configPath); err != nil {
		s.setMonitoredConfig(before)
		return osErr(r, err, "errors.settings.saveFailed")
	}
	s.reconcileLinkMonitors()
	recordSettingsAudit(s, r, auditMonitoredUpdated, "interfaces-monitored",
		SetMonitoredInterfacesRequest{Interfaces: monitoredNames(before)},
		SetMonitoredInterfacesRequest{Interfaces: monitoredNames(list)})
	return nil
}

func (s *Server) setMonitoredConfig(list []config.MonitoredInterface) {
	s.config.Lock()
	defer s.config.Unlock()
	s.config.Interface.Monitored = list
}

// identifyMonitored is what to remember of an interface that is new on the list.
func (s *Server) identifyMonitored(r *http.Request, name string) (config.MonitoredInterface, *apierr.Error) {
	var none config.MonitoredInterface
	info, err := s.netMgr.GetInterface(name)
	if err != nil {
		return none, localErr(r, apierr.InterfaceNotFound, "errors.network.interfaceNotFound",
			"errors.network.interfaceNotFoundHint").WithField("interfaces").WithCause(err)
	}
	if kindFor(info, s.currentInterface()) == kindNone {
		return none, apierr.New(apierr.InvalidInput,
			i18n.FromRequest(r).TWithData("errors.network.monitoredKind", map[string]any{"interface": name}),
			i18n.FromRequest(r).T("errors.network.monitoredKindHint")).WithField("interfaces")
	}
	guid, refusal := s.identifyAdapter(r, name)
	if refusal != nil {
		return none, refusal.WithField("interfaces")
	}
	return config.MonitoredInterface{Name: name, GUID: guid, Wireless: info.Type == netif.InterfaceTypeWiFi}, nil
}

func monitoredNames(list []config.MonitoredInterface) []string {
	names := make([]string, len(list))
	for i, entry := range list {
		names[i] = entry.Name
	}
	return names
}
