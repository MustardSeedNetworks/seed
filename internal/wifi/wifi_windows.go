package wifi

import (
	"context"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
	"github.com/MustardSeedNetworks/seed/internal/wlanapi"
	"golang.org/x/sys/windows"

	"github.com/MustardSeedNetworks/seed/internal/logging"
	"github.com/MustardSeedNetworks/seed/internal/platform/winnet"
)

const (
	withheldReason = "Windows withheld the network details from Seed, probably because its location " +
		"setting is off or still undecided. The Wi-Fi connection may still be active."
	withheldRemediation = "On the computer that runs Seed, open Settings > Privacy & security > Location. " +
		"Turn on location services, and let both apps and desktop apps use the location. " +
		"Seed runs as a service, so you do not see a question from Windows about it."
)

func withheldExplanationPlatform() (string, string) { return withheldReason, withheldRemediation }

// withheld reports whether Windows kept the networks' names from Seed. It gives no
// answer while nobody has decided about the location permission.
func withheld(err error) bool {
	return errors.Is(err, wlanapi.ErrLocationDenied) || errors.Is(err, wlanapi.ErrNoAnswer)
}

// withAdapter opens Windows' Wi-Fi service for the adapter called iface.
func withAdapter(iface string, use func(client *wlanapi.Client, adapter wlanapi.Interface) error) error {
	named, err := winnet.AdapterByName(iface)
	if err != nil {
		return err
	}
	guid, err := windows.GUIDFromString(named.GUID)
	if err != nil {
		return fmt.Errorf("the adapter's GUID %q: %w", named.GUID, err)
	}
	client, err := wlanapi.Open()
	if err != nil {
		return explained(err)
	}
	defer client.Close()
	adapter, err := client.Interface(guid)
	if err != nil {
		return explained(err)
	}
	return use(client, adapter)
}

// explained adds what to do where the cause is known.
func explained(err error) error {
	if errors.Is(err, wlanapi.ErrServiceOff) {
		return apierr.Wrap(err, apierr.Precondition,
			"The Windows service WLAN AutoConfig is not running.",
			"Start it in the Services app (services.msc), then try again. "+
				"On Windows Server 2022 and earlier, install the feature Wireless LAN Service first.")
	}
	return err
}

// isWirelessPlatform asks Windows for the adapter's kind, which it knows without the
// Wi-Fi service too. A scan then says that the service is not running.
func isWirelessPlatform(iface string) bool {
	adapter, err := winnet.AdapterByName(iface)
	return err == nil && adapter.Kind == winnet.WiFi
}

func getInfoPlatform(iface string, h Helper) *Info { return observePlatform(iface, h).Info }

func observePlatform(iface string, _ Helper) Observation {
	var link link
	err := withAdapter(iface, func(client *wlanapi.Client, adapter wlanapi.Interface) error {
		if !adapter.Connected {
			return wlanapi.ErrNotConnected
		}
		var err error
		if link.connection, err = client.Connection(adapter.GUID); err != nil {
			return err
		}
		// Some drivers do not measure the link; the access point's last beacon
		// has a signal too.
		link.rssi, link.rssiErr = client.RSSI(adapter.GUID)
		link.table, _ = client.ScanResults(adapter.GUID)
		return nil
	})
	return observationOf(link, err)
}

// link is what Windows says about a connection.
type link struct {
	connection wlanapi.Connection
	rssi       int
	rssiErr    error
	table      []wlanapi.BSS
}

func observationOf(l link, err error) Observation {
	switch {
	case withheld(err):
		return Observation{Status: StatusDetailsWithheld, Reason: withheldReason, Remediation: withheldRemediation}
	case errors.Is(err, wlanapi.ErrNotConnected):
		return Observation{Status: StatusNotAssociated}
	case err != nil:
		return unobserved(err)
	}
	info := &Info{
		SSID:       string(l.connection.SSID),
		BSSID:      strings.ToUpper(l.connection.BSSID.String()),
		Security:   securityOf(l.connection),
		RxRateMbps: rate(l.connection.RxMbps),
		TxRateMbps: rate(l.connection.TxMbps),
	}
	joined := slices.IndexFunc(l.table, func(b wlanapi.BSS) bool {
		return slices.Equal(b.BSSID, l.connection.BSSID)
	})
	if joined >= 0 {
		ap := networkFromBSS(l.table[joined], time.Time{})
		info.SignalDBm, info.Channel, info.Frequency = measured(ap.Signal), ap.Channel, ap.Frequency
		if ap.ChannelWidth > 0 {
			info.ChannelWidthMHz = &ap.ChannelWidth
		}
	}
	if signal := measured(l.rssi); l.rssiErr == nil && signal != nil {
		info.SignalDBm = signal
	}
	return Observation{Status: StatusAssociated, Info: info}
}

// unobserved says why Windows could not be asked. That is no answer to whether the
// adapter is connected.
func unobserved(err error) Observation {
	seen := Observation{Status: StatusUnknown, Cause: CauseFailed}
	known, isKnown := errors.AsType[*apierr.Error](err)
	switch {
	case isKnown:
		seen.Reason, seen.Remediation = known.Message, known.Hint
		if errors.Is(err, wlanapi.ErrServiceOff) {
			seen.Cause = CauseServiceOff
		}
	case errors.Is(err, wlanapi.ErrNoInterface):
		seen.Cause, seen.Reason = CauseNoAdapter, "Windows does not have this Wi-Fi adapter now."
	default:
		logging.GetLogger().Warn("reading the Wi-Fi connection failed", "error", err)
	}
	return seen
}

// rate is nil where Windows does not know it.
func rate(mbps float64) *float64 {
	if mbps <= 0 {
		return nil
	}
	return &mbps
}

func securityOf(c wlanapi.Connection) string {
	switch c.Auth {
	case wlanapi.AuthOpen, wlanapi.AuthSharedKey:
		if c.Cipher != wlanapi.CipherNone {
			return "WEP"
		}
		return "Open"
	case wlanapi.AuthWPA, wlanapi.AuthWPAPSK, wlanapi.AuthWPANone:
		return "WPA"
	case wlanapi.AuthRSNA, wlanapi.AuthRSNAPSK:
		return "WPA2"
	case wlanapi.AuthWPA3Enterprise192, wlanapi.AuthWPA3SAE, wlanapi.AuthOWE, wlanapi.AuthWPA3Enterprise:
		return "WPA3"
	}
	return ""
}

// scanPlatform has the adapter scan, and reads what it heard. When the radio gave the
// scan up, what Windows still has from earlier comes with [ErrNotScanned].
func scanPlatform(iface string, _ Helper) ([]*ScannedNetwork, error) {
	var networks []*ScannedNetwork
	err := withAdapter(iface, func(client *wlanapi.Client, adapter wlanapi.Interface) error {
		scanErr := client.Scan(context.Background(), adapter.GUID)
		if scanErr != nil && !gaveUp(scanErr) {
			return scanErr
		}
		table, err := client.ScanResults(adapter.GUID)
		if err != nil {
			return err
		}
		networks = networksFrom(table, time.Now())
		if scanErr != nil {
			return fmt.Errorf("%w: %w", ErrNotScanned, scanErr)
		}
		return nil
	})
	return networks, scanError(iface, err)
}

// gaveUp reports whether only the scan failed, not the way to Windows.
func gaveUp(err error) bool {
	return errors.Is(err, wlanapi.ErrScanFailed) || errors.Is(err, context.DeadlineExceeded)
}

// networksFrom is Windows' scan table at now, each network with when it was last
// heard, or no time if Windows does not say.
func networksFrom(table []wlanapi.BSS, now time.Time) []*ScannedNetwork {
	networks := make([]*ScannedNetwork, 0, len(table))
	for _, b := range table {
		var seen time.Time
		if b.HasSeenAgo {
			seen = now.Add(-b.SeenAgo)
		}
		networks = append(networks, networkFromBSS(b, seen))
	}
	return networks
}

func scanError(iface string, err error) error {
	switch {
	case err == nil:
		return nil
	case withheld(err):
		return fmt.Errorf("scan on %s: %w: %w", iface, ErrDetailsWithheld, err)
	default:
		return fmt.Errorf("scan on %s: %w", iface, err)
	}
}

func networkFromBSS(b wlanapi.BSS, seen time.Time) *ScannedNetwork {
	signal := signalDbmMinimum
	if known := measured(b.RSSI); known != nil {
		signal = *known
	}
	n := networkFrom(heard{
		bssid: b.BSSID, signal: signal, freqMHz: b.FreqMHz, capability: b.Capability, elements: b.IEs, seen: seen,
	})
	if n.SSID == "" && len(b.IEs) == 0 {
		n.SSID = string(b.SSID) // a driver that leaves the elements out
	}
	return n
}

// connectPlatform joins a network, with a password as one that is saved now, else
// with what Windows has saved for it.
func connectPlatform(iface, ssid, password string) (*ConnectionResult, error) {
	err := withAdapter(iface, func(client *wlanapi.Client, adapter wlanapi.Interface) error {
		if password == "" {
			return client.Connect(context.Background(), adapter.GUID, ssid)
		}
		saved, err := client.Profiles(adapter.GUID)
		if err != nil {
			return err
		}
		profile, err := profileXML(ssid, password)
		if err != nil {
			return err
		}
		if err = client.SaveProfile(adapter.GUID, profile); err != nil {
			return err
		}
		err = client.Connect(context.Background(), adapter.GUID, ssid)
		if err != nil && !slices.Contains(saved, ssid) {
			// Windows would try the wrong password again and again. One that
			// replaced a saved password stays; the page warns of that.
			if deleteErr := client.DeleteProfile(adapter.GUID, ssid); deleteErr != nil {
				logging.GetLogger().Warn("a network that could not be joined stays saved in Windows",
					"adapter", iface, "ssid", ssid, "error", deleteErr)
			}
		}
		return err
	})
	return connectResult(ssid, err)
}

// connectResult is what the page shows. A refusal is Windows' own, so its reason is
// in the language of that Windows.
func connectResult(ssid string, err error) (*ConnectionResult, error) {
	result := &ConnectionResult{SSID: ssid}
	refused, isRefused := errors.AsType[*wlanapi.ReasonError](err)
	switch {
	case err == nil:
		result.Success, result.Message = true, "Connected to "+ssid
	case isRefused:
		result.Message = "Windows did not connect: " + refused.Error()
	case errors.Is(err, wlanapi.ErrNoProfile):
		result.Message = "Windows has not saved " + ssid +
			". Seed can join a network that Windows has saved, or one with a password."
	case errors.Is(err, context.DeadlineExceeded):
		result.Message = "Windows did not say in time whether it connected to " + ssid
	default:
		return nil, fmt.Errorf("connect to a network: %w", err)
	}
	return result, nil
}

func disconnectPlatform(iface string) (*ConnectionResult, error) {
	err := withAdapter(iface, func(client *wlanapi.Client, adapter wlanapi.Interface) error {
		return client.Disconnect(context.Background(), adapter.GUID)
	})
	if err != nil && !errors.Is(err, wlanapi.ErrNotConnected) {
		return nil, fmt.Errorf("disconnect: %w", err)
	}
	return &ConnectionResult{Success: true, Message: "Disconnected"}, nil
}

// everyAdapter calls use for each of the computer's Wi-Fi adapters: Windows saves
// networks per adapter.
func everyAdapter(use func(client *wlanapi.Client, adapter wlanapi.Interface) error) error {
	client, err := wlanapi.Open()
	if err != nil {
		return explained(err)
	}
	defer client.Close()
	adapters, err := client.Interfaces()
	if err != nil {
		return explained(err)
	}
	for _, adapter := range adapters {
		if err = use(client, adapter); err != nil {
			return err
		}
	}
	return nil
}

func getSavedNetworksPlatform(_ Helper) ([]SavedNetwork, error) {
	var names []string
	err := everyAdapter(func(client *wlanapi.Client, adapter wlanapi.Interface) error {
		saved, err := client.Profiles(adapter.GUID)
		names = append(names, saved...)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("list the saved networks: %w", err)
	}
	return savedNetworks(names), nil
}

// savedNetworks lists each name once.
func savedNetworks(names []string) []SavedNetwork {
	networks := make([]SavedNetwork, 0, len(names))
	for _, name := range names {
		network := SavedNetwork{SSID: name, Type: "wifi"}
		if !slices.Contains(networks, network) {
			networks = append(networks, network)
		}
	}
	return networks
}

func forgetNetworkPlatform(ssid string) error {
	removed := false
	err := everyAdapter(func(client *wlanapi.Client, adapter wlanapi.Interface) error {
		switch err := client.DeleteProfile(adapter.GUID, ssid); {
		case err == nil:
			removed = true
		case !errors.Is(err, wlanapi.ErrNoProfile):
			return err
		}
		return nil
	})
	if err == nil && !removed {
		err = wlanapi.ErrNoProfile
	}
	if err != nil {
		return fmt.Errorf("forget a network: %w", err)
	}
	return nil
}

// wlanProfile is Windows' WLANProfile for a network with a password.
type wlanProfile struct {
	XMLName        xml.Name `xml:"http://www.microsoft.com/networking/WLAN/profile/v1 WLANProfile"`
	Name           string   `xml:"name"`
	SSIDHex        string   `xml:"SSIDConfig>SSID>hex"`
	SSIDName       string   `xml:"SSIDConfig>SSID>name"`
	ConnectionType string   `xml:"connectionType"`
	ConnectionMode string   `xml:"connectionMode"`
	Security       struct {
		Authentication string `xml:"authEncryption>authentication"`
		Encryption     string `xml:"authEncryption>encryption"`
		UseOneX        bool   `xml:"authEncryption>useOneX"`
		KeyType        string `xml:"sharedKey>keyType"`
		Protected      bool   `xml:"sharedKey>protected"`
		KeyMaterial    string `xml:"sharedKey>keyMaterial"`
	} `xml:"MSM>security"`
}

func profileXML(ssid, password string) (string, error) {
	p := wlanProfile{
		Name: ssid, SSIDHex: strings.ToUpper(hex.EncodeToString([]byte(ssid))), SSIDName: ssid,
		ConnectionType: "ESS", ConnectionMode: "auto",
	}
	p.Security.Authentication, p.Security.Encryption = "WPA2PSK", "AES"
	p.Security.KeyType, p.Security.KeyMaterial = "passPhrase", password
	text, err := xml.Marshal(p)
	if err != nil {
		return "", errors.New("the network's name or password has a character that Windows does not take")
	}
	return string(text), nil
}
