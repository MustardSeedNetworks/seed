//go:build !windows

package netif

func defaultRouteInterfaces() []string { return nil }
