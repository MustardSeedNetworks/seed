//go:build linux

package wifi

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/mdlayher/wifi"
)

const (
	frequencyHertzPerMHz = 1_000_000
	savedNetworkFields   = 4
	nmcliTimeout         = 30 * time.Second
)

// isWirelessPlatform checks if interface is wireless on Linux using nl80211.
func isWirelessPlatform(iface string) bool {
	// First check if sysfs wireless directory exists
	wirelessPath := filepath.Join("/sys/class/net", iface, "wireless")
	if _, err := os.Stat(wirelessPath); err == nil {
		return true
	}

	// Fall back to nl80211 check
	client, err := wifi.New()
	if err != nil {
		return false
	}
	defer client.Close()

	interfaces, err := client.Interfaces()
	if err != nil {
		return false
	}

	for _, wifiIface := range interfaces {
		if wifiIface.Name == iface {
			return true
		}
	}

	return false
}

// getInfoPlatform gets Wi-Fi info on Linux using nl80211.
func getInfoPlatform(iface string, _ Helper) *Info {
	client, err := wifi.New()
	if err != nil {
		return nil
	}
	defer client.Close()

	interfaces, err := client.Interfaces()
	if err != nil {
		return nil
	}

	// Find the matching interface
	var wifiIface *wifi.Interface
	for _, i := range interfaces {
		if i.Name == iface {
			wifiIface = i
			break
		}
	}

	if wifiIface == nil {
		return nil
	}

	// Get BSS (connection) info
	bss, err := client.BSS(wifiIface)
	if err != nil {
		return nil
	}

	info := &Info{
		SSID:      bss.SSID,
		BSSID:     bss.BSSID.String(),
		Frequency: bss.Frequency / frequencyHertzPerMHz,
	}

	// Calculate channel from frequency.
	if info.Frequency > 0 {
		info.Channel = frequencyToChannel(info.Frequency)
	}

	// The width attribute arrives with the frequency; without a frequency the
	// zero width would read as a real 20 MHz.
	if wifiIface.Frequency > 0 {
		info.ChannelWidthMHz = channelWidthMHz(wifiIface.ChannelWidth)
	}

	// A managed-mode interface has one station: the access point it is
	// associated with.
	if stations, stErr := client.StationInfo(wifiIface); stErr == nil && len(stations) > 0 {
		applyStation(info, stations[0])
	}
	if surveys, svErr := client.SurveyInfo(wifiIface); svErr == nil {
		info.NoiseDBm = linkNoise(surveys, info.Frequency)
	}

	// Try to determine security from BSS
	// The wifi library doesn't directly expose security info,
	// so we check the interface's current state
	info.Security = getSecurityInfo(iface)

	if info.SSID == "" {
		return nil
	}

	return info
}

// applyStation copies the station's signal, rates and transmit counters.
// nl80211 reports rates in units of 100 kbit/s, and 0 when it has none. A
// driver that does not count retries reports 0, which nl80211 does not let
// us tell from a clean link.
func applyStation(info *Info, st *wifi.StationInfo) {
	info.Signal = st.Signal
	info.TxRateMbps = bitrateMbps(st.TransmitBitrate)
	info.RxRateMbps = bitrateMbps(st.ReceiveBitrate)
	info.TxPackets = counter(st.TransmittedPackets)
	info.TxRetries = counter(st.TransmitRetries)
	info.TxFailed = counter(st.TransmitFailed)
}

const nl80211RateUnitsPerMbps = 10

func bitrateMbps(units int) *float64 {
	if units <= 0 {
		return nil
	}
	return new(float64(units) / nl80211RateUnitsPerMbps)
}

func counter(v int) *uint64 {
	if v < 0 {
		return nil
	}
	return new(uint64(v))
}

// linkNoise is the noise floor of the channel the link is on. The survey
// entry flagged in use wins; a driver that flags none is matched on
// frequency. A noise of 0 dBm means the driver did not measure it.
func linkNoise(surveys []*wifi.SurveyInfo, freq int) *int {
	var match *wifi.SurveyInfo
	for _, s := range surveys {
		if s.InUse {
			match = s
			break
		}
		if match == nil && s.Frequency == freq {
			match = s
		}
	}
	if match == nil || match.Noise == 0 {
		return nil
	}
	return new(match.Noise)
}

// channelWidthMHz converts nl80211's operating width to MHz. 80+80 is
// reported as 160, the bandwidth it spans. The narrow and S1G widths are not
// a managed Wi-Fi link's and stay absent.
func channelWidthMHz(w wifi.ChannelWidth) *int {
	switch w {
	case wifi.ChannelWidth20NoHT, wifi.ChannelWidth20:
		return new(ChannelWidth20MHz)
	case wifi.ChannelWidth40:
		return new(ChannelWidth40MHz)
	case wifi.ChannelWidth80:
		return new(ChannelWidth80MHz)
	case wifi.ChannelWidth80P80, wifi.ChannelWidth160:
		return new(ChannelWidth160MHz)
	case wifi.ChannelWidth320:
		return new(ChannelWidth320MHz)
	case wifi.ChannelWidth5, wifi.ChannelWidth10, wifi.ChannelWidth1, wifi.ChannelWidth2,
		wifi.ChannelWidth4, wifi.ChannelWidth8, wifi.ChannelWidth16:
		return nil
	}
	return nil
}

// getSecurityInfo tries to determine the security protocol from wpa_supplicant status.
// This reads the wpa_supplicant status file directly instead of calling wpa_cli.
func getSecurityInfo(iface string) string {
	// Try to read wpa_supplicant control socket status
	// Check common locations for wpa_supplicant run files
	statusPaths := []string{
		filepath.Join("/var/run/wpa_supplicant", iface),
		filepath.Join("/run/wpa_supplicant", iface),
	}

	for _, path := range statusPaths {
		if _, err := os.Stat(path); err == nil {
			// Socket exists, wpa_supplicant is managing this interface
			// Assume WPA2 as most common
			return "WPA2"
		}
	}

	// Check if interface appears to be connected (has routable IP)
	netIface, err := net.InterfaceByName(iface)
	if err != nil {
		return ""
	}

	addrs, err := netIface.Addrs()
	if err != nil || len(addrs) == 0 {
		return ""
	}

	// If connected, assume WPA2 as default
	return "WPA2"
}

// frequencyToChannel converts a frequency in MHz to Wi-Fi channel.
func frequencyToChannel(freq int) int {
	// 2.4 GHz band
	if freq >= 2412 && freq <= 2472 {
		return (freq - freq24GHzBaseOffset) / channelSpacingMHz
	}
	if freq == freq24GHzChannel14 {
		return channel14
	}

	// 5 GHz band
	if freq >= 5180 && freq <= 5825 {
		return (freq - freq5GHzBaseOffset) / channelSpacingMHz
	}

	// 6 GHz band
	if freq >= 5955 && freq <= 7115 {
		return (freq - freq6GHzBaseOffset) / channelSpacingMHz
	}

	return 0
}

// connectPlatform connects to a WiFi network on Linux using nmcli.
func connectPlatform(iface, ssid, password string) (*ConnectionResult, error) {
	args := []string{"device", "wifi", "connect", ssid}
	if password != "" {
		args = append(args, "password", password)
	}
	args = append(args, "ifname", iface)
	output, success := runNMCLI(args...)
	outputStr := strings.TrimSpace(string(output))
	if !success {
		// Parse common error messages
		if strings.Contains(outputStr, "Secrets were required") {
			return &ConnectionResult{
				Success: false,
				Message: "Password required for this network",
				SSID:    ssid,
			}, nil
		}
		if strings.Contains(outputStr, "No network with SSID") {
			return &ConnectionResult{
				Success: false,
				Message: "Network not found. Make sure the network is in range.",
				SSID:    ssid,
			}, nil
		}
		if strings.Contains(outputStr, "Error") {
			return &ConnectionResult{
				Success: false,
				Message: outputStr,
				SSID:    ssid,
			}, nil
		}
		return &ConnectionResult{
			Success: false,
			Message: fmt.Sprintf("Connection failed: %s", outputStr),
			SSID:    ssid,
		}, nil
	}

	return &ConnectionResult{
		Success: true,
		Message: fmt.Sprintf("Successfully connected to %s", ssid),
		SSID:    ssid,
	}, nil
}

// disconnectPlatform disconnects from WiFi on Linux using nmcli.
func disconnectPlatform(iface string) (*ConnectionResult, error) {
	output, success := runNMCLI("device", "disconnect", iface)
	outputStr := strings.TrimSpace(string(output))
	if !success {
		return &ConnectionResult{
			Success: false,
			Message: fmt.Sprintf("Disconnect failed: %s", outputStr),
		}, nil
	}

	return &ConnectionResult{
		Success: true,
		Message: "Successfully disconnected",
	}, nil
}

// getSavedNetworksPlatform returns saved WiFi networks on Linux using nmcli.
func getSavedNetworksPlatform(_ Helper) ([]SavedNetwork, error) {
	// List saved WiFi connections
	output, err := outputNMCLI("-t", "-f", "NAME,UUID,TYPE,DEVICE", "connection", "show")
	if err != nil {
		return nil, fmt.Errorf("failed to list saved networks: %w", err)
	}

	var networks []SavedNetwork
	scanner := bufio.NewScanner(strings.NewReader(string(output)))

	for scanner.Scan() {
		line := scanner.Text()
		parts := strings.Split(line, ":")
		if len(parts) >= savedNetworkFields-1 && parts[2] == "802-11-wireless" {
			network := SavedNetwork{
				SSID: parts[0],
				UUID: parts[1],
				Type: "wifi",
			}
			if len(parts) >= savedNetworkFields {
				network.Device = parts[3]
			}
			networks = append(networks, network)
		}
	}

	return networks, nil
}

// forgetNetworkPlatform removes a saved WiFi network on Linux using nmcli.
func forgetNetworkPlatform(ssid string) error {
	output, success := runNMCLI("connection", "delete", ssid)
	if !success {
		return fmt.Errorf("failed to forget network: %s", strings.TrimSpace(string(output)))
	}
	return nil
}

func runNMCLI(args ...string) ([]byte, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), nmcliTimeout)
	defer cancel()
	output, err := exec.CommandContext(ctx, "nmcli", args...).CombinedOutput()
	return output, err == nil
}

func outputNMCLI(args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), nmcliTimeout)
	defer cancel()
	return exec.CommandContext(ctx, "nmcli", args...).Output()
}

// observePlatform preserves the existing platform reader's association behavior.
func observePlatform(iface string, h Helper) Observation {
	if info := getInfoPlatform(iface, h); info != nil {
		return Observation{Status: StatusAssociated, Info: info}
	}
	return Observation{Status: StatusNotAssociated}
}

// The existing reader does not report a distinct redacted-details state.
func withheldExplanationPlatform() (string, string) { return "", "" }
