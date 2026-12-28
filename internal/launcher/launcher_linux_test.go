package launcher

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"OVR-Booter/internal/state"
	"OVR-Booter/options"
	"OVR-Booter/pkg/apps"
)

// hostEnv has the test binary run as a booter that starts the app in the
// variable and then waits to be killed: see TestTiedAppDiesWithBooter.
const hostEnv = "BOOTER_TEST_HOST"

func TestMain(m *testing.M) {
	// The test binary stands in for the booter's program.
	if Supervise() {
		return
	}
	if line := os.Getenv(hostEnv); line != "" {
		mgr := New(state.New())
		mgr.SetApps([]options.App{{ID: "a", Kind: options.KindCommand, Command: line}})
		if err := mgr.Start("a"); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		fmt.Println("started")
		select {}
	}
	os.Exit(m.Run())
}

// pidOf waits for a command to write its PID to file.
func pidOf(t *testing.T, file string) int {
	t.Helper()
	for range 100 {
		if data, err := os.ReadFile(file); err == nil {
			if pid, err := strconv.Atoi(strings.TrimSpace(string(data))); err == nil {
				return pid
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("no PID in %s", file)
	return 0
}

func running(pid int) bool {
	// A process killed but not yet reaped still takes signals: its state
	// tells.
	data, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return false
	}
	rest := string(data[strings.LastIndexByte(string(data), ')')+1:])
	return !strings.HasPrefix(strings.TrimSpace(rest), "Z")
}

func waitGone(t *testing.T, pid int, within time.Duration) {
	t.Helper()
	for end := time.Now().Add(within); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if !running(pid) {
			return
		}
	}
	t.Fatalf("process %d is still running", pid)
}

func waitStatus(t *testing.T, st *state.Store, id string, want func(state.AppStatus) bool) state.AppStatus {
	t.Helper()
	for range 250 {
		if s, ok := st.Get().Apps[id]; ok && want(s) {
			return s
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("status of %s = %+v", id, st.Get().Apps[id])
	return state.AppStatus{}
}

// child is a command that leaves a process behind its shell and writes that
// process's PID to file: stopping the app must reach it too.
func child(file string) string {
	return fmt.Sprintf("sleep 300 & echo $! > %s; wait", file)
}

func TestStopAndShutdown(t *testing.T) {
	dir := t.TempDir()
	tiedPID, loosePID, stopPID := filepath.Join(dir, "tied"), filepath.Join(dir, "loose"), filepath.Join(dir, "stop")
	st := state.New()
	m := New(st)
	m.SetApps([]options.App{
		{ID: "tied", Name: "tied", Kind: options.KindCommand, Command: child(tiedPID), AutoStart: true},
		{ID: "loose", Name: "loose", Kind: options.KindCommand, Command: child(loosePID), AutoStart: true, Detached: true},
		{ID: "stop", Name: "stop", Kind: options.KindCommand, Command: child(stopPID)},
		{ID: "quick", Name: "quick", Kind: options.KindCommand, Command: "exit 3"},
		{ID: "empty", Name: "empty", Kind: options.KindCommand},
	})

	// Those that start by themselves wait for SteamVR unless told not to.
	m.AutoStart(options.StartOnBooter)
	if m.Running("tied") || m.Running("loose") {
		t.Fatal("an app that waits for SteamVR started with the booter")
	}
	m.AutoStart(options.StartOnSteamVR)
	if !m.Running("tied") || !m.Running("loose") || m.Running("stop") {
		t.Fatal("the apps that start with the booter are the tied and the loose one")
	}
	tied, loose := pidOf(t, tiedPID), pidOf(t, loosePID)
	defer syscall.Kill(loose, syscall.SIGKILL)

	// An app stopped by hand ends with what it started, and that is no
	// failure.
	if err := m.Start("stop"); err != nil {
		t.Fatal(err)
	}
	stop := pidOf(t, stopPID)
	m.Stop("stop")
	if s := waitStatus(t, st, "stop", func(s state.AppStatus) bool { return !s.Running }); s.Failed {
		t.Errorf("stopped app: %+v", s)
	}
	waitGone(t, stop, time.Second)

	// One that ends by itself with an error is a failure, and one that
	// cannot start says why.
	if err := m.Start("quick"); err != nil {
		t.Fatal(err)
	}
	if s := waitStatus(t, st, "quick", func(s state.AppStatus) bool { return !s.Running }); !s.Failed || !strings.Contains(s.Note, "3") {
		t.Errorf("failed app: %+v", s)
	}
	if err := m.Start("empty"); err == nil || !st.Get().Apps["empty"].Failed {
		t.Errorf("empty command: err = %v, status = %+v", err, st.Get().Apps["empty"])
	}

	m.Shutdown()
	waitGone(t, tied, time.Second)
	if !running(loose) {
		t.Fatal("the detached app ended with the booter")
	}
	if err := m.Start("stop"); err == nil {
		t.Error("an app started after the shutdown")
	}
}

// TestDelayedStart has apps wait out their delay as the booter starts: one
// starts by itself, and the others as they are started, stopped, no longer
// set to start, or the booter quits before.
func TestDelayedStart(t *testing.T) {
	st := state.New()
	m := New(st)
	m.second = 150 * time.Millisecond
	app := func(id string, delay int) options.App {
		return options.App{ID: id, Name: id, Kind: options.KindCommand, Command: "sleep 300", AutoStart: true, StartDelay: delay}
	}
	list := []options.App{app("late", 2), app("now", 1000), app("never", 1000), app("off", 1000), app("quit", 1000)}
	m.SetApps(list)
	for i := range list {
		list[i].StartOn = options.StartOnBooter
	}
	m.SetApps(list)
	m.AutoStart(options.StartOnSteamVR)
	if len(st.Get().Apps) != 0 {
		t.Fatalf("apps of the booter's start wait for SteamVR: %+v", st.Get().Apps)
	}
	m.AutoStart(options.StartOnBooter)
	defer m.Shutdown()
	for _, a := range list {
		if s := st.Get().Apps[a.ID]; m.Running(a.ID) || !s.Waiting() || s.Running {
			t.Fatalf("%s does not wait: %+v", a.ID, s)
		}
	}

	// Started by hand, an app waits no longer; stopped, it does not start.
	if err := m.Start("now"); err != nil {
		t.Fatal(err)
	}
	if s := st.Get().Apps["now"]; !m.Running("now") || !s.Running || s.Waiting() {
		t.Fatalf("now: %+v", s)
	}
	m.Stop("never")
	if s := st.Get().Apps["never"]; s.Waiting() || s.Failed || s.Note == "" {
		t.Fatalf("never: %+v", s)
	}
	// Nor does one that is no longer to start with the booter.
	list[3].AutoStart = false
	m.SetApps(list)
	if s := st.Get().Apps["off"]; s.Waiting() {
		t.Fatalf("off: %+v", s)
	}

	waitStatus(t, st, "late", func(s state.AppStatus) bool { return s.Running })
	if !m.Running("late") || m.Running("never") || m.Running("off") || m.Running("quit") {
		t.Fatal("only the late app starts by itself")
	}

	m.Shutdown()
	m.mu.Lock()
	left := len(m.waiting)
	m.mu.Unlock()
	if left != 0 {
		t.Fatalf("%d apps still wait after the shutdown", left)
	}
}

func TestRemovedAppStops(t *testing.T) {
	file := filepath.Join(t.TempDir(), "pid")
	st := state.New()
	m := New(st)
	defer m.Shutdown()
	m.SetApps([]options.App{{ID: "a", Kind: options.KindCommand, Command: child(file)}})
	if err := m.Start("a"); err != nil {
		t.Fatal(err)
	}
	pid := pidOf(t, file)
	m.SetApps(nil)
	waitGone(t, pid, time.Second)
}

func TestInstalledApp(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out")
	st := state.New()
	m := New(st)
	defer m.Shutdown()
	m.resolve = func(source string) (apps.Entry, error) {
		if source != "known.desktop" {
			return apps.Entry{}, apps.ErrNotFound
		}
		return apps.Entry{Path: "sh", Args: []string{"-c", "pwd > " + out}, WorkDir: dir}, nil
	}
	m.SetApps([]options.App{
		{ID: "known", Kind: options.KindApp, Source: "known.desktop"},
		// Its source is gone: it starts as it did when it was chosen.
		{ID: "kept", Kind: options.KindApp, Source: "gone.desktop", Path: "true"},
		{ID: "lost", Kind: options.KindApp, Source: "gone.desktop"},
		{ID: "broken", Kind: options.KindApp, Source: "gone.desktop", Path: "no-such-program-here"},
	})
	if err := m.Start("known"); err != nil {
		t.Fatal(err)
	}
	waitStatus(t, st, "known", func(s state.AppStatus) bool { return !s.Running && !s.Failed })
	if got, _ := os.ReadFile(out); strings.TrimSpace(string(got)) != dir {
		t.Errorf("working folder = %q, want %q", got, dir)
	}
	if err := m.Start("kept"); err != nil {
		t.Error(err)
	}
	for _, id := range []string{"lost", "broken"} {
		if err := m.Start(id); err == nil {
			t.Errorf("%s started", id)
		}
	}
}

// TestTiedAppDiesWithBooter kills a booter outright, as a crash would: the
// app it started, and what that started, must end all the same.
func TestTiedAppDiesWithBooter(t *testing.T) {
	file := filepath.Join(t.TempDir(), "pid")
	host := exec.Command(os.Args[0])
	host.Env = append(os.Environ(), hostEnv+"="+child(file))
	if err := host.Start(); err != nil {
		t.Fatal(err)
	}
	pid := pidOf(t, file)
	if !running(pid) {
		t.Fatal("the app did not start")
	}
	_ = host.Process.Kill()
	_ = host.Wait()
	waitGone(t, pid, 2*time.Second)
}

// An app must not pass for the booter in SteamVR: the key SteamVR gave the
// booter stays out of the app's environment.
func TestCleanEnvDropsAppKey(t *testing.T) {
	t.Setenv(appKeyEnv, "sayukidev.ovrbooter")
	check := func() {
		t.Helper()
		for _, kv := range cleanEnv() {
			if strings.HasPrefix(kv, appKeyEnv+"=") {
				t.Fatalf("%s is passed on to the app", kv)
			}
		}
	}
	check()
	// Inside Steam's runtime too, where the environment is rewritten.
	t.Setenv("STEAM_RUNTIME", "/steam/runtime")
	check()
}

// An app that runs already is not started again: the booter follows the
// one there is, stops it when asked, and leaves it as it quits.
func TestAppAlreadyRunning(t *testing.T) {
	dir := t.TempDir()
	// A program of its own, to be told from every other one on the system.
	sleep, err := exec.LookPath("sleep")
	if err != nil {
		t.Skip(err)
	}
	data, err := os.ReadFile(sleep)
	if err != nil {
		t.Fatal(err)
	}
	prog := filepath.Join(dir, "the-app")
	if err := os.WriteFile(prog, data, 0o755); err != nil {
		t.Fatal(err)
	}
	startOutside := func() *exec.Cmd {
		t.Helper()
		cmd := exec.Command(prog, "300")
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		go cmd.Wait()
		t.Cleanup(func() { _ = cmd.Process.Kill() })
		return cmd
	}
	count := func() int {
		n := 0
		entries, _ := os.ReadDir("/proc")
		for _, e := range entries {
			if exe, err := os.Readlink("/proc/" + e.Name() + "/exe"); err == nil && exe == prog {
				n++
			}
		}
		return n
	}

	st := state.New()
	m := New(st)
	m.resolve = func(string) (apps.Entry, error) {
		return apps.Entry{Path: prog, Args: []string{"300"}}, nil
	}
	m.SetApps([]options.App{{ID: "a", Name: "a", Kind: options.KindApp, Source: "a.desktop"}})

	outside := startOutside()
	if err := m.Start("a"); err != nil {
		t.Fatal(err)
	}
	if s := st.Get().Apps["a"]; !s.Running || !s.External {
		t.Fatalf("status = %+v, want the app found running", s)
	}
	if n := count(); n != 1 {
		t.Fatalf("%d processes of the app, want the one that ran already", n)
	}

	// Stopped from the booter, it ends, and that is no failure.
	m.Stop("a")
	waitGone(t, outside.Process.Pid, time.Second)
	if s := waitStatus(t, st, "a", func(s state.AppStatus) bool { return !s.Running }); s.Failed {
		t.Errorf("stopped app: %+v", s)
	}

	// With none running the booter starts it itself.
	if err := m.Start("a"); err != nil {
		t.Fatal(err)
	}
	if s := st.Get().Apps["a"]; !s.Running || s.External {
		t.Fatalf("status = %+v, want the app started by the booter", s)
	}
	m.Stop("a")
	waitStatus(t, st, "a", func(s state.AppStatus) bool { return !s.Running })

	// One found running outlives the booter.
	outside = startOutside()
	if err := m.Start("a"); err != nil {
		t.Fatal(err)
	}
	m.Shutdown()
	time.Sleep(100 * time.Millisecond)
	if !running(outside.Process.Pid) {
		t.Fatal("the app the booter did not start ended with it")
	}
}

// A command with no working folder starts in the folder of the program it
// names by its path, and in the user's home when it names none.
func TestCommandWorkDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "my tool")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	prog := filepath.Join(dir, "run.sh")
	if err := os.WriteFile(prog, []byte("#!/bin/sh\npwd > \"$1\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	home, _ := os.UserHomeDir()
	other := t.TempDir()
	m := New(state.New())
	defer m.Shutdown()
	for _, c := range []struct {
		app  options.App
		want string
	}{
		{options.App{Command: options.QuoteCommand(prog) + " out"}, dir},
		{options.App{Command: options.QuoteCommand(prog), WorkDir: other}, other},
		{options.App{Command: "sh -c true"}, home},
		{options.App{Command: "/no/such/program"}, home},
	} {
		c.app.Kind = options.KindCommand
		sp, err := m.specOf(c.app)
		if err != nil {
			t.Fatal(err)
		}
		if sp.dir != c.want {
			t.Errorf("%q starts in %q, want %q", c.app.Command, sp.dir, c.want)
		}
	}
}

// SteamVR gone, the apps tied to the booter stop, and those that wait do
// not start; a detached app and one that starts with the booter stay.
func TestStopForVR(t *testing.T) {
	st := state.New()
	m := New(st)
	app := func(id string) options.App {
		return options.App{ID: id, Name: id, Kind: options.KindCommand, Command: "sleep 300"}
	}
	tied, loose, booter, late := app("tied"), app("loose"), app("booter"), app("late")
	loose.Detached = true
	booter.AutoStart, booter.StartOn = true, options.StartOnBooter
	late.AutoStart, late.StartDelay = true, 1000
	m.SetApps([]options.App{tied, loose, booter, late})
	defer m.Shutdown()
	defer m.Stop("loose")

	for _, id := range []string{"tied", "loose"} {
		if err := m.Start(id); err != nil {
			t.Fatal(err)
		}
	}
	m.AutoStart(options.StartOnBooter)
	m.AutoStart(options.StartOnSteamVR)
	if s := st.Get().Apps["late"]; !s.Waiting() {
		t.Fatalf("late does not wait: %+v", s)
	}

	m.StopForVR()
	waitStatus(t, st, "tied", func(s state.AppStatus) bool { return !s.Running })
	if s := st.Get().Apps["late"]; s.Waiting() {
		t.Fatalf("late still waits: %+v", s)
	}
	if m.Running("tied") || !m.Running("loose") || !m.Running("booter") {
		t.Fatalf("tied %v, loose %v, booter %v", m.Running("tied"), m.Running("loose"), m.Running("booter"))
	}
}

// An event app runs once as the booter starts and once as it quits, each
// time with its own arguments, and never by hand.
func TestEventApp(t *testing.T) {
	dir := t.TempDir()
	prog := filepath.Join(dir, "event.sh")
	if err := os.WriteFile(prog, []byte("#!/bin/sh\nfor a; do printf '[%s]' \"$a\"; done >> \"$0.$1\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	out := func(name string) string {
		data, _ := os.ReadFile(prog + "." + name)
		return string(data)
	}
	st := state.New()
	m := New(st)
	m.exitWait = 300 * time.Millisecond
	// Another one that runs already does not keep the event from running.
	m.running = func(string, []string) handle { t.Error("looked for a running app"); return nil }
	m.resolve = func(string) (apps.Entry, error) {
		return apps.Entry{Path: prog, Args: []string{"app"}}, nil
	}
	m.SetApps([]options.App{
		{ID: "cmd", Name: "cmd", Kind: options.KindCommand, Command: prog, Event: true, StartArgs: "cmd 'on 1'", ExitArgs: "cmd off"},
		{ID: "app", Name: "app", Kind: options.KindApp, Event: true, StartArgs: "'on 1'", ExitArgs: "off"},
		{ID: "slow", Name: "slow", Kind: options.KindCommand, Command: "sleep", Event: true, StartArgs: "0", ExitArgs: "300"},
	})

	if err := m.Start("cmd"); err == nil {
		t.Error("an event app started by hand")
	}
	m.AutoStart(options.StartOnBooter)
	if len(st.Get().Apps) != 0 {
		t.Fatalf("an event ran at another time: %+v", st.Get().Apps)
	}
	// SteamVR coming back runs nothing again.
	for range 2 {
		m.AutoStart(options.StartOnSteamVR)
		for _, id := range []string{"cmd", "app", "slow"} {
			if s := waitStatus(t, st, id, func(s state.AppStatus) bool { return !s.Running }); s.Failed {
				t.Fatalf("%s: %+v", id, s)
			}
		}
	}
	if out("cmd") != "[cmd][on 1]" || out("app") != "[app][on 1]" {
		t.Fatalf("at the start: %q, %q", out("cmd"), out("app"))
	}

	began := time.Now()
	m.Shutdown()
	m.Shutdown()
	if d := time.Since(began); d > 3*time.Second {
		t.Errorf("the slow event held the end up for %v", d)
	}
	if out("cmd") != "[cmd][on 1][cmd][off]" || out("app") != "[app][on 1][app][off]" {
		t.Fatalf("at the end: %q, %q", out("cmd"), out("app"))
	}
}
