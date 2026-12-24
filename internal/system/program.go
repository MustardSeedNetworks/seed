package system

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/shirou/gopsutil/v4/process"
)

// programName names a process by its executable's file name. process.Name is
// not used: for a long name it reads the command line, which the process can
// rewrite and which can hold a password.
func programName(p *process.Process) string {
	exe, err := p.Exe()
	if err != nil {
		// Another user's process, or a kernel thread.
		exe = ""
	}
	return chooseName(exe, kernelName(p), p.Pid)
}

// chooseName falls back to the kernel's name, which on Linux a program can set
// for itself: up to 15 characters of its choosing then show.
func chooseName(exe, kernel string, pid int32) string {
	// Linux marks an executable that was replaced while it ran.
	exe = strings.TrimSuffix(exe, " (deleted)")
	// A program run from memory has no file, only a label it was given.
	if exe != "" && !strings.HasPrefix(exe, "/memfd:") {
		return filepath.Base(exe)
	}
	if kernel != "" {
		return kernel
	}
	return "PID " + strconv.Itoa(int(pid))
}
