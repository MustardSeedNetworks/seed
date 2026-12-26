// SPDX-License-Identifier: BUSL-1.1

package addresshelper

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// keyfile is a stored profile of NetworkManager, in the order of the file.
type keyfile []section

type section struct {
	name string
	keys []entry
}

// nmMeta is what NetworkManager notes in a profile under /run.
const nmMeta = ".nmmeta"

type entry struct{ key, value string }

// shortName is what NetworkManager writes for the older names, so that a file
// written again compares as the same.
func shortName(name string) string {
	switch name {
	case "802-3-ethernet":
		return "ethernet"
	case "802-11-wireless":
		return "wifi"
	case "802-11-wireless-security":
		return "wifi-security"
	}
	return name
}

// formatSpace does not count before a line or a value, and before or after a
// key. After a value it does: a password can end in a space.
const formatSpace = " \t"

func parseKeyfile(text string) keyfile {
	var k keyfile
	for line := range strings.Lines(text) {
		line = strings.TrimLeft(strings.TrimRight(line, "\r\n"), formatSpace)
		if line == "" || line[0] == '#' {
			continue
		}
		if group := strings.TrimRight(line, formatSpace); group[0] == '[' && group[len(group)-1] == ']' {
			k = append(k, section{name: shortName(group[1 : len(group)-1])})
			continue
		}
		if key, value, ok := strings.Cut(line, "="); ok && len(k) > 0 {
			last := &k[len(k)-1]
			last.keys = append(last.keys, entry{
				strings.TrimRight(key, formatSpace), strings.TrimLeft(value, formatSpace),
			})
		}
	}
	return k
}

func (k keyfile) get(name, key string) string {
	for _, s := range k {
		for _, e := range s.keys {
			if s.name == name && e.key == key {
				return e.value
			}
		}
	}
	return ""
}

// settings is the same for two files that say the same: neither the order nor
// comments nor the time of the last use count.
func (k keyfile) settings() string {
	var lines []string
	for _, s := range k {
		for _, e := range s.keys {
			if s.name != "connection" || e.key != "timestamp" {
				lines = append(lines, strconv.Quote(s.name)+strconv.Quote(e.key)+strconv.Quote(e.value))
			}
		}
	}
	slices.Sort(lines)
	sum := sha256.Sum256([]byte(strings.Join(lines, "\n")))
	return hex.EncodeToString(sum[:])
}

// secretElsewhere reports a password that is not in the file, because a program
// of the user holds it or it is asked for each time.
func (k keyfile) secretElsewhere() bool {
	const agentOwned, notSaved = 1, 2
	for _, s := range k {
		for _, e := range s.keys {
			if !strings.HasSuffix(e.key, "-flags") || e.key == "phase1-auth-flags" {
				continue
			}
			if flags, err := strconv.Atoi(e.value); err != nil || flags&(agentOwned|notSaved) != 0 {
				return true
			}
		}
	}
	return false
}

// automatic reports the profile that NetworkManager makes by itself for a wired
// interface without one: plain DHCP, with nothing that anyone set. Its name is
// in the system's language and it is gone after the next start.
func (k keyfile) automatic() bool {
	if k.get(nmMeta, "nm-generated") != "true" || k.get("connection", "type") != "ethernet" ||
		k.get("ipv4", "method") != "auto" || k.get("ipv6", "method") != "auto" {
		return false
	}
	return !slices.ContainsFunc(k, func(s section) bool {
		return slices.ContainsFunc(s.keys, func(e entry) bool {
			switch s.name {
			case "connection":
				return !slices.Contains([]string{
					"id", "uuid", "type", "autoconnect-priority", "interface-name", "timestamp",
				}, e.key)
			case nmMeta:
				return e.key != "nm-generated"
			case "ipv4":
				return e.key != "method"
			case "ipv6":
				return e.key != "method" && e.key != "addr-gen-mode"
			}
			return true
		})
	})
}

// fits reports whether a wired profile is for the interface: by its name, its
// hardware address, or because it names neither.
func (k keyfile) fits(iface, hardware string) bool {
	name, address := k.get("connection", "interface-name"), k.get("ethernet", "mac-address")
	return shortName(k.get("connection", "type")) == "ethernet" &&
		(name == "" || name == iface) && (address == "" || strings.EqualFold(address, hardware))
}

// with replaces the keys of a section for which drop is true by the given ones.
func (k keyfile) with(name string, drop func(key string) bool, add ...entry) keyfile {
	k = slices.Clone(k)
	i := slices.IndexFunc(k, func(s section) bool { return s.name == name })
	if i < 0 {
		return append(k, section{name: name, keys: add})
	}
	kept := slices.DeleteFunc(slices.Clone(k[i].keys), func(e entry) bool { return drop(e.key) })
	k[i].keys = slices.Concat(kept, add)
	return k
}

func (k keyfile) String() string {
	var b strings.Builder
	for i, s := range k {
		if i > 0 {
			b.WriteByte('\n')
		}
		fmt.Fprintf(&b, "[%s]\n", s.name)
		for _, e := range s.keys {
			fmt.Fprintf(&b, "%s=%s\n", e.key, e.value)
		}
	}
	return b.String()
}
