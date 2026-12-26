package app

import (
	"errors"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/netif"
)

// InterfaceNames finds a chosen interface again after its adapter was renamed.
// ifapproval.Store is the real one.
type InterfaceNames interface {
	Identify(name string) (guid string, err error)
	NameNow(name, guid string) (string, error)
}

// ErrNoInterface means this computer has no network interface to use.
var ErrNoInterface = errors.New("no network interface found")

// StartInterface makes the chosen interface the current one of mgr, whether or not
// it has a link. While it is missing it waits for it, and then Seed uses the one
// it would pick itself. With nothing chosen it waits for one with an address. It
// writes no settings: what Seed picks is not a choice of the operator's.
func StartInterface(mgr *netif.Manager, cfg *config.InterfaceConfig, names InterfaceNames) error {
	chosen := cfg.Chosen
	for attempt := 0; ; attempt++ {
		name := mgr.FindWithAddress(cfg.Fallbacks)
		if !chosen.Automatic() {
			name = PresentInterface(mgr, chosen, names)
		}
		if name != "" {
			logging.GetLogger().Info("Network interface in use",
				"event", "interface.start", "interface", name, "automatic", chosen.Automatic())
			return mgr.SetCurrentInterface(name)
		}
		if attempt >= cfg.StartupRetries {
			break
		}
		time.Sleep(cfg.StartupRetryWait)
		if err := mgr.RefreshInterfaces(); err != nil {
			logging.GetLogger().Warn("Could not read the network interfaces", "error", err)
		}
	}

	name := mgr.FindFirstAvailable(cfg.Fallbacks)
	if chosen.Automatic() {
		if name == "" {
			return ErrNoInterface
		}
		logging.GetLogger().Warn("No interface has an address; Seed picked one without",
			"event", "interface.start", "interface", name, "automatic", true)
		return mgr.SetCurrentInterface(name)
	}
	logging.GetLogger().Warn("The chosen network interface is not there",
		"event", "interface.chosen_missing", "chosen", chosen.Name, "interface", name)
	if name == "" {
		return nil // mgr has the chosen one's name, and Seed waits for it
	}
	return mgr.SetCurrentInterface(name)
}

// PresentInterface is the name the chosen interface has now, or "" while this
// computer does not have it.
func PresentInterface(mgr *netif.Manager, chosen config.ChosenInterface, names InterfaceNames) string {
	name, err := names.NameNow(chosen.Name, chosen.GUID)
	if err != nil {
		return ""
	}
	if _, err = mgr.GetInterface(name); err != nil {
		return ""
	}
	return name
}
