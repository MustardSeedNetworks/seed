// SPDX-License-Identifier: BUSL-1.1

//go:build linux

package addresshelper

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/ifaddress"
)

func TestATrialGoesBack(t *testing.T) {
	t.Parallel()
	managers(t, func(t *testing.T, c *computer, h Helper) {
		state := must(t, h, set("10.0.0.5/24"), done)
		if !state.OnTrial || state.Kept || state.SecondsLeft != 300 || c.address != "10.0.0.5" {
			t.Fatalf("after set: %+v, address %s", state, c.address)
		}
		if i, j := find(
			c.ran,
			"systemctl restart",
		), max(
			find(c.ran, "networkctl reload"),
			find(c.ran, "nmcli --wait"),
		); i > j {
			t.Errorf("the timer started after the change: %q", c.ran)
		}
		must(t, h, set("10.0.0.6/24"), ifaddress.ErrTrialRunning)
		must(t, h, ask(ifaddress.DHCP), ifaddress.ErrTrialRunning)

		if err := h.Back(t.Context(), "eth0"); err != nil {
			t.Fatal(err)
		}
		if state = must(t, h, ask(ifaddress.Status), done); state.OnTrial || c.address != "10.0.0.100" {
			t.Errorf("after going back: %+v, address %s", state, c.address)
		}
		must(t, h, keep("10.0.0.5/24"), ifaddress.ErrNoTrial)
	})
}

func find(ran []string, start string) int {
	for i, command := range ran {
		if strings.HasPrefix(command, start) {
			return i
		}
	}
	return -1
}

func TestAKeptAddressStays(t *testing.T) {
	t.Parallel()
	managers(t, func(t *testing.T, c *computer, h Helper) {
		must(t, h, set("10.0.0.5/24"), done)
		must(t, h, keep("10.0.0.6/24"), ifaddress.ErrNoTrial)
		c.ran = nil
		if state := must(t, h, keep("10.0.0.5/24"), done); state.OnTrial || !state.Kept {
			t.Fatalf("after keep: %+v", state)
		}
		if ran := strings.Join(c.ran, "\n"); strings.Contains(ran, "networkctl") || strings.Contains(ran, " up ") ||
			strings.Contains(ran, "device connect") {
			t.Errorf("keep interrupts the connection:\n%s", ran)
		}
		if err := h.Back(t.Context(), "eth0"); err != nil || c.address != "10.0.0.5" {
			t.Fatalf("a late timer: %v, address %s", err, c.address)
		}
		c.restart()
		if removed, _, err := h.Check(t.Context()); err != nil || len(removed) > 0 {
			t.Fatalf("check after a restart: %v, %v", removed, err)
		}
		if at := c.places(h); c.text(at.kept) == "" || c.text(at.trial) != "" {
			t.Error("the address is not under /etc alone")
		}
		must(t, h, ask(ifaddress.Reset), done)
		if at := c.places(h); c.text(at.kept) != "" || c.address != "10.0.0.100" {
			t.Errorf("after reset: address %s, file %q", c.address, c.text(at.kept))
		}
	})
}

// Going back a moment too late must not cost the kept address.
func TestEndingATrial(t *testing.T) {
	t.Parallel()
	managers(t, func(t *testing.T, c *computer, h Helper) {
		must(t, h, ask(ifaddress.End), ifaddress.ErrNoTrial)
		must(t, h, set("10.0.0.5/24"), done)
		must(t, h, ask(ifaddress.End), done)
		if state := must(t, h, ask(ifaddress.Status), done); c.address != "10.0.0.100" || state.OnTrial || state.Kept {
			t.Errorf("nothing kept before: %s, %+v; want the system's own", c.address, state)
		}
		if !c.hasRun("stop " + revertTimer("eth0")) {
			t.Errorf("the timer still runs: %q", c.ran)
		}

		must(t, h, set("10.0.0.5/24"), done)
		must(t, h, keep("10.0.0.5/24"), done)
		must(t, h, set("10.0.0.6/24"), done)
		if err := h.Back(t.Context(), "eth0"); err != nil {
			t.Fatal(err)
		}
		must(t, h, ask(ifaddress.End), ifaddress.ErrNoTrial)
		if state := must(t, h, ask(ifaddress.Status), done); c.address != "10.0.0.5" || !state.Kept {
			t.Errorf("just after the end: %s, %+v; want the kept address", c.address, state)
		}
	})
}

func TestKeepingAndEndingAtOnce(t *testing.T) {
	t.Parallel()
	managers(t, func(t *testing.T, c *computer, h Helper) {
		for range 20 {
			must(t, h, set("10.0.0.5/24"), done)
			var kept, ended ifaddress.Reply
			var both sync.WaitGroup
			both.Go(func() { kept, _ = h.Do(t.Context(), keep("10.0.0.5/24")) })
			both.Go(func() { ended, _ = h.Do(t.Context(), ask(ifaddress.End)) })
			both.Wait()
			want, loser := "10.0.0.5", ended
			if kept.Code != "" {
				want, loser = "10.0.0.100", kept
			}
			if (kept.Code == "") == (ended.Code == "") || loser.Code != ifaddress.ErrNoTrial || c.address != want {
				t.Fatalf("keep %q, end %q, address %s", kept.Code, ended.Code, c.address)
			}
			if kept.Code == "" {
				must(t, h, ask(ifaddress.Reset), done)
			}
		}
	})
}

func TestATrialOverAKeptAddress(t *testing.T) {
	t.Parallel()
	for name, end := range map[string]func(t *testing.T, c *computer, h Helper){
		"nobody keeps it": func(t *testing.T, _ *computer, h Helper) {
			if err := h.Back(t.Context(), "eth0"); err != nil {
				t.Fatal(err)
			}
		},
		"someone goes back": func(t *testing.T, _ *computer, h Helper) {
			must(t, h, ask(ifaddress.End), done)
		},
		"the computer restarts": func(t *testing.T, c *computer, h Helper) {
			c.restart()
			if _, _, err := h.Check(t.Context()); err != nil {
				t.Fatal(err)
			}
			c.apply(c.first())
		},
	} {
		managers(t, func(t *testing.T, c *computer, h Helper) {
			must(t, h, set("10.0.0.5/24"), done)
			must(t, h, keep("10.0.0.5/24"), done)
			must(t, h, set("10.0.0.6/24"), done)
			if c.address != "10.0.0.6" {
				t.Fatalf("%s: on trial is %s", name, c.address)
			}
			end(t, c, h)
			state := must(t, h, ask(ifaddress.Status), done)
			if c.address != "10.0.0.5" || !state.Kept || state.Address.Addr().String() != "10.0.0.5" {
				t.Errorf("%s: %s, %+v; want the kept address", name, c.address, state)
			}
		})
	}
}

// The helper can be cut off after each file that it writes, and the computer can
// restart there.
func TestCutOffWithAKeptAddress(t *testing.T) {
	t.Parallel()
	const (
		head  = "# seed.interface=eth0\n# seed.source=10-netplan-eth0.network\n# seed.address="
		body  = "\n[Network]\nDHCP=no\nAddress="
		old   = head + "10.0.0.5/24" + body + "10.0.0.5/24\n"
		fresh = head + "10.0.0.6/24" + body + "10.0.0.6/24\n"
	)
	for name, tc := range map[string]struct {
		trial, kept, aside string
		want               string
	}{
		"set, the trial is written":    {fresh, old, "", "10.0.0.5"},
		"set, the kept one is aside":   {fresh, "", old, "10.0.0.5"},
		"back, the kept one is in":     {fresh, old, "", "10.0.0.5"},
		"keep, the new one is written": {fresh, fresh, old, "10.0.0.6"},
		"keep, the one aside is gone":  {fresh, fresh, "", "10.0.0.6"},
	} {
		for _, restart := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s, restart %t", name, restart), func(t *testing.T) {
				t.Parallel()
				c, h := newComputer(t, "systemd-networkd")
				at := c.places(h)
				files := map[string]string{at.trial: tc.trial, at.kept: tc.kept, at.aside: tc.aside}
				maps.DeleteFunc(files, func(_, text string) bool { return text == "" })
				for path, text := range files {
					c.put(path, text)
				}
				if err := endOfTrial(t, c, h, restart); err != nil {
					t.Fatal(err)
				}
				if c.apply(c.first()); c.address != tc.want || c.text(at.aside)+c.text(at.trial) != "" {
					t.Errorf("address %s, want %s; aside %q", c.address, tc.want, c.text(at.aside))
				}
			})
		}
	}
}

// endOfTrial is a restart of the computer, or the timer.
func endOfTrial(t *testing.T, c *computer, h Helper, restart bool) error {
	t.Helper()
	if !restart {
		return h.Back(t.Context(), "eth0")
	}
	c.restart()
	_, _, err := h.Check(t.Context())
	return err
}

const (
	automaticFile    = nmRun + "/Conexión cableada 1.nmconnection"
	automaticProfile = "[connection]\nid=Conexión cableada 1\nuuid=" + officeUUID + "\ntype=ethernet\n" +
		"autoconnect-priority=-999\ninterface-name=eth0\ntimestamp=1798233084\n\n[ethernet]\n\n" +
		"[ipv4]\nmethod=auto\n\n[ipv6]\naddr-gen-mode=default\nmethod=auto\n\n[proxy]\n\n" +
		"[.nmmeta]\nnm-generated=true\n"
)

// newAutomatic is a computer whose interface has only the profile that
// NetworkManager made, with this text.
func newAutomatic(t *testing.T, text string) (*computer, Helper) {
	t.Helper()
	c, h := newComputer(t, "NetworkManager")
	c.put(automaticFile, text)
	if err := os.Remove(filepath.Join(c.dir, systemProfile)); err != nil {
		t.Fatal(err)
	}
	return c, h
}

func TestTheAutomaticProfile(t *testing.T) {
	t.Parallel()
	for name, back := range map[string]func(ctx context.Context, h Helper) error{
		"reset": func(ctx context.Context, h Helper) error { return h.Reset(ctx, "eth0") },
		"the end of a trial": func(ctx context.Context, h Helper) error {
			at := nm{h: h, iface: "eth0"}.places()
			own, err := h.read(at.kept)
			return errors.Join(err, h.write(at.trial, own.text, at.mode), h.remove(at.kept), h.Back(ctx, "eth0"))
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c, h := newAutomatic(t, automaticProfile)
			must(t, h, set("10.0.0.5/24"), done)
			if text := c.text(c.places(h).trial); strings.Contains(text, "nmmeta") || strings.Contains(text, "-999") {
				t.Errorf("NetworkManager would drop the copy or prefer others:\n%s", text)
			}
			must(t, h, keep("10.0.0.5/24"), done)
			c.restart()
			if removed, _, err := h.Check(t.Context()); err != nil || len(removed) > 0 {
				t.Fatalf("it is always gone after a restart: removed %v, %v", removed, err)
			}
			if err := back(t.Context(), h); err != nil || c.address != "10.0.0.100" {
				t.Errorf("%v, address %q", err, c.address)
			}
		})
	}
}

func TestCutOffOnTheWayBack(t *testing.T) {
	t.Parallel()
	c, h := newAutomatic(t, automaticProfile)
	must(t, h, set("10.0.0.5/24"), done)
	must(t, h, keep("10.0.0.5/24"), done)
	c.restart()
	c.broken = "nmcli --wait 20 device connect"
	if err := h.Reset(t.Context(), "eth0"); err == nil {
		t.Error("reported as done, and the interface has no profile")
	}
	c.broken = ""
	if _, _, err := h.Check(t.Context()); err != nil || c.address != "10.0.0.100" {
		t.Errorf("the check did not repair it: %v, address %q", err, c.address)
	}
}

// A Wi-Fi card took 20 seconds in a test, for two rounds of looking for its network.
func TestWiFiHasMoreTimeToConnect(t *testing.T) {
	t.Parallel()
	c, h := newAutomatic(t, automaticProfile)
	must(t, h, set("10.0.0.5/24"), done)
	c.put("/sys/class/net/eth0/phy80211/index", "0\n")
	must(t, h, ask(ifaddress.Reset), done)
	for _, wait := range []string{"--wait 20 ", "--wait 45 "} {
		if find(c.ran, "nmcli "+wait) < 0 {
			t.Errorf("no %s in %q", wait, c.ran)
		}
	}
}

func TestNoLeaseAfterwards(t *testing.T) {
	t.Parallel()
	c, h := newComputer(t, "systemd-networkd")
	must(t, h, set("10.0.0.5/24"), done)
	c.noDHCP, c.other = true, "192.0.2.10"
	synctest.Test(t, func(t *testing.T) {
		if err := h.Back(t.Context(), "eth0"); !errors.Is(err, ifaddress.ErrNoAddress) {
			t.Errorf("going back: %v", err)
		}
	})
	if err := h.Back(t.Context(), "eth0"); err != nil {
		t.Errorf("it is tried for ever: %v", err)
	}

	c.noDHCP, c.full, c.other = false, true, "10.0.0.5"
	must(t, h, set("10.0.0.5/24"), done)
	must(t, h, ask(ifaddress.Reset), done)

	// A trial over a kept address: the trial's address is the one that goes.
	must(t, h, set("10.0.0.6/24"), done)
	must(t, h, keep("10.0.0.6/24"), done)
	must(t, h, set("10.0.0.5/24"), done)
	still := h
	still.HasAddress = func(_ string, a netip.Addr) bool { return !a.IsValid() || a.String() == "10.0.0.5" }
	synctest.Test(t, func(t *testing.T) {
		if answer, _ := still.Do(t.Context(), ask(ifaddress.Reset)); answer.Code != ifaddress.ErrNoAddress {
			t.Errorf("answered %+v before the address changed", answer)
		}
	})

	c.put(systemFile, "[Network]\nDHCP=ipv6\n")
	must(t, h, set("10.0.0.5/24"), done)
	must(t, h, ask(ifaddress.Reset), done)
}

func TestNoAddressAfterwards(t *testing.T) {
	t.Parallel()
	for _, auto := range []bool{true, false} {
		c, h := newAutomatic(t, automaticProfile)
		must(t, h, set("10.0.0.5/24"), done)
		must(t, h, keep("10.0.0.5/24"), done)
		c.restart()
		c.noDHCP, c.auto = true, auto
		synctest.Test(t, func(t *testing.T) {
			answer, _ := h.Do(t.Context(), ask(ifaddress.Reset))
			if answer.Code != ifaddress.ErrNoAddress || answer.State.OnTrial {
				t.Errorf("answered %+v", answer)
			}
		})
		if err := h.Back(t.Context(), "eth0"); err != nil {
			t.Errorf("it is tried for ever: %v", err)
		}
	}
}

// NetworkManager takes no profile that someone else could have written.
func TestAProfileThatIsNotRoots(t *testing.T) {
	t.Parallel()
	c, h := newAutomatic(t, automaticProfile)
	const theirs = nmEtc + "/theirs.nmconnection"
	c.put(theirs, "[connection]\nuuid=theirs\ntype=ethernet\n[ipv4]\nmethod=auto\n")
	if err := os.Chmod(filepath.Join(c.dir, theirs), 0o666); err != nil {
		t.Fatal(err)
	}
	must(t, h, set("10.0.0.5/24"), done)
	must(t, h, keep("10.0.0.5/24"), done)
}

func TestAProfileStoredLater(t *testing.T) {
	t.Parallel()
	const stored = "[connection]\nuuid=mine\ntype=ethernet\ninterface-name=eth0\n[ipv4]\nmethod=auto\n"
	for name, tc := range map[string]struct {
		path, text string
		goes       bool
	}{
		"for the interface":    {nmEtc + "/mine.nmconnection", stored, true},
		"by netplan":           {nmFromNetplan + "NM-mine.nmconnection", stored, true},
		"for any interface":    {nmEtc + "/mine.nmconnection", strings.Replace(stored, "interface-name=eth0\n", "", 1), true},
		"for the network card": {nmEtc + "/mine.nmconnection", strings.Replace(stored, "interface-name=eth0\n", "[ethernet]\nmac-address=02:00:00:00:00:01\n", 1), true},
		"for another card":     {nmEtc + "/mine.nmconnection", strings.Replace(stored, "interface-name=eth0\n", "[ethernet]\nmac-address=02:00:00:00:00:02\n", 1), false},
		"for another one":      {nmEtc + "/mine.nmconnection", strings.Replace(stored, "eth0", "eth1", 1), false},
		"for Wi-Fi":            {nmEtc + "/mine.nmconnection", strings.Replace(stored, "ethernet", "wifi", 1), false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c, h := newAutomatic(t, automaticProfile)
			must(t, h, set("10.0.0.5/24"), done)
			must(t, h, keep("10.0.0.5/24"), done)
			c.put(tc.path, tc.text)
			removed, _, err := h.Check(t.Context())
			if err != nil || len(removed) > 0 != tc.goes {
				t.Errorf("removed %v, %v; want it to go: %t", removed, err, tc.goes)
			}
		})
	}
}

// A profile can be stored while the automatic one still runs the interface.
func TestAProfileStoredBefore(t *testing.T) {
	t.Parallel()
	const (
		mine   = nmEtc + "/mine.nmconnection"
		stored = "[connection]\nuuid=mine\ntype=ethernet\n[ipv4]\nmethod=auto\n"
	)
	before := time.Now().Add(-time.Hour)
	for name, tc := range map[string]struct {
		then func(c *computer) error
		goes bool
	}{
		"left alone":  {func(*computer) error { return nil }, false},
		"saved again": {func(c *computer) error { c.put(mine, stored+"\n"); return nil }, false},
		"changed, with the old time": {func(c *computer) error {
			c.put(mine, stored+"dns=10.0.0.53;\n")
			return os.Chtimes(filepath.Join(c.dir, mine), before, before)
		}, true},
		"deleted": {func(c *computer) error { return os.Remove(filepath.Join(c.dir, mine)) }, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c, h := newAutomatic(t, automaticProfile)
			c.put(mine, stored)
			if err := os.Chtimes(filepath.Join(c.dir, mine), before, before); err != nil {
				t.Fatal(err)
			}
			must(t, h, set("10.0.0.5/24"), done)
			if err := tc.then(c); err != nil {
				t.Fatal(err)
			}
			if tc.goes {
				must(t, h, keep("10.0.0.5/24"), ifaddress.ErrSystemChanged)
				return
			}
			must(t, h, set("10.0.0.6/24"), ifaddress.ErrTrialRunning)
			must(t, h, keep("10.0.0.5/24"), done)
			if removed, _, err := h.Check(t.Context()); err != nil || len(removed) > 0 {
				t.Errorf("removed %v, %v", removed, err)
			}
			must(t, h, ask(ifaddress.Reset), done)
		})
	}
}

func TestOtherProfilesInMemoryAreRefused(t *testing.T) {
	t.Parallel()
	for name, change := range map[string][2]string{
		"not made by NetworkManager": {"nm-generated=true", "nm-generated=false"},
		"802.1X":                     {"[proxy]", "[802-1x]\neap=peap;\n"},
		"a route":                    {"[ipv4]", "[ipv4]\nroute1=10.9.0.0/16"},
		"a DNS server":               {"[ipv4]", "[ipv4]\ndns=10.0.0.53;"},
		"a hardware address":         {"[ethernet]", "[ethernet]\ncloned-mac-address=random"},
		"volatile":                   {"[.nmmeta]", "[.nmmeta]\nvolatile=true"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, h := newAutomatic(t, strings.Replace(automaticProfile, change[0], change[1], 1))
			must(t, h, set("10.0.0.5/24"), ifaddress.ErrNotStored)
		})
	}
}

func TestAChangeThatFailsIsUndone(t *testing.T) {
	t.Parallel()
	managers(t, func(t *testing.T, c *computer, h Helper) {
		c.broken = "nmcli connection load"
		if c.networkd() {
			c.broken = ""
			c.deaf = true
		}
		synctest.Test(t, func(t *testing.T) { must(t, h, set("10.0.0.5/24"), ifaddress.ErrUndone) })
		if at := c.places(h); c.text(at.trial) != "" || c.address != "10.0.0.100" {
			t.Errorf("address %s, file %q", c.address, c.text(at.trial))
		}
	})
}

func TestGoingBackIsTriedAgain(t *testing.T) {
	t.Parallel()
	managers(t, func(t *testing.T, c *computer, h Helper) {
		must(t, h, set("10.0.0.5/24"), done)
		c.broken, c.started = "nmcli connection reload", 0
		if c.networkd() {
			c.broken = "networkctl reload"
		}
		if err := h.Back(t.Context(), "eth0"); err == nil {
			t.Fatal("going back worked without the manager")
		}
		if state := must(t, h, ask(ifaddress.Status), done); !state.OnTrial || state.SecondsLeft != 0 {
			t.Errorf("not back yet, but shown as %+v", state)
		}
		c.broken = ""
		if err := h.Back(t.Context(), "eth0"); err != nil || c.address != "10.0.0.100" {
			t.Fatalf("second time: %v, address %s", err, c.address)
		}
		if state := must(t, h, ask(ifaddress.Status), done); state.OnTrial {
			t.Errorf("back, but shown as %+v", state)
		}
	})
}

func TestTheSystemsConfigurationWins(t *testing.T) {
	t.Parallel()
	const kept = "10.0.0.5/24"
	for name, tc := range map[string]struct {
		manager string
		change  func(c *computer)
		goes    bool
	}{
		"networkd, a fixed address": {
			"systemd-networkd", func(c *computer) { c.put(systemFile, dhcpFile+"Address=10.0.0.9/24\n") }, true,
		},
		"networkd, a fixed address in a drop-in": {"systemd-networkd", func(c *computer) {
			c.put("/etc/systemd/network/10-netplan-eth0.network.d/50-admin.conf", "[Address]\nAddress=10.0.0.9/24\n")
		}, true},
		"networkd, something else": {
			"systemd-networkd", func(c *computer) { c.put(systemFile, "# new\n"+dhcpFile+"MulticastDNS=yes\n") }, false,
		},
		"networkd, another file applies": {"systemd-networkd", func(c *computer) {
			c.put("/run/systemd/netif/links/7", "ADMIN_STATE=configured\nNETWORK_FILE=/etc/systemd/network/05-new.network\n")
		}, true},
		"NetworkManager, another password": {"NetworkManager", func(c *computer) {
			c.put(systemProfile, strings.Replace(dhcpProfile, "in-the-file", "new", 1))
		}, true},
		"NetworkManager, another order and time": {"NetworkManager", func(c *computer) {
			parts := strings.Split(strings.Replace(dhcpProfile, "=17", "=18", 1), "\n\n")
			c.put(systemProfile, "# new\n"+strings.Join([]string{parts[2], parts[3], parts[1], parts[0]}, "\n\n"))
		}, false},
		"NetworkManager, the profile is gone": {"NetworkManager", func(c *computer) {
			if err := os.Remove(filepath.Join(c.dir, systemProfile)); err != nil {
				c.t.Fatal(err)
			}
		}, true},
		"NetworkManager, another profile runs it": {
			"NetworkManager", func(c *computer) { c.active = officeUUID }, true,
		},
		"another network card":  {"NetworkManager", func(c *computer) { c.hardware = "02:00:00:00:00:02" }, true},
		"the interface is gone": {"NetworkManager", func(c *computer) { c.missing = true }, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c, h := newComputer(t, tc.manager)
			must(t, h, set(kept), done)
			must(t, h, keep(kept), done)
			tc.change(c)
			removed, _, err := h.Check(t.Context())
			if err != nil || len(removed) > 0 != tc.goes {
				t.Fatalf("removed %v, %v; want it to go: %t", removed, err, tc.goes)
			}
			state := must(t, h, ask(ifaddress.Status), done)
			if state.Kept == tc.goes || state.Removed != tc.goes {
				t.Errorf("shown as %+v", state)
			}
		})
	}
}

func TestTheCheckAtTheStartNeedsNoManager(t *testing.T) {
	t.Parallel()
	managers(t, func(t *testing.T, c *computer, h Helper) {
		must(t, h, set("10.0.0.5/24"), done)
		must(t, h, keep("10.0.0.5/24"), done)
		c.restart()
		c.stopped = true
		c.put("/run/systemd/netif/links/7", "")
		if removed, _, err := h.Check(t.Context()); err != nil || len(removed) > 0 {
			t.Errorf("nothing changed: removed %v, %v", removed, err)
		}

		// The kernel's first name, before udev gave the card its own.
		c.hardware = "02:00:00:00:00:02"
		if removed, _, err := h.Check(t.Context()); err != nil || len(removed) > 0 {
			t.Errorf("too early to tell: removed %v, %v", removed, err)
		}
		c.stopped = false
		if c.networkd() {
			c.put("/run/systemd/netif/links/7", "ADMIN_STATE=configured\nNETWORK_FILE="+systemFile+"\n")
		}
		if removed, _, err := h.Check(t.Context()); err != nil || len(removed) != 1 || c.text(c.places(h).kept) != "" {
			t.Errorf("another card: removed %v, %v, file %q", removed, err, c.text(c.places(h).kept))
		}
		if state := must(t, h, ask(ifaddress.Status), done); !state.Removed || state.OnTrial {
			t.Errorf("shown as %+v", state)
		}
	})
}

func TestRefusedBeforeAnyChange(t *testing.T) {
	t.Parallel()
	const fixedProfile = "[connection]\ntype=ethernet\n[ipv4]\nmethod=manual\naddress1=10.0.0.9/24\n"
	for name, tc := range map[string]struct {
		manager string
		change  func(c *computer)
		request ifaddress.Request
		want    ifaddress.CodeError
	}{
		"not approved": {"NetworkManager", func(c *computer) { c.approved = false }, set("10.0.0.5/24"), ifaddress.ErrNotApproved},
		"no interface": {"NetworkManager", func(c *computer) { c.missing = true }, set("10.0.0.5/24"), ifaddress.ErrNotFound},
		"no manager": {"systemd-networkd", func(c *computer) {
			c.put("/run/systemd/netif/links/7", "ADMIN_STATE=unmanaged\n")
		}, set("10.0.0.5/24"), ifaddress.ErrNoManager},
		"networkd has a fixed address": {"systemd-networkd", func(c *computer) {
			c.put(systemFile, dhcpFile+"Address=10.0.0.9/24\n")
		}, set("10.0.0.5/24"), ifaddress.ErrFixedBySystem},
		"an old networkd": {"systemd-networkd", func(c *computer) {
			c.version = "systemd 249 (249.11-0ubuntu3.23)"
		}, set("10.0.0.5/24"), ifaddress.ErrOldNetworkd},
		"nmcli is killed": {"NetworkManager", func(c *computer) {
			c.broken = "nmcli" // as the units' filter does
			c.failure = exec.CommandContext(c.t.Context(), "sh", "-c", "kill -SYS $$").Run()
		}, set("10.0.0.5/24"), ifaddress.ErrFailed},
		"networkd has no DHCP": {"systemd-networkd", func(c *computer) {
			c.put(systemFile, "[Network]\nAddress=10.0.0.9/24\n")
		}, ask(ifaddress.DHCP), ifaddress.ErrFixedBySystem},
		"networkd has neither": {"systemd-networkd", func(c *computer) {
			c.put(systemFile, "[Network]\nIPv6AcceptRA=yes\n")
		}, ask(ifaddress.DHCP), ifaddress.ErrNoDHCP},
		"a password with the user": {"NetworkManager", func(c *computer) {
			c.put(systemProfile, strings.Replace(dhcpProfile, "password=in-the-file", "password-flags=1", 1))
		}, set("10.0.0.5/24"), ifaddress.ErrSecretElsewhere},
		"a bridge": {"NetworkManager", func(c *computer) {
			c.put(systemProfile, strings.Replace(dhcpProfile, "type=ethernet", "type=bridge", 1))
		}, set("10.0.0.5/24"), ifaddress.ErrUnsupported},
		"a profile in memory": {"NetworkManager", func(c *computer) {
			c.put(nmRun+"/Wired connection 1.nmconnection", strings.Replace(dhcpProfile, officeUUID, "a", 1))
			c.active = "a"
		}, set("10.0.0.5/24"), ifaddress.ErrNotStored},
		"a file of someone else": {"NetworkManager", func(c *computer) {
			c.put(nmRun+"/seed-eth0.nmconnection", fixedProfile)
		}, set("10.0.0.5/24"), ifaddress.ErrFailed},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c, h := newComputer(t, tc.manager)
			tc.change(c)
			other := c.text(nmRun + "/seed-eth0.nmconnection")
			must(t, h, tc.request, tc.want)
			if at := c.places(h); c.text(at.trial) != other || c.text(at.kept) != "" {
				t.Error("a file was written")
			}
			if i := find(c.ran, "networkctl re"); i >= 0 {
				t.Errorf("ran %s", c.ran[i])
			}
		})
	}
}

func TestDHCPWithNetworkManager(t *testing.T) {
	t.Parallel()
	c, h := newComputer(t, "NetworkManager")
	c.put(systemProfile, strings.Replace(dhcpProfile, "method=auto\nroute1",
		"method=manual\naddress1=10.0.0.9/24,10.0.0.1\ndns=10.0.0.53;\nroute1", 1))
	if state := must(t, h, ask(ifaddress.DHCP), done); !state.OnTrial {
		t.Fatalf("not on trial: %+v", state)
	}
	own := parseKeyfile(c.text(c.places(h).trial))
	if own.get("ipv4", "method") != "auto" || own.get("ipv4", "address1")+own.get("ipv4", "dns") != "" ||
		own.get("ipv4", "route1") == "" {
		t.Errorf("the profile on trial is\n%s", own)
	}
	if state := must(t, h, ifaddress.Request{Op: ifaddress.Keep, Interface: "eth0"}, done); !state.Kept {
		t.Errorf("not kept: %+v", state)
	}
}

func TestWhatTheHelperWrites(t *testing.T) {
	t.Parallel()
	metric := 601
	request := set("10.0.0.5/24")
	request.DNS = append(request.DNS, request.Gateway)

	c, h := newComputer(t, "systemd-networkd")
	c.metric = &metric
	must(t, h, request, done)
	const wantFile = "\n[Network]\nDHCP=ipv6\nAddress=10.0.0.5/24\nDNS=\nDNS=10.0.0.1\n\n[Route]\nGateway=10.0.0.1\nMetric=601\n"
	if text := c.text(c.places(h).trial); !strings.HasSuffix(text, wantFile) {
		t.Errorf("the drop-in is\n%s", text)
	}

	own := 500
	for want, c := range map[string]*computer{
		"Metric=500\n":  {own: &own, metric: &metric},
		"Metric=1024\n": {},
	} {
		on, helper := newComputer(t, "systemd-networkd")
		on.own, on.metric = c.own, c.metric
		must(t, helper, request, done)
		if text := on.text(on.places(helper).trial); !strings.HasSuffix(text, want) {
			t.Errorf("want %q in\n%s", want, text)
		}
	}

	c, h = newComputer(t, "NetworkManager")
	c.metric = &metric
	must(t, h, request, done)
	info, err := os.Stat(filepath.Join(c.dir, c.places(h).trial))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v, %v; the profile has a password", info.Mode(), err)
	}
	profile := parseKeyfile(c.text(c.places(h).trial))
	for _, want := range [][3]string{
		{"connection", "uuid", ownUUID("eth0")},
		{"connection", "timestamp", ""},
		{"802-1x", "password", "in-the-file"},
		{"ipv4", "method", "manual"},
		{"ipv4", "address1", "10.0.0.5/24,10.0.0.1"},
		{"ipv4", "dns", "10.0.0.1;"},
		{"ipv4", "route1", "10.9.0.0/16,10.0.0.1"},
		{"ipv4", "route-metric", "601"},
		{"ipv6", "method", "auto"},
	} {
		if got := profile.get(want[0], want[1]); got != want[2] {
			t.Errorf("[%s] %s is %q, want %q", want[0], want[1], got, want[2])
		}
	}
	must(t, h, ask(ifaddress.Reset), done)
	if note := c.text(notesDir + "/eth0.back"); note != "" {
		t.Errorf("left behind: %s", note)
	}
}

func TestWithoutHardwareAddressOrApproval(t *testing.T) {
	t.Parallel()
	managers(t, func(t *testing.T, c *computer, h Helper) {
		c.hardware = ""
		if state := must(t, h, set("10.0.0.5/24"), done); state.CanKeep {
			t.Error("shown as one that can be kept")
		}
		must(t, h, keep("10.0.0.5/24"), ifaddress.ErrNoHardware)

		c.approved = false
		must(t, h, ask(ifaddress.Reset), ifaddress.ErrNotApproved)
		if err := h.Back(t.Context(), "eth0"); err != nil || c.address != "10.0.0.100" {
			t.Errorf("a trial without its approval: %v, address %s", err, c.address)
		}
	})
}

func TestResetWithoutTheInterface(t *testing.T) {
	t.Parallel()
	managers(t, func(t *testing.T, c *computer, h Helper) {
		must(t, h, set("10.0.0.5/24"), done)
		must(t, h, keep("10.0.0.5/24"), done)
		c.missing = true
		if names, err := h.Interfaces(); err != nil || len(names) != 1 {
			t.Fatalf("interfaces %v, %v", names, err)
		}
		if err := h.Reset(t.Context(), "eth0"); err != nil || c.text(c.places(h).kept) != "" {
			t.Errorf("%v, file %q", err, c.text(c.places(h).kept))
		}
	})
}

func TestTheTimeLeft(t *testing.T) {
	t.Parallel()
	c, h := newComputer(t, "NetworkManager")
	must(t, h, set("10.0.0.5/24"), done)
	c.uptime += time.Minute
	if state := must(t, h, ask(ifaddress.Status), done); state.SecondsLeft != 240 {
		t.Errorf("%d seconds left, want 240", state.SecondsLeft)
	}
}

func TestAProfileThatOthersCanChange(t *testing.T) {
	t.Parallel()
	c, h := newComputer(t, "NetworkManager")
	if err := os.Chmod(filepath.Join(c.dir, systemProfile), 0o620); err != nil {
		t.Fatal(err)
	}
	must(t, h, set("10.0.0.5/24"), ifaddress.ErrFailed)
}

func TestFilesOfOthersStay(t *testing.T) {
	t.Parallel()
	c, h := newComputer(t, "systemd-networkd")
	at := c.places(h)
	c.put("/elsewhere", "[Network]\n")
	if err := os.MkdirAll(filepath.Join(c.dir, filepath.Dir(at.trial)), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(c.dir, "/elsewhere"), filepath.Join(c.dir, at.trial)); err != nil {
		t.Fatal(err)
	}
	if err := h.write(at.trial, "x", networkdMode); err == nil || c.text("/elsewhere") != "[Network]\n" {
		t.Errorf("a link was followed: %v", err)
	}
	if err := os.Chmod(filepath.Join(c.dir, "/etc"), 0o777); err == nil {
		t.Fatal("no /etc expected yet")
	}
	c.put("/etc/systemd/network/x", "")
	if err := os.Chmod(filepath.Join(c.dir, "/etc/systemd"), 0o777); err != nil {
		t.Fatal(err)
	}
	if err := h.write(at.kept, "x", networkdMode); err == nil {
		t.Error("wrote below a directory that everyone can write to")
	}
}
