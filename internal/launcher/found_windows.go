package launcher

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

// found is an app that ran already when the booter was to start it.
type found struct {
	proc windows.Handle
	once sync.Once
}

func (f *found) wait() error {
	_, _ = windows.WaitForSingleObject(f.proc, windows.INFINITE)
	f.once.Do(func() {})
	return nil
}

func (f *found) stop() {
	f.once.Do(func() { _ = windows.TerminateProcess(f.proc, 1) })
}

// findRunning looks for a process that runs the program at path and that
// the booter did not start. Its arguments are not looked at: another
// process's command line is not there to read.
func findRunning(path string, _ []string) handle {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)

	self := uint32(os.Getpid())
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snap, &entry); err == nil; err = windows.Process32Next(snap, &entry) {
		if entry.ProcessID == self || !strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), filepath.Base(path)) {
			continue
		}
		const access = windows.PROCESS_QUERY_LIMITED_INFORMATION | windows.PROCESS_TERMINATE | windows.SYNCHRONIZE
		proc, err := windows.OpenProcess(access, false, entry.ProcessID)
		if err != nil {
			continue
		}
		buf := make([]uint16, windows.MAX_LONG_PATH)
		size := uint32(len(buf))
		if err := windows.QueryFullProcessImageName(proc, 0, &buf[0], &size); err == nil &&
			strings.EqualFold(windows.UTF16ToString(buf[:size]), path) {
			return &found{proc: proc}
		}
		_ = windows.CloseHandle(proc)
	}
	return nil
}
