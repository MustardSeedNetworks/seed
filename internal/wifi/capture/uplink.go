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
