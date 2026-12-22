package discovery

import (
	"errors"
	"fmt"
	"net"
	"strings"
	"time"
)

// AuthorizationClass is what an operator says a discovered device is to this
// network. It is keyed by hardware address and never inferred.
type AuthorizationClass string

const (
	// AuthorizationUnknown is a device nobody has classed. It is never stored:
	// setting it removes the device's class.
	AuthorizationUnknown AuthorizationClass = "unknown"
	// AuthorizationAuthorized is a device that belongs here.
	AuthorizationAuthorized AuthorizationClass = "authorized"
	// AuthorizationNeighbor is a device of an adjacent network the operator
	// knows about.
	AuthorizationNeighbor AuthorizationClass = "neighbor"
	// AuthorizationFlagged is a device to watch: its presence is reported.
	AuthorizationFlagged AuthorizationClass = "flagged"
	// AuthorizationUnauthorized is a device that must not be here.
	AuthorizationUnauthorized AuthorizationClass = "unauthorized"
)

// Valid reports whether c is a class an operator can set.
func (c AuthorizationClass) Valid() bool {
	switch c {
	case AuthorizationUnknown, AuthorizationAuthorized, AuthorizationNeighbor,
		AuthorizationFlagged, AuthorizationUnauthorized:
		return true
	default:
		return false
	}
}

// DeviceAuthorization is the class an operator gave one hardware address.
type DeviceAuthorization struct {
	MAC   string
	Class AuthorizationClass
	SetBy string
	SetAt time.Time
}

// errNotEUI48 is a hardware address that is not six bytes.
var errNotEUI48 = errors.New("not a 48-bit hardware address")

// CanonicalMAC returns mac as discovery keys devices: upper case, colon
// separated.
func CanonicalMAC(mac string) (string, error) {
	hw, err := net.ParseMAC(mac)
	if err != nil {
		return "", err
	}
	if len(hw) != eui48Bytes {
		return "", fmt.Errorf("%q: %w", mac, errNotEUI48)
	}
	return strings.ToUpper(hw.String()), nil
}

const eui48Bytes = 6
