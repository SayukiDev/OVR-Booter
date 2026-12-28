// Package launcher starts the registered apps and keeps track of them. An
// app is either tied to the booter, and then always stops with it, however
// the booter ends, or detached, and then outlives it.
package launcher

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"OVR-Booter/internal/logs"
	"OVR-Booter/internal/state"
	"OVR-Booter/options"
	"OVR-Booter/pkg/apps"

	"go.uber.org/zap"
)

// grace is how long an app asked to stop is given before it is killed.
const grace = 3 * time.Second

// exitWait is how long the booter that quits waits for the event apps it
// runs then.
const exitWait = 10 * time.Second

// appKeyEnv is where SteamVR tells a program it starts which app it is. An
// app started by the booter must not inherit it: SteamVR would take the app
// for the booter itself, and give it the booter's bindings instead of its
// own, so that an overlay as WayVR gets no input and shows nothing.
const appKeyEnv = "STEAMVR_APPKEY"

// withoutAppKey returns env without the booter's app key.
func withoutAppKey(env []string) []string {
	out := env[:0:0]
	for _, kv := range env {
		if key, _, _ := strings.Cut(kv, "="); strings.EqualFold(key, appKeyEnv) {
			continue
		}
		out = append(out, kv)
	}
	return out
}

// spec is what to run for an app.
type spec struct {
	// shell is a command line for the system's shell to run. Without one,
	// path is run with args.
	shell string
	path  string
	args  []string
	dir   string
}

// handle is a started app, as the system knows it.
type handle interface {
	// wait blocks until the app has ended, and reports how.
	wait() error
	// stop asks the app and all it started to end, and kills what is left
	// of them after the grace. It does not block.
	stop()
}

type proc struct {
	h handle
	// detached also holds for an app found running: the booter did not
	// start it, and does not end it as it quits.
	detached bool
	// found says the app ran already when it was to start.
	found bool
	// stopping says the app was asked to stop: its end is then no failure.
	stopping bool
	done     chan struct{}
}

// Manager starts and stops the apps of the settings, and writes what
// becomes of them to the shared state.
type Manager struct {
	st  *state.Store
	log *zap.Logger
	// resolve reads an installed app again; a test sets another.
	resolve func(source string) (apps.Entry, error)
	// running looks for an app that runs already; a test sets another.
	running func(path string, args []string) handle

	// second is how long a second of an app's delay takes; a test sets a
	// shorter one.
	second time.Duration
	// exitWait is the constant; a test sets a shorter one.
	exitWait time.Duration

	mu    sync.Mutex
	apps  []options.App
	procs map[string]*proc
	// waiting holds the timers of the apps that wait out their delay
	// before they start, by their IDs.
	waiting map[string]*time.Timer
	// fired holds the IDs of the event apps whose run at the start is done:
	// SteamVR coming back does not bring another.
	fired  map[string]bool
	closed bool
}

func New(st *state.Store) *Manager {
	return &Manager{st: st, log: logs.Named("launcher"), resolve: apps.Resolve, running: findRunning,
		second: time.Second, exitWait: exitWait,
		procs: map[string]*proc{}, waiting: map[string]*time.Timer{}, fired: map[string]bool{}}
}

// SetApps gives the manager the apps of the settings as they are now. An
// app that is no longer among them stops, unless it is detached, and one
// that no longer starts with the booter does not wait to any more.
func (m *Manager) SetApps(list []options.App) {
	keep, auto := map[string]bool{}, map[string]bool{}
	for _, a := range list {
		keep[a.ID] = true
		auto[a.ID] = a.AutoStart || a.Event
	}
	m.mu.Lock()
	m.apps = list
	var unwaited []string
	for id := range m.waiting {
		if !auto[id] && m.unwait(id) {
			unwaited = append(unwaited, id)
		}
	}
	var gone []*proc
	for id, p := range m.procs {
		if !keep[id] && !p.detached && !p.stopping {
			p.stopping = true
			gone = append(gone, p)
		}
	}
	m.mu.Unlock()
	for _, id := range unwaited {
		m.st.SetApp(id, state.AppStatus{})
	}
	for _, p := range gone {
		p.h.stop()
	}
}

// unwait has the app with an ID wait no more to start, and reports whether
// it did wait. m.mu is held.
func (m *Manager) unwait(id string) bool {
	t := m.waiting[id]
	if t == nil {
		return false
	}
	t.Stop()
	delete(m.waiting, id)
	return true
}

// startLater starts the app with an ID once delay has passed, unless it is
// started or stopped by hand before.
func (m *Manager) startLater(a options.App, delay time.Duration) {
	id := a.ID
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.procs[id] != nil || m.waiting[id] != nil || a.Event && m.fired[id] {
		return
	}
	var t *time.Timer
	t = time.AfterFunc(delay, func() {
		m.mu.Lock()
		// Another timer, or none, says the wait was called off as this one
		// fired.
		mine := m.waiting[id] == t
		if mine {
			delete(m.waiting, id)
		}
		m.mu.Unlock()
		if mine {
			_ = m.start(id, false)
		}
	})
	m.waiting[id] = t
	m.log.Info("アプリを遅延起動します", zap.String("name", a.Name), zap.Duration("delay", delay))
	m.st.SetApp(id, state.AppStatus{StartAt: time.Now().Add(delay)})
}

// Apps returns the apps as they were last given.
func (m *Manager) Apps() []options.App {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]options.App(nil), m.apps...)
}

// Running reports whether the app with an ID was started and has not ended.
func (m *Manager) Running(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.procs[id] != nil
}

func (m *Manager) find(id string) (options.App, bool) {
	for _, a := range m.apps {
		if a.ID == id {
			return a, true
		}
	}
	return options.App{}, false
}

// specOf works out what to run for an app.
func (m *Manager) specOf(a options.App) (spec, error) {
	home, _ := os.UserHomeDir()
	if a.Kind != options.KindApp {
		line := strings.TrimSpace(a.Command)
		if line == "" {
			return spec{}, errors.New("コマンドが空です")
		}
		dir := a.WorkDir
		if dir == "" {
			// A program named by its path starts beside itself, as it would
			// from a file manager: many look there for their files.
			if path := options.CommandPath(line); path != "" {
				if info, err := os.Stat(path); err == nil && !info.IsDir() {
					dir = filepath.Dir(path)
				}
			}
		}
		if dir == "" {
			dir = home
		}
		return spec{shell: line, dir: dir}, nil
	}

	// The source is read again, to follow an update of the app; gone, the
	// app starts as it did when it was chosen.
	e, err := m.resolve(a.Source)
	if err != nil {
		if a.Path == "" {
			return spec{}, fmt.Errorf("アプリが見つかりません: %s", a.Source)
		}
		e = apps.Entry{Path: a.Path, Args: a.Args}
	}
	path, err := exec.LookPath(e.Path)
	if err != nil {
		return spec{}, fmt.Errorf("実行ファイルが見つかりません: %s", e.Path)
	}
	dir := a.WorkDir
	if dir == "" {
		dir = e.WorkDir
	}
	if dir == "" {
		dir = home
	}
	return spec{path: path, args: e.Args, dir: dir}, nil
}

// prepare is specOf with arguments added, once the folder is known to be
// there.
func (m *Manager) prepare(a options.App, args string) (spec, error) {
	sp, err := m.specOf(a)
	if err != nil {
		return spec{}, err
	}
	if args = strings.TrimSpace(args); args != "" {
		if sp.shell != "" {
			sp.shell += " " + args
		} else {
			sp.args = append(sp.args[:len(sp.args):len(sp.args)], options.SplitArgs(args)...)
		}
	}
	if sp.dir != "" {
		if info, err := os.Stat(sp.dir); err != nil || !info.IsDir() {
			return spec{}, fmt.Errorf("作業ディレクトリがありません: %s", sp.dir)
		}
	}
	return sp, nil
}

// Start starts the app with an ID by hand, unless it is running: one that
// waits out its delay starts now. Why it could not is returned, and written
// to the state as well. An event app does not start by hand.
func (m *Manager) Start(id string) error {
	return m.start(id, true)
}

func (m *Manager) start(id string, byHand bool) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return errors.New("終了処理中です")
	}
	a, ok := m.find(id)
	if !ok {
		return errors.New("登録されていないアプリです")
	}
	if a.Event && byHand {
		return errors.New("イベントモードのアプリは手動で起動できません")
	}
	if m.procs[id] != nil || a.Event && m.fired[id] {
		return nil
	}
	// Whatever comes of the start, the state it writes ends the wait.
	m.unwait(id)

	args := ""
	if a.Event {
		args = a.StartArgs
		m.fired[id] = true
	}
	sp, err := m.prepare(a, args)
	var h handle
	// An app that runs already, started by hand or left by a booter before
	// this one, is not started a second time: the booter follows the one
	// there is. What a command line runs cannot be told from outside.
	// An event is run for what it does, whatever else runs.
	if err == nil && sp.shell == "" && !a.Event {
		if found := m.running(sp.path, sp.args); found != nil {
			p := &proc{h: found, detached: true, found: true, done: make(chan struct{})}
			m.procs[id] = p
			m.log.Info("アプリはすでに実行中です。起動せずに追跡します", zap.String("name", a.Name))
			m.st.SetApp(id, state.AppStatus{Running: true, External: true})
			go m.watch(id, a.Name, p)
			return nil
		}
	}
	if err == nil {
		h, err = startProc(sp, a.Detached)
	}
	if err != nil {
		m.log.Error("アプリを起動できませんでした", zap.String("name", a.Name), zap.Error(err))
		m.st.SetApp(id, state.AppStatus{Note: err.Error(), Failed: true})
		return err
	}

	p := &proc{h: h, detached: a.Detached, done: make(chan struct{})}
	m.procs[id] = p
	m.log.Info("アプリを起動しました", zap.String("name", a.Name), zap.Bool("detached", a.Detached))
	m.st.SetApp(id, state.AppStatus{Running: true})
	go m.watch(id, a.Name, p)
	return nil
}

// watch waits for a started app to end and writes how it did.
func (m *Manager) watch(id, name string, p *proc) {
	err := p.h.wait()

	m.mu.Lock()
	if m.procs[id] == p {
		delete(m.procs, id)
	}
	stopped := p.stopping
	m.mu.Unlock()

	status := state.AppStatus{Note: "終了しました"}
	switch {
	case stopped:
		status.Note = "停止しました"
	case err != nil && !p.found:
		status = state.AppStatus{Note: "異常終了しました (" + exitText(err) + ")", Failed: true}
	}
	m.log.Info("アプリが終了しました", zap.String("name", name), zap.String("result", status.Note))
	m.st.SetApp(id, status)
	close(p.done)
}

// exitText says how a process ended, for the user.
func exitText(err error) string {
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		if code := ee.ExitCode(); code >= 0 {
			return fmt.Sprintf("終了コード %d", code)
		}
		return ee.String()
	}
	return err.Error()
}

// Stop asks the app with an ID to stop, if the booter started it. It does
// not wait for the app to end: the state follows as it does. An app that
// waits out its delay does not start. An event app is left alone.
func (m *Manager) Stop(id string) {
	m.mu.Lock()
	if a, ok := m.find(id); ok && a.Event {
		m.mu.Unlock()
		return
	}
	p := m.procs[id]
	if p != nil {
		p.stopping = true
	}
	unwaited := m.unwait(id)
	m.mu.Unlock()
	if unwaited {
		m.log.Info("アプリの遅延起動を取り消しました", zap.String("id", id))
		m.st.SetApp(id, state.AppStatus{Note: "起動を取り消しました"})
	}
	if p != nil {
		p.h.stop()
	}
}

// StopForVR stops the apps that go with SteamVR, as it is gone and the
// booter stays: those running that are not detached, and those that wait
// out their delay, but for the apps that start with the booter, SteamVR or
// not, and the event apps. It does not wait for them to end.
func (m *Manager) StopForVR() {
	m.mu.Lock()
	var ids []string
	for _, a := range m.apps {
		if a.Event || a.AutoStart && a.StartsOn() == options.StartOnBooter {
			continue
		}
		if p := m.procs[a.ID]; (p != nil && !p.detached && !p.stopping) || m.waiting[a.ID] != nil {
			ids = append(ids, a.ID)
		}
	}
	m.mu.Unlock()
	for _, id := range ids {
		m.Stop(id)
	}
}

// AutoStart starts the apps that start by themselves on an occasion,
// options.StartOnBooter or options.StartOnSteamVR: at once, or each after
// its own delay, counted from now. The event apps do too, but once only.
func (m *Manager) AutoStart(on string) {
	for _, a := range m.Apps() {
		switch {
		case !a.AutoStart && !a.Event || a.StartsOn() != on:
		case a.StartDelay > 0:
			m.startLater(a, time.Duration(a.StartDelay)*m.second)
		default:
			_ = m.start(a.ID, false)
		}
	}
}

// runExits runs the event apps as the booter quits, all at once, and waits
// for those that are not detached. One that takes too long is stopped.
func (m *Manager) runExits(events []options.App) {
	type run struct {
		name string
		h    handle
		done chan struct{}
	}
	var tied []run
	for _, a := range events {
		sp, err := m.prepare(a, a.ExitArgs)
		var h handle
		if err == nil {
			h, err = startProc(sp, a.Detached)
		}
		if err != nil {
			m.log.Error("終了時のイベントを実行できませんでした", zap.String("name", a.Name), zap.Error(err))
			continue
		}
		m.log.Info("終了時のイベントを実行しました", zap.String("name", a.Name), zap.Bool("detached", a.Detached))
		r := run{a.Name, h, make(chan struct{})}
		go func() {
			defer close(r.done)
			if err := r.h.wait(); err != nil {
				m.log.Warn("終了時のイベントが異常終了しました", zap.String("name", r.name), zap.String("result", exitText(err)))
			}
		}()
		if !a.Detached {
			tied = append(tied, r)
		}
	}
	limit, cancel := context.WithTimeout(context.Background(), m.exitWait)
	defer cancel()
	for _, r := range tied {
		select {
		case <-r.done:
		case <-limit.Done():
			// Those that have ended by now are not to be stopped.
			select {
			case <-r.done:
			default:
				m.log.Warn("終了時のイベントが時間内に終わらないため停止します", zap.String("name", r.name))
				r.h.stop()
			}
		}
	}
}

// Shutdown runs the event apps for the booter's end, then stops every app
// that is not detached and waits until they have ended, as the booter quits.
// Nothing starts after it.
func (m *Manager) Shutdown() {
	m.mu.Lock()
	var events []options.App
	if !m.closed {
		for _, a := range m.apps {
			if a.Event {
				events = append(events, a)
			}
		}
	}
	m.closed = true
	for id := range m.waiting {
		m.unwait(id)
	}
	m.mu.Unlock()

	// The other apps still run then: an event may have something to tell
	// them.
	m.runExits(events)

	m.mu.Lock()
	var tied []*proc
	for _, p := range m.procs {
		if !p.detached {
			p.stopping = true
			tied = append(tied, p)
		}
	}
	m.mu.Unlock()

	for _, p := range tied {
		p.h.stop()
	}
	// Past the grace they are killed, which takes a moment more. Should one
	// still be there, what ties it to the booter's process ends it.
	limit := time.After(grace + 2*time.Second)
	for _, p := range tied {
		select {
		case <-p.done:
		case <-limit:
			m.log.Warn("アプリの終了を待ちきれませんでした")
			return
		}
	}
}
