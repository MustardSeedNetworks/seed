package system

import "github.com/shirou/gopsutil/v4/process"

// kernelName names the two system processes that have no executable. On
// Windows, process.Name never reads the command line.
func kernelName(p *process.Process) string {
	name, err := p.Name()
	if err != nil {
		return ""
	}
	return name
}
