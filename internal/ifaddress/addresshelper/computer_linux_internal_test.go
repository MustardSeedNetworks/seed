// SPDX-License-Identifier: BUSL-1.1

//go:build linux

package addresshelper

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/ifaddress"
)

// done is the code of a request that was carried out.
const done ifaddress.CodeError = ""

const (
	systemFile    = "/run/systemd/network/10-netplan-eth0.network"
	systemProfile = nmEtc + "/office.nmconnection"
	officeUUID    = "11111111-2222-3333-4444-555555555555"

	dhcpFile    = "[Match]\nName=eth0\n\n[Network]\nDHCP=yes\nAddress=fd00::5/64\n"
	dhcpProfile = "[connection]\nid=office\nuuid=" + officeUUID + "\ntype=ethernet\ntimestamp=17\n\n" +
		"[802-1x]\neap=peap;\nidentity=someone\npassword=in-the-file\n\n" +
		"[ipv4]\nmethod=auto\nroute1=10.9.0.0/16,10.0.0.1\n\n[ipv6]\nmethod=auto\n"
)

// computer has one interface, eth0, which one of the managers runs. It applies
// the files as the managers do: systemd-networkd prefers those under /etc,
// NetworkManager those under /run.
type computer struct {
	// mu is around what two requests at once change. The helper's own lock is on a
	// file, which the race detector does not know.
	mu        sync.Mutex
	t         *testing.T
	dir       string
	manager   string
	ran       []string
	broken    string // the start of a command that fails
	failure   error  // of that command, if it matters
	version   string // of systemd-networkd
	full      bool   // /run has no room for the file of a lease
	hardware  string
	approved  bool
	missing   bool     // the interface is gone
	stopped   bool     // the manager does not run
	deaf      bool     // the manager takes files and does nothing
	noDHCP    bool     // no server answers
	auto      bool     // NetworkManager starts a profile by itself after a reload
	metric    *int     // for a new route
	own       *int     // the present route's
	address   string   // of the kernel
	other     string   // the address of another interface, eth1
	active    string   // NetworkManager's profile
	fit       []string // the profiles that it could start
	uptime    time.Duration
	meanwhile func()        // happens between the two looks
	started   time.Duration // when the timer started, zero without one
}

func managers(t *testing.T, test func(t *testing.T, c *computer, h Helper)) {
	t.Helper()
	for _, manager := range []string{"systemd-networkd", "NetworkManager"} {
		t.Run(manager, func(t *testing.T) {
			t.Parallel()
			c, h := newComputer(t, manager)
			test(t, c, h)
		})
	}
}

func newComputer(t *testing.T, manager string) (*computer, Helper) {
	t.Helper()
	c := &computer{
		version: "systemd 255 (255.4-1ubuntu8)",
		t:       t, dir: t.TempDir(), manager: manager, hardware: "02:00:00:00:00:01", approved: true,
		uptime: time.Hour, active: officeUUID,
	}
	if c.networkd() {
		c.put(systemFile, dhcpFile)
		c.put("/run/systemd/netif/links/7", "ADMIN_STATE=configured\nNETWORK_FILE="+systemFile+"\n")
	} else {
		c.put(systemProfile, dhcpProfile)
	}
	return c, Helper{
		Run:      c.run,
		Index:    func(iface string) (int, bool) { return 7, iface == "eth0" && !c.missing },
		Hardware: func(string) (string, error) { return c.hardware, nil },
		HasAddress: func(iface string, a netip.Addr) bool {
			c.mu.Lock()
			defer c.mu.Unlock()
			has := map[string]string{"eth0": c.address, "eth1": c.other}[iface]
			return has == a.String() || has != "" && !a.IsValid()
		},
		Metric:    func(string) (*int, error) { return c.metric, nil },
		OwnMetric: func(string) (*int, error) { return c.own, nil },
		Place:     func(string) (*int, error) { return c.metric, nil },
		Approved:  func(string) (bool, error) { return c.approved, nil },
		Wait: func(context.Context) {
			if c.meanwhile != nil {
				c.meanwhile()
			}
		},
		Uptime: func() (time.Duration, error) { return c.uptime, nil },
		prefix: c.dir,
		owner:  os.Getuid(),
	}
}

func (c *computer) networkd() bool { return c.manager == "systemd-networkd" }

func (c *computer) put(path, text string) {
	c.t.Helper()
	path = filepath.Join(c.dir, path)
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(text), 0o600)); err != nil {
		c.t.Fatal(err)
	}
}

// text is the file's, empty without one.
func (c *computer) text(path string) string {
	text, err := os.ReadFile(filepath.Join(c.dir, path))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		c.t.Fatal(err)
	}
	return string(text)
}

// places are the helper's files for eth0.
func (c *computer) places(h Helper) places {
	if c.networkd() {
		return networkd{h: h, iface: "eth0", base: filepath.Base(systemFile)}.places()
	}
	return nm{h: h, iface: "eth0"}.places()
}

// restart is the computer's: /run starts empty but for what netplan writes.
func (c *computer) restart() {
	for _, dir := range []string{"/run/seed-interface", nmRun, "/run/systemd/network/10-netplan-eth0.network.d"} {
		if err := os.RemoveAll(filepath.Join(c.dir, dir)); err != nil {
			c.t.Fatal(err)
		}
	}
	c.started = 0
}

func (c *computer) run(_ context.Context, name string, args ...string) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	command := name + " " + strings.Join(args, " ")
	c.ran = append(c.ran, command)
	if c.broken != "" && strings.HasPrefix(command, c.broken) {
		return "", cmp.Or(c.failure, fmt.Errorf("%s: does not work", command))
	}
	switch {
	case name == "systemd-analyze":
		return c.catConfig(), nil
	case name == "systemctl":
		return c.systemctl(command), nil
	case c.stopped:
		return "", fmt.Errorf("%s is not running", c.manager)
	case command == "networkctl --version":
		return c.version + "\n+PAM +AUDIT\n", nil
	case strings.HasPrefix(command, "networkctl rel"), strings.HasPrefix(command, "networkctl rec"):
		c.apply(c.first())
		return "", nil
	case strings.HasPrefix(command, "nmcli") && c.networkd():
		return "", errors.New("nmcli: not found")
	case strings.Contains(command, "device show"):
		if c.active == "" {
			var b strings.Builder
			b.WriteString("GENERAL.STATE:30 (disconnected)\nGENERAL.CON-UUID:\n")
			for i, id := range c.fit {
				fmt.Fprintf(&b, "CONNECTIONS.AVAILABLE-CONNECTIONS[%d]:%s | Some name\n", i+1, id)
			}
			return b.String(), nil
		}
		return "GENERAL.STATE:100 (connected)\nGENERAL.CON-UUID:" + c.active + "\n", nil
	case strings.Contains(command, "connection show"):
		return c.profiles(), nil
	case strings.Contains(command, "connection up"):
		c.active = args[slices.Index(args, "uuid")+1]
		if c.active == ownUUID("eth0") {
			c.apply(c.first())
		} else {
			c.apply("")
			if c.noDHCP {
				c.active = ""
				return "", errors.New("no address in time")
			}
		}
	case strings.Contains(command, "connection reload"):
		c.reload()
	case strings.Contains(command, "device connect"):
		c.active = "stored"
		c.apply("")
		if c.noDHCP {
			return "", errors.New("no address in time")
		}
	}
	return "", nil
}

// reload ends the connection whose profile is gone.
func (c *computer) reload() {
	if c.active == ownUUID("eth0") && c.first() == "" {
		c.active, c.address = "", ""
		if c.auto {
			c.active = "stored"
		}
	}
}

// first is the text of the helper's file that the manager takes.
func (c *computer) first() string {
	order := []string{"/run", "/etc"}
	if c.networkd() {
		slices.Reverse(order)
	}
	file := "/NetworkManager/system-connections/seed-eth0.nmconnection"
	if c.networkd() {
		file = "/systemd/network/10-netplan-eth0.network.d/90-seed.conf"
	}
	for _, dir := range order {
		if text := c.text(dir + file); text != "" {
			return text
		}
	}
	return ""
}

func (c *computer) apply(text string) {
	if c.deaf && text != "" {
		return
	}
	const lease = "/run/systemd/netif/leases/7"
	if err := os.RemoveAll(filepath.Join(c.dir, lease)); err != nil {
		c.t.Fatal(err)
	}
	if text == "" && !c.noDHCP && !c.full {
		c.put(lease, "")
	}
	c.address = "10.0.0.100"
	if c.noDHCP {
		c.address = ""
	}
	if address := addressOf(file{marks: marksOf(text)}); address.IsValid() {
		c.address = address.Addr().String()
	}
}

func (c *computer) catConfig() string {
	var b strings.Builder
	for _, path := range []string{systemFile, "/etc/systemd/network/10-netplan-eth0.network.d/50-admin.conf"} {
		if text := c.text(path); text != "" {
			b.WriteString("# " + path + "\n" + text)
		}
	}
	if text := c.first(); text != "" {
		b.WriteString("# /etc/systemd/network/10-netplan-eth0.network.d/90-seed.conf\n" + text)
	}
	return b.String()
}

func (c *computer) profiles() string {
	var b strings.Builder
	for _, dir := range []string{nmEtc, nmRun} {
		entries, _ := os.ReadDir(filepath.Join(c.dir, dir))
		for _, e := range entries {
			p := parseKeyfile(c.text(filepath.Join(dir, e.Name())))
			fmt.Fprintf(
				&b,
				"%s:%s:%s:%s:%s\n",
				p.get("connection", "uuid"),
				cmp.Or(
					p.get("connection", "autoconnect"),
					"yes",
				),
				cmp.Or(p.get("connection", "autoconnect-priority"), "0"),
				cmp.Or(p.get("connection", "timestamp"), "0"),
				filepath.Join(dir, e.Name()),
			)
		}
	}
	return b.String()
}

func (c *computer) systemctl(command string) string {
	switch strings.Replace(command, "--no-block ", "", 1) {
	case "systemctl restart " + revertTimer("eth0"):
		c.started = c.uptime
	case "systemctl stop " + revertTimer("eth0"):
		c.started = 0
	}
	if strings.HasSuffix(command, c.manager+".service") {
		if c.stopped {
			return "inactive\n"
		}
		return "active\n"
	}
	if !strings.HasPrefix(command, "systemctl show") {
		return ""
	}
	if c.started == 0 {
		return "0\ninactive\n"
	}
	return fmt.Sprintf("%d\nactive\n", c.started.Microseconds())
}

func set(address string) ifaddress.Request {
	return ifaddress.Request{
		Op: ifaddress.Set, Interface: "eth0", Address: netip.MustParsePrefix(address),
		Gateway: netip.MustParseAddr("10.0.0.1"),
	}
}

func ask(op ifaddress.Op) ifaddress.Request { return ifaddress.Request{Op: op, Interface: "eth0"} }

func keep(address string) ifaddress.Request {
	return ifaddress.Request{Op: ifaddress.Keep, Interface: "eth0", Address: netip.MustParsePrefix(address)}
}

// must carries out a request and compares the outcome.
func must(t *testing.T, h Helper, r ifaddress.Request, want ifaddress.CodeError) ifaddress.State {
	t.Helper()
	answer, err := h.Do(t.Context(), r)
	if answer.Code != want {
		t.Fatalf("%s %s: %s (%v), want %s", r.Op, r.Address, answer.Code, err, want)
	}
	return answer.State
}
