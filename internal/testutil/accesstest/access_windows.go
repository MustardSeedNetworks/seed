package accesstest

import (
	"testing"

	"golang.org/x/sys/windows"
)

// Access lists that do not inherit. An empty one holds administrators too, but the
// owner may always write a new one.
const (
	nobody    = "D:P"
	readOnly  = "D:P(A;OICI;GRGX;;;WD)"
	everybody = "D:P(A;OICI;FA;;;WD)"
)

func set(tb testing.TB, path, list string) func() {
	tb.Helper()
	if err := obeyAccessLists(); err != nil {
		tb.Fatalf("give up the rights that pass an access list: %v", err)
	}
	before, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		tb.Fatalf("read who may use %s: %v", path, err)
	}
	wanted, err := windows.SecurityDescriptorFromString(list)
	if err != nil {
		tb.Fatal(err)
	}
	if err = apply(path, wanted); err != nil {
		tb.Fatalf("change who may use %s: %v", path, err)
	}
	restore := func() {
		if restoreErr := apply(path, before); restoreErr != nil {
			tb.Errorf("give the access to %s back: %v", path, restoreErr)
		}
	}
	tb.Cleanup(restore)
	return restore
}

// obeyAccessLists switches off the two privileges with which a program opens every file.
// Git's shell on Windows, in which CI runs the tests, switches them on for its children.
func obeyAccessLists() error {
	var token windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_ADJUST_PRIVILEGES, &token); err != nil {
		return err
	}
	defer token.Close()
	for _, name := range []string{"SeBackupPrivilege", "SeRestorePrivilege"} {
		privileges := windows.Tokenprivileges{PrivilegeCount: 1}
		luid := &privileges.Privileges[0].Luid
		if err := windows.LookupPrivilegeValue(nil, windows.StringToUTF16Ptr(name), luid); err != nil {
			return err
		}
		if err := windows.AdjustTokenPrivileges(token, false, &privileges, 0, nil, nil); err != nil {
			return err
		}
	}
	return nil
}

func apply(path string, descriptor *windows.SECURITY_DESCRIPTOR) error {
	list, _, err := descriptor.DACL()
	if err != nil {
		return err
	}
	control, _, err := descriptor.Control()
	if err != nil {
		return err
	}
	inherits := windows.SECURITY_INFORMATION(windows.UNPROTECTED_DACL_SECURITY_INFORMATION)
	if control&windows.SE_DACL_PROTECTED != 0 {
		inherits = windows.PROTECTED_DACL_SECURITY_INFORMATION
	}
	return windows.SetNamedSecurityInfo(path, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|inherits, nil, nil, list, nil)
}
