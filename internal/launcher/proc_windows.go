package launcher

import (
	"errors"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// An app tied to the booter is put in a job object of its own that kills
// its processes as its last handle closes. Only the booter holds the
// handle: however the booter ends, the system closes it, and the app goes
// with everything it started.

// Supervise reports false: an app needs no supervisor here.
func Supervise() bool { return false }

func cleanEnv() []string { return withoutAppKey(os.Environ()) }

// command makes the command of a spec. hide keeps a console program from
// opening a console window.
func (sp spec) command() *exec.Cmd {
	attr := &syscall.SysProcAttr{}
	var cmd *exec.Cmd
	if sp.shell != "" {
		shell := os.Getenv("ComSpec")
		if shell == "" {
			shell = "cmd.exe"
		}
		cmd = exec.Command(shell)
		// cmd.exe reads its line by rules of its own: /S has it take what
		// is between the outer quotes as it is.
		attr.CmdLine = `/S /C "` + sp.shell + `"`
		attr.HideWindow = true
	} else {
		cmd = exec.Command(sp.path, sp.args...)
	}
	cmd.Dir = sp.dir
	cmd.Env = cleanEnv()
	cmd.SysProcAttr = attr
	return cmd
}

// tied is an app in a job object.
type tied struct {
	cmd  *exec.Cmd
	job  windows.Handle
	once sync.Once
}

func (t *tied) wait() error {
	err := t.cmd.Wait()
	// What the app started and left behind goes too, as it would with the
	// booter.
	t.stop()
	return err
}

func (t *tied) stop() {
	t.once.Do(func() {
		_ = windows.TerminateJobObject(t.job, 1)
		_ = windows.CloseHandle(t.job)
	})
}

// loose is a detached app.
type loose struct {
	cmd *exec.Cmd
}

func (l *loose) wait() error { return l.cmd.Wait() }
func (l *loose) stop()       { _ = l.cmd.Process.Kill() }

// newJob makes a job object that kills its processes as it is closed.
func newJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0, err
	}
	info := windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION{
		BasicLimitInformation: windows.JOBOBJECT_BASIC_LIMIT_INFORMATION{
			LimitFlags: windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE,
		},
	}
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info))); err != nil {
		_ = windows.CloseHandle(job)
		return 0, err
	}
	return job, nil
}

func startProc(sp spec, detached bool) (handle, error) {
	if detached {
		// Out of the job the booter may itself be in, so that the job's end
		// leaves the app. A job that lets nothing out refuses the start:
		// the app then starts in it.
		const base = windows.CREATE_NEW_PROCESS_GROUP
		cmd := sp.command()
		cmd.SysProcAttr.CreationFlags = base | windows.CREATE_BREAKAWAY_FROM_JOB
		err := cmd.Start()
		if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
			cmd = sp.command()
			cmd.SysProcAttr.CreationFlags = base
			err = cmd.Start()
		}
		if err != nil {
			return nil, err
		}
		return &loose{cmd: cmd}, nil
	}

	job, err := newJob()
	if err != nil {
		return nil, err
	}
	cmd := sp.command()
	if err := cmd.Start(); err != nil {
		_ = windows.CloseHandle(job)
		return nil, err
	}
	// The process runs from its start, a moment before it is in the job:
	// what it starts within that moment would be out of it. os/exec cannot
	// start a process suspended.
	proc, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid))
	if err == nil {
		err = windows.AssignProcessToJobObject(job, proc)
		_ = windows.CloseHandle(proc)
	}
	if err != nil {
		// Untied, the app would break the promise that it stops with the
		// booter.
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		_ = windows.CloseHandle(job)
		return nil, err
	}
	return &tied{cmd: cmd, job: job}, nil
}
