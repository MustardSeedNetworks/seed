package api

// interface_choice.go is which interface Seed uses: the one an operator chose, one
// it picked itself, or a stand-in while the chosen one is missing (D-SEED-369).

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/roots/pkg/apierr/classify"
	"github.com/MustardSeedNetworks/roots/pkg/atomicfile"
	"github.com/MustardSeedNetworks/roots/pkg/logsafe"

	"github.com/MustardSeedNetworks/seed/internal/app"
	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/i18n"
	"github.com/MustardSeedNetworks/seed/internal/ifapproval"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/netif"
)

const (
	// interfaceReturnPoll is how often Seed looks for a better interface than the one in
	// use, and interfaceReturnAfter how long that must have been there: a loose USB
	// adapter must not move every listener each time it comes and goes.
	interfaceReturnPoll  = 10 * time.Second
	interfaceReturnAfter = 30 * time.Second
)

// interfaceChoice is the state behind the selected interface.
type interfaceChoice struct {
	// mu lets one change of interface run at a time.
	mu    sync.Mutex
	names app.InterfaceNames
	// awaiting is true while Seed waits for the chosen interface to return. It
	// begins only at a start: Seed never leaves a chosen interface while it runs.
	awaiting atomic.Bool
	// since and index are the better interface's presence without a break.
	since time.Time
	index int
	stop  func()
}

// initInterfaceChoice compares the interface the start picked with the chosen one.
func (s *Server) initInterfaceChoice(cfg *config.Config) {
	s.choice.names = s.interfaces
	if chosen := cfg.Interface.Chosen; s.netMgr != nil && !chosen.Automatic() {
		present := app.PresentInterface(s.netMgr, chosen, s.choice.names)
		s.choice.awaiting.Store(present == "" || present != s.currentInterface())
	}
}

func (s *Server) chosenInterface() config.ChosenInterface {
	s.config.RLock()
	defer s.config.RUnlock()
	return s.config.Interface.Chosen
}

// describeChoice says in resp whether Seed picks the interface itself, and which
// one it waits for.
func (s *Server) describeChoice(resp *InterfaceSelectionResponse, loc *i18n.Localizer) {
	chosen := s.chosenInterface()
	resp.Automatic = chosen.Automatic()
	if !s.choice.awaiting.Load() {
		return
	}
	resp.Awaited = chosen.Name
	key := "errors.network.interfaceAwaited.missing"
	switch {
	case app.PresentInterface(s.netMgr, chosen, s.choice.names) != "":
		key = "errors.network.interfaceAwaited.back"
	case resp.Interface == chosen.Name:
		key = "errors.network.interfaceAwaited.nothingElse"
	}
	resp.AwaitedMessage = loc.TWithData(key, map[string]any{"chosen": chosen.Name, "interface": resp.Interface})
}

// handlePutInterface selects an interface, or lets Seed pick one. The choice is
// saved first: one that the next start would forget is not made.
func (s *Server) handlePutInterface(
	w http.ResponseWriter,
	r *http.Request,
	logger *slog.Logger,
	localizer *i18n.Localizer,
) {
	var req SetInterfaceRequest
	if !decodeJSONStrictLocalized(w, r, &req, MaxBodySizeJSON, logger, localizer) {
		return
	}
	if req.Automatic == (req.Interface != "") {
		writeErr(w, r, localErr(r, apierr.InvalidInput, "errors.network.interfaceOrAutomatic",
			"errors.network.interfaceOrAutomaticHint").WithField("interface"))
		return
	}

	s.choice.mu.Lock()
	defer s.choice.mu.Unlock()
	before := s.interfaceSelection(r)

	ifaceInfo, chosen, refusal := s.resolveChoice(r, req)
	if refusal != nil {
		writeErr(w, r, refusal)
		return
	}
	name := ifaceInfo.Name
	previous := s.chosenInterface()
	if err := s.saveChosenInterface(chosen); err != nil {
		writeErr(w, r, osErr(r, err, "errors.settings.saveFailed"))
		return
	}
	if err := s.pointAt(name); err != nil { // it vanished since resolveChoice
		if saveErr := s.saveChosenInterface(previous); saveErr != nil {
			err = errors.Join(err, saveErr)
		}
		writeErr(w, r, localErr(r, apierr.InterfaceNotFound, "errors.network.interfaceNotFound",
			"errors.network.interfaceNotFoundHint").WithField("interface").WithCause(err))
		return
	}
	s.choice.awaiting.Store(false)

	// A down interface may still be selected (the operator may be about to
	// plug it in), but the response says what that means.
	var warning, warningHint string
	if !ifaceInfo.Up {
		warning = localizer.TWithData("errors.network.interfaceDown", map[string]any{"interface": name})
		warningHint = localizer.T("errors.network.interfaceDownHint")
	}
	if notMoved, hint := s.moveListeners(r.Context(), localizer, name); notMoved != "" {
		warning, warningHint = notMoved, hint
	}

	recordSettingsAudit(s, r, auditInterfaceUpdated, "interface", before, s.interfaceSelection(r))

	apierr.WriteJSON(w, r, logger, http.StatusOK, SetInterfaceResponse{
		Status:      "ok",
		Interface:   name,
		IsWireless:  s.wifiManager() != nil && s.wifiManager().IsWireless(),
		Type:        string(ifaceInfo.Type),
		Warning:     warning,
		WarningHint: warningHint,
	})
}

// resolveChoice is the interface req asks for and what to remember of it.
func (s *Server) resolveChoice(
	r *http.Request, req SetInterfaceRequest,
) (*netif.InterfaceInfo, config.ChosenInterface, *apierr.Error) {
	mgr := s.netManager()
	none := config.ChosenInterface{}
	name := req.Interface
	if req.Automatic {
		if err := mgr.RefreshInterfaces(); err != nil {
			return nil, none, osErr(r, err, "errors.network.refreshFailed")
		}
		name = mgr.FindFirstAvailable(s.fallbacks(), app.Approved(s.choice.names))
	}
	info, err := mgr.GetInterface(name)
	if err != nil {
		return nil, none, localErr(r, apierr.InterfaceNotFound, "errors.network.interfaceNotFound",
			"errors.network.interfaceNotFoundHint").WithField("interface").WithCause(err)
	}
	if req.Automatic {
		return info, none, nil
	}
	guid, refusal := s.identifyAdapter(r, name)
	if refusal != nil {
		return nil, none, refusal
	}
	return info, config.ChosenInterface{Name: name, GUID: guid}, nil
}

// identifyAdapter is the GUID to remember name's adapter by, empty where a name lasts.
func (s *Server) identifyAdapter(r *http.Request, name string) (string, *apierr.Error) {
	guid, err := s.choice.names.Identify(name)
	switch {
	case err == nil:
		return guid, nil
	case errors.Is(err, ifapproval.ErrSameName):
		loc := i18n.FromRequest(r)
		message := loc.TWithData("errors.interfaceApproval.sameName", map[string]any{"interface": name})
		return "", apierr.Wrap(err, apierr.Precondition, message,
			loc.T("errors.network.interfaceSameNameHint")).WithField("interface")
	default:
		return "", localErr(r, apierr.InvalidInput, "errors.network.interfaceNoIdentity",
			"errors.interfaceApproval.noGUIDHint").WithField("interface").WithCause(err)
	}
}

func (s *Server) saveChosenInterface(chosen config.ChosenInterface) error {
	s.config.Lock()
	previous := s.config.Interface.Chosen
	s.config.Interface.Chosen = chosen
	s.config.Unlock()
	err := s.config.Save(s.configPath)
	if err != nil {
		s.config.Lock()
		s.config.Interface.Chosen = previous
		s.config.Unlock()
	}
	return err
}

// pointAt makes name the current interface, for all that asks only when it
// measures. It is quick: a run may be waiting for it.
func (s *Server) pointAt(name string) error {
	if err := s.netMgr.SetCurrentInterface(name); err != nil {
		return err
	}
	if m := s.wifiManager(); m != nil {
		m.SetInterface(name)
	}
	if m := s.linkMonitor(); m != nil {
		m.SetInterface(name)
	}
	// Without the next two the Network page keeps the gateway and the resolvers
	// of whichever interface carries the default route (#2690).
	if t := s.gatewayTester(); t != nil {
		t.SetInterface(name)
	}
	if t := s.dnsTester(); t != nil {
		t.SetInterface(name)
	}
	if m := s.vlanManager(); m != nil {
		m.SetInterface(name)
	}
	if t := s.cableTester(); t != nil {
		t.SetInterface(name)
	}
	return nil
}

// moveListeners moves what sends or captures by itself to name, after pointAt.
// Nothing stays on the interface before, and it starts on the new one only if an
// administrator approved it. When discovery cannot follow it returns a warning and
// its hint. The caller holds s.choice.mu.
func (s *Server) moveListeners(ctx context.Context, loc *i18n.Localizer, name string) (string, string) {
	s.reconcileLinkMonitors()
	s.moveRogueDetector(name)
	if monitor := s.dhcpMonitor(); monitor != nil {
		monitor.Stop()
		_ = monitor.SetInterface(name) // starts nothing while stopped
		s.startDHCPMonitor()
	}
	var warning, hint string
	if s.discoveryService() != nil {
		warning, hint = s.moveDiscovery(ctx, loc, name)
	}
	s.recordInterfaceInUse()
	return warning, hint
}

// moveRogueDetector points the rogue DHCP detector at the selected interface and
// starts it there if it is turned on and the interface is approved. On one that is
// not, it watches nothing.
func (s *Server) moveRogueDetector(iface string) {
	detector := s.rogueDetector()
	if detector == nil {
		return
	}
	if detector.IsRunning() && s.interfaceGate(actionRogueDHCP)(iface) != nil {
		if err := detector.Stop(); err != nil {
			logging.GetLogger().Warn("Rogue DHCP detector failed to stop", "error", err)
		}
	}
	if err := detector.SetInterface(iface); err != nil {
		logging.GetLogger().Warn("Rogue DHCP detector could not move to the selected interface",
			"interface", logsafe.String(iface), "error", logsafe.Err(err))
		return
	}
	s.syncRogueDetector()
}

// moveDiscovery points discovery at the selected interface and returns a
// warning and its hint when it does not run there, or two empty strings. The
// selection stands either way: on an interface no administrator approved
// discovery stops, and the operator is told why.
func (s *Server) moveDiscovery(ctx context.Context, loc *i18n.Localizer, iface string) (string, string) {
	refusal := s.interfaceRefusal(loc, iface, actionDiscovery)
	if refusal != nil {
		s.discoveryService().Stop()
	}
	err := s.discoveryService().SetInterface(iface)
	if refusal != nil {
		return refusal.Message, refusal.Hint
	}
	if err == nil {
		if !s.discoveryService().IsRunning() {
			s.startDiscoveryService()
		}
		return "", ""
	}
	// Without its captures it still sweeps the new interface; one that vanished
	// meanwhile leaves it on the old one.
	if s.discoveryService().DeviceDiscovery().GetInterfaceName() != iface {
		s.discoveryService().Stop()
	}
	logging.FromContext(ctx).WarnContext(ctx, "Discovery could not move to the selected interface",
		"event", "network.interface.discovery_failed",
		"interface", logsafe.String(iface), "error", logsafe.Err(err))
	warning := loc.TWithData("errors.network.discoveryNotMoved", map[string]any{"interface": iface})
	hint := loc.T("errors.network.discoveryNotMovedHint")
	if e := classify.Cause(err); e != nil {
		warning += " " + e.Message
		hint = e.Hint
	}
	return warning, hint
}

// startInterfaceReturn notes the interface in use and looks for a better one until the
// server stops.
func (s *Server) startInterfaceReturn() {
	s.choice.mu.Lock()
	defer s.choice.mu.Unlock()
	s.recordInterfaceInUse()
	if s.netMgr == nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	s.choice.stop = func() {
		cancel()
		<-done
	}
	go func() {
		defer close(done)
		ticker := time.NewTicker(interfaceReturnPoll)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				s.takeBetterInterface(ctx, now)
			}
		}
	}()
}

// betterInterface is the one Seed should use in place of the current one, or "": the
// chosen one that is back, or an approved one if Seed picked the current one itself and
// may not scan on it.
func (s *Server) betterInterface(ctx context.Context) string {
	chosen, approved := s.chosenInterface(), app.Approved(s.choice.names)
	awaiting := s.choice.awaiting.Load()
	if !awaiting && (!chosen.Automatic() || approved(s.currentInterface())) {
		return ""
	}
	if err := s.netMgr.RefreshInterfaces(); err != nil {
		logging.GetLogger().WarnContext(ctx, "Could not read the network interfaces", "error", err)
		return ""
	}
	if awaiting {
		return app.PresentInterface(s.netMgr, chosen, s.choice.names)
	}
	if name := s.netMgr.FindWithAddress(s.fallbacks(), approved); approved(name) {
		return name
	}
	return ""
}

func (s *Server) fallbacks() []string {
	s.config.RLock()
	defer s.config.RUnlock()
	return slices.Clone(s.config.Interface.Fallbacks)
}

// takeBetterInterface changes to the better interface once it has been there for
// interfaceReturnAfter and nothing runs that the change would spoil.
func (s *Server) takeBetterInterface(ctx context.Context, now time.Time) {
	s.choice.mu.Lock()
	defer s.choice.mu.Unlock()
	name := s.betterInterface(ctx)
	if name == "" {
		s.choice.since = time.Time{}
		return
	}
	// An adapter that was unplugged between two looks has another index.
	index := 0
	if iface, err := net.InterfaceByName(name); err == nil {
		index = iface.Index
	}
	if s.choice.since.IsZero() || index != s.choice.index {
		s.choice.since, s.choice.index = now, index
	}
	if now.Sub(s.choice.since) < interfaceReturnAfter || s.addressOnTrial() {
		return
	}
	instead := s.currentInterface()
	changed := false
	// A run that starts meanwhile waits, so only what is quick happens here.
	s.updates.runs.whileIdle(func() {
		if d := s.deviceDiscovery(); d != nil && d.GetStatus().Scanning {
			return
		}
		if err := s.pointAt(name); err != nil {
			logging.GetLogger().WarnContext(ctx, "The better network interface went away again", "error", err)
			return
		}
		changed = true
	})
	if !changed {
		return
	}
	message, event := "An approved network interface has an address now and is in use", "interface.approved_taken"
	if s.choice.awaiting.Swap(false) {
		message, event = "The chosen network interface is back and in use", "interface.returned"
	}
	// Discovery's captures may have failed to open while the interface was
	// missing, and only a start opens them again.
	if d := s.discoveryService(); d != nil {
		d.Stop()
	}
	warning, _ := s.moveListeners(ctx, i18n.NewLocalizer(i18n.DefaultLanguage), name)
	logging.GetLogger().InfoContext(ctx, message,
		"event", event, "interface", name, "instead_of", instead, "warning", warning)
}

// addressOnTrial reports whether the current interface has an address nobody has
// kept yet. Only the selected interface's address can be kept.
func (s *Server) addressOnTrial() bool {
	if s.networkIP == nil {
		return false
	}
	settings, err := s.networkIP.Settings(s.currentInterface())
	return err == nil && settings.Seeds != nil && settings.Seeds.OnTrial
}

// InterfaceInUseFile is the file beside the database that says which interface
// Seed used last, for the support bundle. Seed itself never reads it.
const InterfaceInUseFile = "interface-in-use.json"

// interfaceInUse is the content of InterfaceInUseFile.
type interfaceInUse struct {
	At        time.Time `json:"at"`
	Interface string    `json:"interface"`
	Automatic bool      `json:"automatic"`
	Chosen    string    `json:"chosen,omitempty"`
	Waiting   bool      `json:"waitingForChosen"`
}

const interfaceInUseMode = 0o600

func (s *Server) recordInterfaceInUse() {
	if s.updates == nil {
		return
	}
	chosen := s.chosenInterface()
	data, err := json.MarshalIndent(interfaceInUse{
		At: time.Now().UTC(), Interface: s.currentInterface(),
		Automatic: chosen.Automatic(), Chosen: chosen.Name, Waiting: s.choice.awaiting.Load(),
	}, "", "  ")
	if err == nil {
		err = atomicfile.WriteFile(filepath.Join(s.updates.dir, InterfaceInUseFile), data, interfaceInUseMode)
	}
	if err != nil {
		logging.GetLogger().Warn("Could not note the interface in use for the support bundle", "error", err)
	}
}
