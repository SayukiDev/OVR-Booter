package openvr

import (
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Server is SteamVR's server as it ran when FindServer looked: the vrserver
// processes of that moment, not one started since. A session does not
// outlive the server it was made with, and is not always told of its end:
// a server that crashes sends no quit event.
type Server struct {
	procs []windows.Handle
}

// FindServer looks for SteamVR's server among the processes. It returns
// nil when there is none to see.
func FindServer() *Server {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil
	}
	defer windows.CloseHandle(snap)

	var s Server
	entry := windows.ProcessEntry32{Size: uint32(unsafe.Sizeof(windows.ProcessEntry32{}))}
	for err = windows.Process32First(snap, &entry); err == nil; err = windows.Process32Next(snap, &entry) {
		if !strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), "vrserver.exe") {
			continue
		}
		proc, err := windows.OpenProcess(windows.SYNCHRONIZE, false, entry.ProcessID)
		if err != nil {
			continue
		}
		s.procs = append(s.procs, proc)
	}
	if len(s.procs) == 0 {
		return nil
	}
	return &s
}

// Alive reports whether the server still runs.
func (s *Server) Alive() bool {
	for _, p := range s.procs {
		// A process's handle is signaled once the process has ended.
		if ev, err := windows.WaitForSingleObject(p, 0); err == nil && ev == uint32(windows.WAIT_TIMEOUT) {
			return true
		}
	}
	return false
}

// Close lets go of the server. It does not stop it.
func (s *Server) Close() {
	for _, p := range s.procs {
		_ = windows.CloseHandle(p)
	}
	s.procs = nil
}
