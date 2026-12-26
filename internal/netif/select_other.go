//go:build !windows

package netif

// otherIsSoftware: here an interface of no known type can be hardware, such as a bond
// or a USB adapter.
const otherIsSoftware = false

func defaultRouteInterfaces() []string { return nil }
