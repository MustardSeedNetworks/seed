//go:build !darwin

package iperf

import (
	"context"

	"github.com/shirou/gopsutil/v4/net"
	"github.com/shirou/gopsutil/v4/process"
)

// portHolder names the program that listens on port, if Seed may see it.
func portHolder(ctx context.Context, port int) (*PortHeldError, error) {
	connections, err := net.ConnectionsWithContext(ctx, "tcp")
	if err != nil {
		return nil, err
	}
	for _, c := range connections {
		if c.Status != "LISTEN" || int(c.Laddr.Port) != port || c.Pid == 0 {
			continue
		}
		holder := process.Process{Pid: c.Pid}
		name, nameErr := holder.NameWithContext(ctx)
		if nameErr != nil {
			return nil, nameErr
		}
		return &PortHeldError{Port: port, Program: name, PID: int(c.Pid)}, nil
	}
	return nil, errPortHolderUnseen
}
