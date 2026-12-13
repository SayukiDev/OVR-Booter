package launcher

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
)

// An app tied to the booter is not started by the booter itself but by a
// supervisor: the booter's own program run again with superviseArg. The
// supervisor holds the read end of a pipe whose write end only the booter
// has. However the booter ends, cleanly, by a crash or killed, the system
// closes the write end, the supervisor reads the end of the pipe, and stops
// the app with everything it started. A signal sent as the parent dies
// (PR_SET_PDEATHSIG) would reach the app's first process alone, and only
// from the thread that started it.

// superviseArg is the first argument of the booter run as a supervisor:
// superviseArg, the working folder, "--", the program and its arguments.
const superviseArg = "-supervise-app"

// pipeFD is where the supervisor finds the pipe from the booter.
const pipeFD = 3

// cleanEnv is the environment for the apps: the booter's own without what
// Steam's runtime put there for SteamVR, which started the booter. With
// its libraries first in line, a program of the system may not start.
func cleanEnv() []string {
	env := withoutAppKey(os.Environ())
	_, inRuntime := os.LookupEnv("STEAM_RUNTIME")
	sysLib, hasLib := os.LookupEnv("SYSTEM_LD_LIBRARY_PATH")
	sysPath, hasPath := os.LookupEnv("SYSTEM_PATH")
	if !inRuntime && !hasLib {
		return env
	}
	out := env[:0:0]
	for _, kv := range env {
		key, value, _ := strings.Cut(kv, "=")
		switch key {
		case "LD_LIBRARY_PATH":
			// The runtime kept what the variable held before it.
			if sysLib == "" {
				continue
			}
			kv = key + "=" + sysLib
		case "PATH":
			if hasPath && sysPath != "" {
				kv = key + "=" + sysPath
			}
		case "LD_PRELOAD":
			// Steam's overlay is of no use to the apps.
			var keep []string
			for _, lib := range strings.FieldsFunc(value, func(r rune) bool { return r == ':' || r == ' ' }) {
				if !strings.Contains(lib, "gameoverlayrenderer") {
					keep = append(keep, lib)
				}
			}
			if len(keep) == 0 {
				continue
			}
			kv = key + "=" + strings.Join(keep, ":")
		case "STEAM_RUNTIME", "SYSTEM_LD_LIBRARY_PATH", "SYSTEM_PATH", "STEAM_RUNTIME_LIBRARY_PATH":
			continue
		}
		out = append(out, kv)
	}
	return out
}

// command is the program and the arguments a spec runs.
func (sp spec) command() []string {
	if sp.shell != "" {
		return []string{"/bin/sh", "-c", sp.shell}
	}
	return append([]string{sp.path}, sp.args...)
}

// tied is an app run through a supervisor.
type tied struct {
	cmd  *exec.Cmd
	pipe *os.File
	once sync.Once
}

func (t *tied) wait() error {
	err := t.cmd.Wait()
	t.stop()
	return err
}

// stop closes the pipe: the supervisor takes it as the booter's end.
func (t *tied) stop() { t.once.Do(func() { _ = t.pipe.Close() }) }

// loose is a detached app: the leader of a session of its own.
type loose struct {
	cmd  *exec.Cmd
	done chan struct{}
}

func (l *loose) wait() error {
	err := l.cmd.Wait()
	close(l.done)
	return err
}

func (l *loose) stop() {
	pid := l.cmd.Process.Pid
	_ = syscall.Kill(-pid, syscall.SIGTERM)
	go func() {
		select {
		case <-l.done:
		case <-time.After(grace):
		}
		// Whatever the app started in its group goes with it.
		_ = syscall.Kill(-pid, syscall.SIGKILL)
	}()
}

func startProc(sp spec, detached bool) (handle, error) {
	argv := sp.command()
	if detached {
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Dir = sp.dir
		cmd.Env = cleanEnv()
		// A session of its own: nothing of the booter's reaches the app,
		// neither its terminal's signals nor its end.
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		if err := cmd.Start(); err != nil {
			return nil, err
		}
		return &loose{cmd: cmd, done: make(chan struct{})}, nil
	}

	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(self, append([]string{superviseArg, sp.dir, "--"}, argv...)...)
	cmd.Env = cleanEnv()
	cmd.Stderr = os.Stderr
	cmd.ExtraFiles = []*os.File{r} // pipeFD
	// The supervisor must outlive a signal meant for the booter, as an
	// interrupt from the terminal, to stop the app after it.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	err = cmd.Start()
	_ = r.Close()
	if err != nil {
		_ = w.Close()
		return nil, err
	}
	return &tied{cmd: cmd, pipe: w}, nil
}

// Supervise runs the program as an app's supervisor when it was started as
// one, and does not return then. Otherwise it reports false at once: main
// calls it before anything else.
func Supervise() bool {
	if len(os.Args) < 5 || os.Args[1] != superviseArg || os.Args[3] != "--" {
		return false
	}
	os.Exit(supervise(os.Args[2], os.Args[4:]))
	return true
}

// alive reports whether a process group has any process left.
func alive(pgid int) bool {
	return syscall.Kill(-pgid, 0) != syscall.ESRCH
}

func supervise(dir string, argv []string) int {
	// The app's first process is killed should this thread end, which is
	// the supervisor's own end as long as the goroutine keeps the thread.
	runtime.LockOSThread()

	sigs := make(chan os.Signal, 4)
	signal.Notify(sigs, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)

	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	// A group of its own, to signal the app with all it starts.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
	if err := cmd.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "booter:", err)
		return 127
	}
	pgid := cmd.Process.Pid

	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	gone := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, os.NewFile(pipeFD, "booter"))
		close(gone)
	}()

	code := 0
	exitCode := func(err error) {
		var ee *exec.ExitError
		switch {
		case errors.As(err, &ee):
			code = ee.ExitCode()
			if code < 0 {
				code = 1
			}
		case err != nil:
			code = 1
		}
	}

	// The app runs for as long as its group has a process: a script that
	// starts the program and ends is still the app.
	tick := time.NewTicker(500 * time.Millisecond)
	defer tick.Stop()
	first := true
wait:
	for {
		select {
		case err := <-exited:
			exitCode(err)
			first = false
			if !alive(pgid) {
				return code
			}
		case <-tick.C:
			if !first && !alive(pgid) {
				return code
			}
		case <-gone:
			break wait
		case <-sigs:
			break wait
		}
	}

	// The booter is gone, or wants the app stopped.
	_ = syscall.Kill(-pgid, syscall.SIGTERM)
	limit := time.After(grace)
	for alive(pgid) {
		select {
		case err := <-exited:
			exitCode(err)
		case <-limit:
			_ = syscall.Kill(-pgid, syscall.SIGKILL)
			return code
		case <-time.After(50 * time.Millisecond):
		}
	}
	return code
}
