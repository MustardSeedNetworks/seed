package system

import (
	"fmt"
	"os"
	"strings"

	"github.com/shirou/gopsutil/v4/process"
)

// kernelName is the kernel's own name for the process, at most 15 characters.
func kernelName(p *process.Process) string {
	comm, err := os.ReadFile(fmt.Sprintf("/proc/%d/comm", p.Pid))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(comm))
}
