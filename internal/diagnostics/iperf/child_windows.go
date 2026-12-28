package iperf

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/MustardSeedNetworks/seed/internal/logging"
)

// endWithSeed ties p to this process: Windows ends it when Seed is gone, however Seed
// ended, because that closes the last handle of p's job. The caller calls the
// returned function once p has ended.
func endWithSeed(p *os.Process) func() {
	job, err := jobOf(p)
	if err != nil {
		logging.GetLogger().Warn("iperf3 would outlive a Seed that is killed", "pid", p.Pid, "error", err)
		return func() {}
	}
	return func() { _ = windows.CloseHandle(job) }
}

func jobOf(p *os.Process) (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, os.NewSyscallError("CreateJobObject", err)
	}
	limits := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{
			LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE,
		},
	}
	_, err = windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits)))
	if err == nil {
		err = assign(job, p)
	}
	if err != nil {
		_ = windows.CloseHandle(job)
		return 0, err
	}
	return job, nil
}

func assign(job windows.Handle, p *os.Process) error {
	var assignErr error
	err := p.WithHandle(func(handle uintptr) {
		assignErr = os.NewSyscallError("AssignProcessToJobObject",
			windows.AssignProcessToJobObject(job, windows.Handle(handle)))
	})
	if err != nil {
		return err
	}
	return assignErr
}
