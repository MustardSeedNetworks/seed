//go:build !windows

package netif

// otherOffered: here one of another kind is listed only once it is chosen.
const otherOffered = false

func defaultRouteInterfaces() []string { return nil }
