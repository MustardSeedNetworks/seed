package iperf

import (
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
)

// OS constants for [runtime.GOOS] checks.
const (
	osLinux   = "linux"
	osDarwin  = "darwin"
	osWindows = "windows"
)

// findSystemIperf3 searches for iperf3 in the system PATH.
// This is the proper way to find executables - it searches the entire PATH.
func findSystemIperf3() (string, error) {
	path, err := exec.LookPath("iperf3")
	if err != nil {
		return "", errors.New("iperf3 not found in system PATH")
	}
	return path, nil
}

// GetInstallInstructions returns OS-specific instructions for installing iperf3.
func GetInstallInstructions() string {
	var instructions strings.Builder
	instructions.WriteString("iperf3 is not installed. Install it using:\n\n")

	switch runtime.GOOS {
	case osLinux:
		// Detect available package managers.
		if _, err := exec.LookPath("apt"); err == nil {
			instructions.WriteString("  Ubuntu/Debian:\n")
			instructions.WriteString("    sudo apt update && sudo apt install -y iperf3\n\n")
		}
		if _, err := exec.LookPath("dnf"); err == nil {
			instructions.WriteString("  Fedora/RHEL:\n")
			instructions.WriteString("    sudo dnf install -y iperf3\n\n")
		}
		if _, err := exec.LookPath("yum"); err == nil {
			instructions.WriteString("  CentOS/RHEL (older):\n")
			instructions.WriteString("    sudo yum install -y iperf3\n\n")
		}
		if _, err := exec.LookPath("pacman"); err == nil {
			instructions.WriteString("  Arch Linux:\n")
			instructions.WriteString("    sudo pacman -S iperf3\n\n")
		}
		if _, err := exec.LookPath("apk"); err == nil {
			instructions.WriteString("  Alpine Linux:\n")
			instructions.WriteString("    sudo apk add iperf3\n\n")
		}

	case osDarwin:
		instructions.WriteString("  macOS (Homebrew):\n")
		instructions.WriteString("    brew install iperf3\n\n")
		instructions.WriteString("  macOS (MacPorts):\n")
		instructions.WriteString("    sudo port install iperf3\n\n")

	case osWindows:
		instructions.WriteString("  Windows (Chocolatey):\n")
		instructions.WriteString("    choco install iperf3\n\n")
		instructions.WriteString("  Windows (Manual):\n")
		instructions.WriteString("    Download from: https://iperf.fr/iperf-download.php\n\n")

	default:
		instructions.WriteString("  Build from source:\n")
		instructions.WriteString("    https://github.com/esnet/iperf\n\n")
	}

	instructions.WriteString("  Or build from source (any platform):\n")
	instructions.WriteString("    git clone https://github.com/esnet/iperf.git\n")
	instructions.WriteString("    cd iperf && ./configure && make && sudo make install\n")

	return instructions.String()
}

// NotFoundError provides detailed error information when iperf3 is not found.
type NotFoundError struct {
	SearchedPaths []string
	SystemError   error
}

func (e *NotFoundError) Error() string {
	var msg strings.Builder
	msg.WriteString("iperf3 not found\n\n")

	if e.SystemError != nil {
		fmt.Fprintf(&msg, "System PATH: %v\n", e.SystemError)
	}

	if len(e.SearchedPaths) > 0 {
		msg.WriteString("\nSearched paths:\n")
		for _, p := range e.SearchedPaths {
			fmt.Fprintf(&msg, "  - %s\n", p)
		}
	}

	msg.WriteString("\n")
	msg.WriteString(GetInstallInstructions())

	return msg.String()
}
