package launcher

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// found is an app that ran already when the booter was to start it. The
// booter is not its parent: it can only look whether the process is still
// there, and signal it.
type found struct {
	pid int
	// start is when the process started, as its stat has it: a PID given
	// to another process later is not taken for the app.
	start string
	once  sync.Once
}

func (f *found) alive() bool {
	_, start, ok := procStat(f.pid)
	return ok && start == f.start
}

func (f *found) wait() error {
	for f.alive() {
		time.Sleep(500 * time.Millisecond)
	}
	return nil
}

func (f *found) stop() {
	f.once.Do(func() {
		if !f.alive() {
			return
		}
		_ = syscall.Kill(f.pid, syscall.SIGTERM)
		go func() {
			for end := time.Now().Add(grace); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
				if !f.alive() {
					return
				}
			}
			_ = syscall.Kill(f.pid, syscall.SIGKILL)
		}()
	})
}

// procStat reads the parent and the start time of a process. It reports
// false for one that is gone, or ended and not yet reaped.
func procStat(pid int) (ppid int, start string, ok bool) {
	data, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return 0, "", false
	}
	// The fields follow the name, which may hold anything, in brackets.
	fields := strings.Fields(string(data[bytes.LastIndexByte(data, ')')+1:]))
	if len(fields) < 20 || fields[0] == "Z" {
		return 0, "", false
	}
	ppid, _ = strconv.Atoi(fields[1])
	return ppid, fields[19], true
}

// isApp reports whether a process runs the program at path with args.
func isApp(pid int, path string, args []string) bool {
	dir := "/proc/" + strconv.Itoa(pid)
	raw, err := os.ReadFile(dir + "/cmdline")
	if err != nil || len(raw) == 0 {
		return false
	}
	argv := strings.Split(strings.TrimSuffix(string(raw), "\x00"), "\x00")

	if exe, err := os.Readlink(dir + "/exe"); err == nil && exe == path {
		// A program run with arguments is the app only with the same ones:
		// "sh -c this" is not "sh -c that".
		return len(args) == 0 || slices.Equal(argv[1:], args)
	}
	// A script runs as its interpreter, with its own path after it.
	if len(argv) > 1 && argv[1] == path {
		return len(args) == 0 || slices.Equal(argv[2:], args)
	}
	// An AppImage runs from where it is mounted, and tells its processes
	// where it came from.
	if env, err := os.ReadFile(dir + "/environ"); err == nil {
		for _, kv := range bytes.Split(env, []byte{0}) {
			if string(kv) == "APPIMAGE="+path {
				return true
			}
		}
	}
	return false
}

// findRunning looks for a process that runs the program at path, with args
// if there are any, and that the booter did not start. Of an app's several
// processes it is the first one: the one no other of them started.
func findRunning(path string, args []string) handle {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	self := os.Getpid()
	parents := map[int]int{}
	starts := map[int]string{}
	for _, e := range entries {
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid == self || !isApp(pid, path, args) {
			continue
		}
		if ppid, start, ok := procStat(pid); ok {
			parents[pid], starts[pid] = ppid, start
		}
	}
	best := 0
	for pid, ppid := range parents {
		if _, child := parents[ppid]; child {
			continue
		}
		if best == 0 || pid < best {
			best = pid
		}
	}
	if best == 0 {
		return nil
	}
	return &found{pid: best, start: starts[best]}
}
