// SPDX-License-Identifier: BUSL-1.1

package addresshelper

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/MustardSeedNetworks/seed/internal/ifaddress"
)

const (
	nmRun = "/run/NetworkManager/system-connections"
	nmEtc = "/etc/NetworkManager/system-connections"
	nmLib = "/usr/lib/NetworkManager/system-connections"
	// nmFromNetplan is how netplan names the profiles that it writes to /run at
	// each start. Any other there exists only until the next start.
	nmFromNetplan = nmRun + "/netplan-"

	// A Wi-Fi card looks for its network first, which can take two rounds.
	nmWait     = "20"
	nmWaitWiFi = "45"

	// automatic is noted as the source of a copy of the profile that
	// NetworkManager makes by itself, and automaticText is its content.
	automatic     = "automatic"
	automaticText = "[connection]\ntype=ethernet\n\n[ethernet]\n\n[ipv4]\nmethod=auto\n\n[ipv6]\nmethod=auto\n"
)

// nm changes an interface of NetworkManager with a copy of its profile, which
// has another IPv4 part and is preferred.
type nm struct {
	h     Helper
	iface string
	// active is the running profile's UUID. uuid and path are of that one, or of
	// the one that would run.
	active, uuid, path string
}

func nmDirs() []string { return []string{nmRun, nmEtc, nmLib} }

func (nm) unit() string { return "NetworkManager.service" }

func (n nm) places() places {
	name := nmPrefix + n.iface + nmSuffix
	return places{trial: filepath.Join(nmRun, name), kept: filepath.Join(nmEtc, name), mode: fileMode}
}

// ownUUID is the same for a trial and a kept profile, so that NetworkManager
// takes them for one, the trial first.
func ownUUID(iface string) string {
	id := uuid.NewSHA1(uuid.NameSpaceOID, []byte("seed interface address "+iface))
	return id.String()
}

// source is the path of the system's profile: the active one, or the one that
// the helper's copy was made from.
func (n nm) source() (string, error) {
	if n.uuid == "" {
		return "", ifaddress.ErrNoProfile
	}
	if n.uuid != ownUUID(n.iface) {
		return n.path, nil
	}
	at := n.places()
	for _, path := range []string{at.trial, at.kept} {
		if own, err := n.h.read(path); err == nil {
			return own.marks[markSource], nil
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
	}
	return "", errors.New("the profile that Seed made is not in its place")
}

// systemProfile reads the profile at path and answers what to note as its
// source.
func (h Helper) systemProfile(path string) (keyfile, string, error) {
	if path == automatic {
		return parseKeyfile(automaticText), automatic, nil
	}
	if !strings.HasSuffix(path, nmSuffix) || strings.Contains(path, "\n") {
		return nil, "", ifaddress.ErrNotStored
	}
	text, err := h.readSystem(path)
	if err != nil {
		return nil, "", err
	}
	profile := parseKeyfile(text)
	if strings.HasPrefix(path, "/run/") && !strings.HasPrefix(path, nmFromNetplan) {
		if !profile.automatic() {
			return nil, "", ifaddress.ErrNotStored
		}
		return h.systemProfile(automatic)
	}
	return profile, path, nil
}

func (n nm) render(_ context.Context, r ifaddress.Request, marks map[string]string) (string, error) {
	path, err := n.source()
	if err != nil {
		return "", err
	}
	profile, source, err := n.h.systemProfile(path)
	if err != nil {
		return "", err
	}
	if !slices.Contains([]string{"ethernet", "vlan", "wifi"}, shortName(profile.get("connection", "type"))) {
		return "", ifaddress.ErrUnsupported
	}
	if profile.secretElsewhere() {
		return "", ifaddress.ErrSecretElsewhere
	}
	marks[markSource], marks[markSettings] = source, profile.settings()
	if source == automatic {
		there, storedErr := n.h.storedFor(n.iface, marks[markHardware])
		if storedErr != nil {
			return "", storedErr
		}
		marks[markSettings] = strings.Join(slices.Sorted(maps.Values(there)), " ")
	}
	addresses, err := n.ipv4(profile, r)
	if err != nil {
		return "", err
	}
	profile = profile.with("connection", func(key string) bool {
		return slices.Contains([]string{
			"id", "uuid", "timestamp", "interface-name", "autoconnect-priority",
		}, key)
	},
		entry{"id", nmPrefix + n.iface}, entry{"uuid", ownUUID(n.iface)},
		entry{"interface-name", n.iface}, entry{"autoconnect-priority", "999"})
	profile = profile.with("ipv4", replaced(r), addresses...)
	var notes []entry
	for _, key := range []string{markInterface, markSource, markSettings, markHardware, markAddress, markEnds} {
		notes = append(notes, entry{markPrefix + key, marks[key]})
	}
	return profile.with("user", func(string) bool { return false }, notes...).String(), nil
}

// replaced are the keys of [ipv4] that a change sets anew. Routes, the search
// domains and the rest stay.
func replaced(r ifaddress.Request) func(key string) bool {
	return func(key string) bool {
		switch key {
		case "method", "address", "addresses", "gateway":
			return true
		case "dns":
			return len(r.DNS) > 0 || r.Op == ifaddress.DHCP
		}
		number, numbered := strings.CutPrefix(key, "address")
		_, err := strconv.Atoi(number)
		return numbered && err == nil
	}
}

func (n nm) ipv4(profile keyfile, r ifaddress.Request) ([]entry, error) {
	if r.Op == ifaddress.DHCP {
		return []entry{{"method", "auto"}}, nil
	}
	address := r.Address.String()
	if r.Gateway.IsValid() {
		address += "," + r.Gateway.String()
	}
	keys := []entry{{"method", "manual"}, {"address1", address}}
	if len(r.DNS) > 0 {
		var servers strings.Builder
		for _, server := range r.DNS {
			servers.WriteString(server.String() + ";")
		}
		keys = append(keys, entry{"dns", servers.String()})
	}
	if !r.Gateway.IsValid() || profile.get("ipv4", "route-metric") != "" {
		return keys, nil
	}
	metric, err := n.h.Place(n.iface)
	if err != nil || metric == nil {
		return keys, err
	}
	return append(keys, entry{"route-metric", strconv.Itoa(*metric)}), nil
}

func (n nm) reload(ctx context.Context) error {
	_, err := n.h.Run(ctx, "nmcli", "connection", "reload")
	return err
}

// wait is how many seconds the interface has to come up.
func (n nm) wait() string {
	if _, err := os.Stat(n.h.path("/sys/class/net/" + n.iface + "/phy80211")); err == nil {
		return nmWaitWiFi
	}
	return nmWait
}

func (n nm) load(ctx context.Context, path string) error {
	if _, err := n.h.Run(ctx, "nmcli", "connection", "load", path); err != nil {
		return err
	}
	_, err := n.h.Run(ctx, "nmcli", "--wait", n.wait(), "connection", "up", "uuid", ownUUID(n.iface), "ifname", n.iface)
	return err
}

// kept has NetworkManager note the new path. Otherwise a change that somebody
// makes to the profile goes to /run, and ends with the computer. Its next start
// reads /etc in any case, so a failure is none of the address.
func (n nm) kept(ctx context.Context) {
	_, _ = n.h.Run(ctx, "nmcli", "connection", "load", n.places().kept)
}

// restore starts the system's profile. With an address that Seed keeps under
// /etc, that one is started again. Where the system's is gone, as the automatic
// one after a restart, NetworkManager stores one with DHCP and starts it:
// otherwise the interface would have none until its next start.
func (n nm) restore(ctx context.Context, was file) error {
	if err := n.reload(ctx); err != nil {
		return err
	}
	if kept := n.places().kept; was.path != kept {
		if _, err := n.h.read(kept); err == nil {
			return n.load(ctx, kept)
		}
	}
	profiles, err := n.h.profiles(ctx)
	if err != nil {
		return err
	}
	for id, one := range profiles {
		if one.path == was.marks[markSource] {
			return n.start(ctx, id)
		}
	}
	return n.connect(ctx)
}

// start starts the system's profile. NetworkManager calls it a failure when no
// DHCP server answers, or without a cable. It has the profile for the next time.
func (n nm) start(ctx context.Context, id string) error {
	_, failed := n.h.Run(ctx, "nmcli", "--wait", n.wait(), "connection", "up", "uuid", id, "ifname", n.iface)
	if failed == nil {
		return nil
	}
	if now, err := n.h.device(ctx, n.iface); err != nil || !now.managed || now.active == ownUUID(n.iface) {
		return failed
	}
	return fmt.Errorf("%w: %w", ifaddress.ErrNoAddress, failed)
}

// connect has NetworkManager choose a profile, or store one, unless it already
// did after the reload.
func (n nm) connect(ctx context.Context) error {
	system := func() bool {
		now, err := n.h.device(ctx, n.iface)
		return err == nil && now.active != "" && now.active != ownUUID(n.iface)
	}
	var failed error
	if !system() {
		_, failed = n.h.Run(ctx, "nmcli", "--wait", n.wait(), "device", "connect", n.iface)
	}
	if failed != nil {
		// Without an answer from a DHCP server the profile is there all the same.
		if !system() {
			return failed
		}
		return fmt.Errorf("%w: %w", ifaddress.ErrNoAddress, failed)
	}
	if err := n.h.settle(ctx, n.iface, netip.Addr{}); err != nil {
		return fmt.Errorf("%w: %w", ifaddress.ErrNoAddress, err)
	}
	return nil
}

func (n nm) renew(ctx context.Context) error {
	_, err := n.h.Run(ctx, "nmcli", "--wait", n.wait(), "connection", "up", "uuid", n.uuid, "ifname", n.iface)
	return err
}

func (n nm) changed(_ context.Context, own file) (string, error) {
	if n.active != "" && n.active != ownUUID(n.iface) {
		return "another profile runs the interface: " + n.path, nil
	}
	return n.h.profileChanged(own)
}

// profileChanged compares the system's profile with what it was when the copy
// was made. It needs no NetworkManager.
func (h Helper) profileChanged(own file) (string, error) {
	if own.marks[markSource] == automatic {
		return h.storedSince(own)
	}
	text, err := h.readSystem(own.marks[markSource])
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "the system's profile is gone: " + own.marks[markSource], nil
	case err != nil:
		return "", err
	case parseKeyfile(text).settings() != own.marks[markSettings]:
		return "the system's profile has changed: " + own.marks[markSource], nil
	}
	return "", nil
}

// storedSince answers which profile somebody stored or changed for an interface
// that ran only the automatic one, which is not there as long as Seed's is. The
// profiles that were there already are noted as the settings of the copy.
func (h Helper) storedSince(own file) (string, error) {
	there, err := h.storedFor(own.marks[markInterface], own.marks[markHardware])
	if err != nil {
		return "", err
	}
	before := strings.Fields(own.marks[markSettings])
	for _, path := range slices.Sorted(maps.Keys(there)) {
		if !slices.Contains(before, there[path]) {
			return "the interface has a profile of its own now: " + path, nil
		}
	}
	return "", nil
}

// storedFor has the settings of the system's stored profiles that are for the
// interface, by their path.
func (h Helper) storedFor(iface, hardware string) (map[string]string, error) {
	there := map[string]string{}
	for _, pattern := range []string{nmEtc + "/*", nmFromNetplan + "*", nmLib + "/*"} {
		paths, err := filepath.Glob(h.path(pattern + nmSuffix))
		if err != nil {
			return nil, err
		}
		for _, path := range paths {
			path = h.inside(path)
			if path == (nm{h: h, iface: iface}).places().kept {
				continue
			}
			text, readErr := h.readSystem(path)
			if errors.Is(readErr, errNotRoots) {
				continue // NetworkManager does not take it either
			}
			if readErr != nil {
				return nil, readErr
			}
			if profile := parseKeyfile(text); profile.fits(iface, hardware) {
				there[path] = profile.settings()
			}
		}
	}
	return there, nil
}

// stored is a profile that NetworkManager has.
type stored struct {
	path string
	// automatic, priority and used are what NetworkManager chooses by.
	automatic      bool
	priority, used int
}

// profiles are the stored profiles by their UUID.
func (h Helper) profiles(ctx context.Context) (map[string]stored, error) {
	out, err := h.Run(ctx, "nmcli", "-t", "-e", "no",
		"-f", "UUID,AUTOCONNECT,AUTOCONNECT-PRIORITY,TIMESTAMP,FILENAME", "connection", "show")
	if err != nil {
		return nil, err
	}
	profiles := map[string]stored{}
	for line := range strings.Lines(out) {
		uuid, rest, _ := strings.Cut(strings.TrimRight(line, "\n"), ":")
		auto, rest, _ := strings.Cut(rest, ":")
		priority, rest, _ := strings.Cut(rest, ":")
		used, path, _ := strings.Cut(rest, ":")
		one := stored{path: path, automatic: auto == "yes"}
		one.priority, _ = strconv.Atoi(priority)
		one.used, _ = strconv.Atoi(used)
		profiles[uuid] = one
	}
	return profiles, nil
}

// preferred orders two profiles as NetworkManager does.
func (s stored) preferred(other stored) int {
	if s.automatic != other.automatic {
		if s.automatic {
			return 1
		}
		return -1
	}
	return cmp.Or(cmp.Compare(s.priority, other.priority), cmp.Compare(s.used, other.used))
}

// device is what NetworkManager says of an interface.
type device struct {
	managed bool
	active  string   // the profile's UUID
	fit     []string // those that it could start now
}

// device is not managed either where NetworkManager does not answer.
func (h Helper) device(ctx context.Context, iface string) (device, error) {
	const managed = 20 // the lowest state of a device that it runs
	var found device
	out, err := h.Run(ctx, "nmcli", "-t", "-e", "no",
		"-f", "GENERAL.STATE,GENERAL.CON-UUID,CONNECTIONS.AVAILABLE-CONNECTIONS", "device", "show", iface)
	if err != nil {
		return found, onlyKilled(err)
	}
	for line := range strings.Lines(out) {
		key, value, _ := strings.Cut(strings.TrimSpace(line), ":")
		value, _, _ = strings.Cut(value, " ")
		switch {
		case key == "GENERAL.STATE":
			state, _ := strconv.Atoi(value)
			found.managed = state >= managed
		case key == "GENERAL.CON-UUID":
			found.active = strings.Trim(value, "-")
		case strings.HasPrefix(key, "CONNECTIONS.AVAILABLE-CONNECTIONS["):
			found.fit = append(found.fit, value)
		}
	}
	return found, nil
}

// onlyKilled is err if the program was killed. That is no answer, unlike one that
// is not there or finds no NetworkManager.
func onlyKilled(err error) error {
	var ended *exec.ExitError
	if errors.As(err, &ended) && ended.ExitCode() < 0 {
		return err
	}
	return nil
}

// nmOf is NetworkManager's profile for an interface that it runs: the active
// one, or after it gave up, as without a DHCP server, the one that it would
// start. The second result is false where it does not run the interface, or is
// not there.
func (h Helper) nmOf(ctx context.Context, iface string) (nm, bool, error) {
	found, err := h.device(ctx, iface)
	if err != nil || !found.managed {
		return nm{}, false, err
	}
	profiles, err := h.profiles(ctx)
	if err != nil {
		return nm{}, false, err
	}
	id := found.active
	if id == "" && len(found.fit) > 0 {
		id = slices.MaxFunc(found.fit, func(a, b string) int { return profiles[a].preferred(profiles[b]) })
	}
	return nm{h: h, iface: iface, active: found.active, uuid: id, path: profiles[id].path}, true, nil
}

// onDHCP reports whether the system's profile uses DHCP.
func (n nm) onDHCP(context.Context) (bool, error) {
	path, err := n.source()
	if err != nil {
		return false, err
	}
	profile, _, err := n.h.systemProfile(path)
	return profile.get("ipv4", "method") == "auto", err
}
