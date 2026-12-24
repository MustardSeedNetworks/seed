package system

import (
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/shirou/gopsutil/v4/process"
)

const waitForStdinEnv = "SEED_TEST_WAIT_FOR_STDIN"

// TestWaitForStdin is the program TestAProcessIsNamedByItsFile starts.
func TestWaitForStdin(t *testing.T) {
	if os.Getenv(waitForStdinEnv) == "" {
		t.Skip("runs only as a child of TestAProcessIsNamedByItsFile")
	}
	if _, err := io.Copy(io.Discard, os.Stdin); err != nil {
		t.Fatal(err)
	}
}

// The file name is longer than the kernel keeps, and the title starts with it:
// that is when a longer name would come from the command line.
func TestAProcessIsNamedByItsFile(t *testing.T) {
	const typed = "made-up-by-this-test"
	file := "a-program-with-a-long-name"
	if runtime.GOOS == "windows" {
		file += ".exe"
	}
	p := startProgram(t, file, file+" --password="+typed)

	info, ok := describe(p)
	if !ok {
		t.Fatal("the process could not be read")
	}
	if info.Name != file {
		t.Errorf("name = %q, want %q", info.Name, file)
	}
	answer, err := json.Marshal(info)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(answer), typed) {
		t.Errorf("the answer holds the command line: %s", answer)
	}

	if got := kernelName(p); got == "" || !strings.HasPrefix(file, got) {
		t.Errorf("kernel name = %q, want the start of %q", got, file)
	}
}

func TestChooseName(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "Google Chrome Helper")
	tests := []struct {
		name, exe, kernel, want string
	}{
		{"file name with spaces", exe, "Google Chrome H", "Google Chrome Helper"},
		{"replaced while running", exe + " (deleted)", "Google Chrome H", "Google Chrome Helper"},
		{"run from memory", "/memfd:any label (deleted)", "runc", "runc"},
		{"no executable to read", "", "kworker/0:1", "kworker/0:1"},
		{"nothing to read", "", "", "PID 42"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := chooseName(tt.exe, tt.kernel, 42); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// startProgram runs a copy of this test binary under the given file name, with
// title as the command line's first word.
func startProgram(t *testing.T, file, title string) *process.Process {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	binary, err := os.ReadFile(self)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), file)
	if err = os.WriteFile(path, binary, 0o700); err != nil {
		t.Fatal(err)
	}

	cmd := exec.CommandContext(t.Context(), path, "-test.run=^TestWaitForStdin$")
	cmd.Args[0] = title
	cmd.Env = append(os.Environ(), waitForStdinEnv+"=1")
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = stdin.Close()
		_ = cmd.Wait()
	})
	p, err := process.NewProcess(int32(cmd.Process.Pid))
	if err != nil {
		t.Fatal(err)
	}
	return p
}
