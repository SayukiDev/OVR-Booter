package openvr

import (
	"bytes"
	"os"
	"strconv"
)

// Server is SteamVR's server as it ran when FindServer looked: the vrserver
// processes of that moment, not one started since. A session does not
// outlive the server it was made with, and is not always told of its end:
// a server that crashes sends no quit event.
type Server struct {
	procs []serverProc
}

type serverProc struct {
	pid int
	// start is when the process started, as its stat has it: a PID given
	// to another process later is not taken for the server.
	start string
}

// serverStat reads the name and the start time of a process. It reports
// false for one that is gone, or ended and not yet reaped.
func serverStat(pid int) (name, start string, ok bool) {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return "", "", false
	}
	// pid (comm) state ppid ... starttime is the 22nd field; comm may hold
	// spaces and parentheses, so the fields are counted from its end.
	open, end := bytes.IndexByte(data, '('), bytes.LastIndexByte(data, ')')
	if open < 0 || end < open {
		return "", "", false
	}
	fields := bytes.Fields(data[end+1:])
	if len(fields) < 20 || string(fields[0]) == "Z" || string(fields[0]) == "X" {
		return "", "", false
	}
	return string(data[open+1 : end]), string(fields[19]), true
}

// FindServer looks for SteamVR's server among the processes. It returns
// nil when there is none to see.
func FindServer() *Server {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	var s Server
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		if name, start, ok := serverStat(pid); ok && name == "vrserver" {
			s.procs = append(s.procs, serverProc{pid, start})
		}
	}
	if len(s.procs) == 0 {
		return nil
	}
	return &s
}

// Alive reports whether the server still runs.
func (s *Server) Alive() bool {
	for _, p := range s.procs {
		if _, start, ok := serverStat(p.pid); ok && start == p.start {
			return true
		}
	}
	return false
}

// Close lets go of the server. It does not stop it.
func (s *Server) Close() {}
