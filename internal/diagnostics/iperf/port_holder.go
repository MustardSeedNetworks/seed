package iperf

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"time"

	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// portHolderTimeout bounds the search for the program on a port.
const portHolderTimeout = 2 * time.Second

var errPortHolderUnseen = errors.New("no listening program is visible")

// PortHeldError is a server that did not start because another program listens on its
// port. That can be an iperf3 which a killed Seed left behind.
type PortHeldError struct {
	Port    int
	Program string
	PID     int
}

func (e *PortHeldError) Error() string {
	return fmt.Sprintf("%s (process %d) already listens on port %d", e.Program, e.PID, e.Port)
}

// portHeld says who listens on port: a [PortHeldError], or the system's own refusal when
// Seed may not see the program. It is nil when the port is free.
func portHeld(port int) error {
	ctx, cancel := context.WithTimeout(context.Background(), portHolderTimeout)
	defer cancel()
	held, err := portHolder(ctx, port)
	if err == nil {
		return held
	}
	logging.GetLogger().DebugContext(ctx, "No program found on iperf3's port", "port", port, "error", err)
	var config net.ListenConfig
	free, err := config.Listen(ctx, "tcp", ":"+strconv.Itoa(port))
	if err != nil {
		return err
	}
	_ = free.Close()
	return nil
}
