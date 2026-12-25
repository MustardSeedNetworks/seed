package wificapture

// Uplink is how the host reaches its network, seen from one Wi-Fi card.
type Uplink int

const (
	// UplinkNone means Seed sees no default route.
	UplinkNone Uplink = iota
	// UplinkCard means a default route in use leaves by the card.
	UplinkCard
	// UplinkElsewhere means every default route in use leaves by another interface.
	UplinkElsewhere
)

// WaysOut tells in which versions of IP the host has a default route that does
// not use one Wi-Fi card.
type WaysOut struct{ IPv4, IPv6 bool }

// lost reports whether a way out that was there is gone.
func (w WaysOut) lost(now WaysOut) bool { return w.IPv4 && !now.IPv4 || w.IPv6 && !now.IPv6 }
