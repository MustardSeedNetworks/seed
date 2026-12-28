package app

import (
	"errors"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/config"
	"github.com/MustardSeedNetworks/seed/internal/ifapproval"
	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/netif"
)

// InterfaceNames finds a chosen interface again after its adapter was renamed, and knows
// which ones an administrator approved.
// ifapproval.Store is the real one.
type InterfaceNames interface {
	Identify(name string) (guid string, err error)
	NameNow(name, guid string) (string, error)
	IsApproved(name string) (bool, error)
}

// ErrNoInterface means this computer has no network interface to use.
var ErrNoInterface = errors.New("no network interface found")

// StartInterface makes the chosen interface the current one of mgr, whether or not
// it has a link. While it is missing it waits for it, and then Seed uses the one
// it would pick itself. With nothing chosen it waits for one with an address. It
// writes no settings: what Seed picks is not a choice of the operator's.
func StartInterface(mgr *netif.Manager, cfg *config.InterfaceConfig, names InterfaceNames) error {
	chosen, approved := cfg.Chosen, Approved(names)
	for attempt := 0; ; attempt++ {
		name := mgr.FindWithAddress(cfg.Fallbacks, approved)
		if !chosen.Automatic() {
			name = PresentInterface(mgr, chosen, names)
		}
		if name != "" {
			logging.GetLogger().Info("Network interface in use",
				"event", "interface.start", "interface", name, "automatic", chosen.Automatic())
			return use(mgr, name, names)
		}
		if attempt >= cfg.StartupRetries {
			break
		}
		time.Sleep(cfg.StartupRetryWait)
		if err := mgr.RefreshInterfaces(); err != nil {
			logging.GetLogger().Warn("Could not read the network interfaces", "error", err)
		}
	}

	name := mgr.FindFirstAvailable(cfg.Fallbacks, approved)
	if chosen.Automatic() {
		if name == "" {
			return ErrNoInterface
		}
		logging.GetLogger().Warn("No interface has an address; Seed picked one without",
			"event", "interface.start", "interface", name, "automatic", true)
		return use(mgr, name, names)
	}
	logging.GetLogger().Warn("The chosen network interface is not there",
		"event", "interface.chosen_missing", "chosen", chosen.Name, "interface", name)
	if name == "" {
		return nil // mgr has the chosen one's name, and Seed waits for it
	}
	return use(mgr, name, names)
}

// Approved asks names. While the approvals cannot be read, no interface is approved.
func Approved(names InterfaceNames) netif.Approved {
	return func(name string) bool {
		approved, err := names.IsApproved(name)
		return err == nil && approved
	}
}

// use makes name the current interface and says in the log if Seed may not scan on it.
func use(mgr *netif.Manager, name string, names InterfaceNames) error {
	if approved, err := names.IsApproved(name); err != nil || !approved {
		logging.GetLogger().Warn("Scanning waits until an administrator approves the network interface",
			"event", "interface.start_not_approved", "interface", name,
			"command", ifapproval.Command("approve", name), "error", err)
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
