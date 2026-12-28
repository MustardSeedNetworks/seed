package iperf

import (
	"context"
	"os/exec"
	"strconv"
	"strings"

	"github.com/MustardSeedNetworks/seed/internal/platform/procrun"
)

// portHolder names the program that listens on port, if Seed may see it.
func portHolder(ctx context.Context, port int) (*PortHeldError, error) {
	out, err := procrun.Output(exec.CommandContext(ctx, "/usr/sbin/lsof",
		"-nP", "-iTCP:"+strconv.Itoa(port), "-sTCP:LISTEN", "-Fpc"))
	if err != nil {
		return nil, err
	}
	held := &PortHeldError{Port: port}
	for line := range strings.Lines(string(out)) {
		line = strings.TrimSpace(line)
		if number, ok := strings.CutPrefix(line, "p"); ok && held.PID == 0 {
			held.PID, _ = strconv.Atoi(number)
		}
		if name, ok := strings.CutPrefix(line, "c"); ok && held.Program == "" {
			held.Program = name
		}
	}
	if held.PID == 0 {
		return nil, errPortHolderUnseen
	}
	return held, nil
}
