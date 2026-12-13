package overlay

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/png"
	"runtime"
	"sync/atomic"
	"time"

	"OVR-Booter/internal/logs"
	"OVR-Booter/internal/state"
	"OVR-Booter/options"
	"OVR-Booter/pkg/openvr"

	"github.com/egoist/mygo/ui"
	"go.uber.org/zap"
)

const (
	frameInterval  = 11 * time.Millisecond
	hiddenInterval = 100 * time.Millisecond
	retryInterval  = 3 * time.Second
	// A session that failed is not left at once, nor made again soon:
	// SteamVR has been seen to fall when an app left it a moment after it
	// connected, and again when the app came back while the compositor was
	// still down. What failed is tried again every faultRetry within the
	// session, which is given up after faultLimit, and the next one waits
	// sessionRetry, twice as long after each that fails, up to
	// sessionRetryMax.
	faultRetry      = 2 * time.Second
	faultLimit      = 15 * time.Second
	sessionRetry    = 15 * time.Second
	sessionRetryMax = 2 * time.Minute
	// steadyAfter is how long a session has to last for the next failure
	// to count as the first again.
	steadyAfter = time.Minute
	// serverInterval is how often a session looks whether SteamVR's server
	// still runs, and leaveLimit how long a session is given to leave
	// SteamVR before it is left behind: a call to a server that is gone
	// may never return.
	serverInterval = time.Second
	leaveLimit     = 3 * time.Second
	// widthMeters is the width SteamVR is told the tab has; the dashboard
	// fits it into its own frame.
	widthMeters = 2.5
	// scrollStep is how far a full push of the stick scrolls the list in
	// one event, in the view's units.
	scrollStep = 48
)

// Host shows the panel as a tab of SteamVR's dashboard. It connects when
// SteamVR is up and keeps trying while it is not; it never starts SteamVR.
type Host struct {
	st    *state.Store
	panel *Panel
	// Dir is where the application manifest is kept, and Icon the PNG shown
	// for the tab in the dashboard's bar. Both are set before Run.
	Dir  string
	Icon []byte
	// Quit, if set, is called as SteamVR quits: the booter goes with it.
	// It is called from the overlay's goroutine.
	Quit func()
	// Connected, if set, is called each time a session with SteamVR is
	// ready, from the overlay's goroutine.
	Connected func()
	// Lost, if set, is called as SteamVR is gone and the booter stays:
	// once for each time it goes, from the overlay's goroutine. It is not
	// called for a session that only failed, SteamVR still running.
	Lost func()
	// Delay is how long Run waits before it first connects. SteamVR starts
	// the booter while it is still coming up itself: its compositor is
	// then a moment old, and best left alone a little longer.
	Delay time.Duration
	// VR says SteamVR started the booter. Only then does a connection
	// that ends by an error end the booter, and only with the setting
	// for it on: SteamVR starts the booter again as it comes back, which
	// nothing does for one started by hand.
	VR bool

	// follow is whether SteamVR should start the booter with itself, and
	// followVer counts its changes; dirty says the panel has to be drawn
	// again.
	follow    atomic.Bool
	followVer atomic.Int64
	dirty     atomic.Bool
	// quitOnError is the setting to quit as the connection ends by an
	// error.
	quitOnError atomic.Bool
}

// errLost says SteamVR's server ended under a session, without a word.
var errLost = fmt.Errorf("%w: its server ended", openvr.ErrNotRunning)

func NewHost(opt *options.Options, st *state.Store, l Launcher) *Host {
	h := &Host{st: st, panel: &Panel{L: l, St: st}}
	h.follow.Store(opt.FollowSteamVR)
	h.quitOnError.Store(opt.QuitOnVRError)
	opt.AddHook(func(o *options.Options) error {
		if h.follow.Swap(o.FollowSteamVR) != o.FollowSteamVR {
			h.followVer.Add(1)
		}
		h.quitOnError.Store(o.QuitOnVRError)
		// The apps may have changed: their names, their order.
		h.dirty.Store(true)
		return nil
	})
	st.Subscribe(func() { h.dirty.Store(true) })
	return h
}

func sleep(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	select {
	case <-ctx.Done():
		return false
	case <-time.After(d):
		return true
	}
}

// Run shows the tab until ctx is done or SteamVR quits. It needs a
// goroutine of its own.
func (h *Host) Run(ctx context.Context) {
	log := logs.Named("vr")
	// What the log said last, not to say it again every few seconds.
	waiting, failed := false, ""
	if !sleep(ctx, h.Delay) {
		return
	}
	again := sessionRetry
	// had says there has been a session: SteamVR not running after one
	// is gone, however the session ended.
	had := false
	for ctx.Err() == nil {
		began := time.Now()
		quit, connected, err := h.connect(ctx)
		// A session that ended by an error, or SteamVR gone since the last
		// one: the booter SteamVR started may go with it.
		lost := connected && err != nil || had && errors.Is(err, openvr.ErrNotRunning)
		if lost && !quit && h.VR && h.quitOnError.Load() && h.Quit != nil {
			log.Warn("SteamVR との接続がエラーで切れたため終了します", zap.Error(err))
			quit = true
		}
		had = had || connected
		// gone says SteamVR is not there any more, after it was.
		gone := had && errors.Is(err, openvr.ErrNotRunning)
		wait := retryInterval
		if connected && err != nil && !quit {
			if time.Since(began) >= steadyAfter {
				again = sessionRetry
			}
			wait = again
			again = min(2*again, sessionRetryMax)
			log.Warn("SteamVR との接続をやり直します", zap.Duration("after", wait), zap.Error(err))
		}
		switch {
		case quit:
			log.Info("SteamVR が終了しました")
			h.st.SetVR(state.VRSearching, nil)
			if h.Quit != nil {
				h.Quit()
				return
			}
		case err == nil:
			return
		case errors.Is(err, openvr.ErrNotRunning):
			if !waiting {
				waiting = true
				log.Info("SteamVR を待っています")
			}
			h.st.SetVR(state.VRSearching, nil)
		default:
			if failed != err.Error() {
				failed = err.Error()
				log.Error("SteamVR に接続できません", zap.Error(err))
			}
			h.st.SetVR(state.VRError, err)
		}
		if gone {
			// Until the next session there is no SteamVR to lose.
			had = false
			if h.Lost != nil {
				h.Lost()
			}
		}
		if !sleep(ctx, wait) {
			return
		}
	}
}

// connect runs one SteamVR session. quit says SteamVR ended it by quitting,
// and connected that there was a session at all: an error is then of the
// session, not of getting one.
//
// SteamVR that crashes sends no quit event, and the session goes on with
// nothing to show: its calls fail quietly, or do not return. So the server's
// process is watched from here, and its end ends the session with errLost.
func (h *Host) connect(ctx context.Context) (quit, connected bool, err error) {
	type result struct {
		quit, connected bool
		err             error
	}
	sctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var up atomic.Bool
	done := make(chan result, 1)
	// A session lives on a goroutine locked to its thread, which ends with
	// it: openvr.Init locks, and the thread is not reused.
	go func() {
		quit, connected, err := h.session(sctx, &up)
		done <- result{quit, connected, err}
	}()

	// leave has the session end, and waits for it only so long.
	leave := func() (r result, ok bool) {
		cancel()
		select {
		case r = <-done:
			return r, true
		case <-time.After(leaveLimit):
			logs.Named("vr").Warn("SteamVR との接続を閉じられませんでした")
			return r, false
		}
	}

	var server *openvr.Server
	defer func() {
		if server != nil {
			server.Close()
		}
	}()
	tick := time.NewTicker(serverInterval)
	defer tick.Stop()
	for {
		select {
		case r := <-done:
			return r.quit, r.connected, r.err
		case <-ctx.Done():
			r, _ := leave()
			return r.quit, up.Load(), r.err
		case <-tick.C:
			if !up.Load() {
				continue
			}
			// The server is the one that ran as the session began: one
			// started since is not the session's.
			if server == nil {
				server = openvr.FindServer()
				continue
			}
			if server.Alive() {
				continue
			}
			logs.Named("vr").Warn("SteamVR のプロセスが終了しました")
			leave()
			return false, true, errLost
		}
	}
}

// autoLaunch tells SteamVR how to start the booter and whether to do so
// with itself. Why it could not goes to the state, for the window.
func (h *Host) autoLaunch(vr *openvr.Session) {
	path, err := writeManifest(h.Dir, runtime.GOOS)
	if err == nil {
		err = vr.RegisterManifest(path)
	}
	if err == nil {
		err = vr.SetAutoLaunch(AppKey, h.follow.Load())
	}
	if err != nil {
		logs.Named("vr").Warn("SteamVR に自動起動を設定できませんでした", zap.Error(err))
	} else {
		logs.Named("vr").Info("SteamVR の自動起動を設定しました", zap.Bool("enabled", h.follow.Load()))
	}
	h.st.SetAutoLaunchErr(err)
}

// thumbnail is the icon as the pixels SetRaw takes.
func thumbnail(icon []byte) (pix []byte, w, hh int, ok bool) {
	img, _, err := image.Decode(bytes.NewReader(icon))
	if err != nil {
		return nil, 0, 0, false
	}
	rgba := image.NewRGBA(image.Rect(0, 0, img.Bounds().Dx(), img.Bounds().Dy()))
	draw.Draw(rgba, rgba.Bounds(), img, img.Bounds().Min, draw.Src)
	return rgba.Pix, rgba.Rect.Dx(), rgba.Rect.Dy(), true
}

// session is one connection to SteamVR, from making it to leaving it. up is
// set once it is made.
func (h *Host) session(ctx context.Context, up *atomic.Bool) (quit, connected bool, err error) {
	log := logs.Named("vr")
	vr, err := openvr.Init()
	if err != nil {
		return false, false, err
	}
	up.Store(true)
	began := time.Now()
	defer vr.Close()
	// A session that failed is held for a while before it is left. This
	// runs before the overlays are destroyed.
	hold := func() {
		if err != nil {
			sleep(ctx, faultLimit-time.Since(began))
		}
	}

	followVer := h.followVer.Load()
	h.autoLaunch(vr)

	ov, thumb, err := vr.CreateDashboardOverlay(AppKey, AppName)
	if err != nil {
		hold()
		return false, true, err
	}
	defer ov.Destroy()
	defer thumb.Destroy()
	defer hold()

	// setup makes the tab ready for the pointer, and is done again within
	// the session until it works.
	setup := func() error {
		_ = ov.SetWidthInMeters(widthMeters)
		// The dashboard's pointer works the tab: its events come in the
		// view's units.
		if err := ov.SetMouseInput(Width, Height); err != nil {
			return err
		}
		_ = ov.SetFlag(openvr.FlagSendScroll, true)
		if pix, w, hh, ok := thumbnail(h.Icon); ok {
			if err := thumb.SetRaw(pix, w, hh); err != nil {
				log.Warn("ダッシュボードのアイコンを設定できませんでした", zap.Error(err))
			}
		}
		return nil
	}

	h.st.SetVR(state.VRConnected, nil)
	log.Info("SteamVR に接続しました")

	tt := ui.NewTesterWith(h.panel.View, Width, Height, ui.TesterOptions{Dark: true})
	tt.SetScale(Scale)

	var (
		tex     *openvr.Texture
		rawOnly bool
		frame   []byte
		last    []byte
		// first has the tab given an image before it is ever opened: the
		// dashboard shows it at once then.
		first     = true
		pressed   bool
		pressX    float32
		pressY    float32
		seed      = Seed()
		dark      = Dark()
		lastFrame = time.Now()
		// ready says setup worked. faultSince is when what SteamVR refuses
		// was first refused, the zero time while all is well, and retryAt
		// when to ask it again.
		ready      bool
		faultSince time.Time
		retryAt    time.Time
	)
	// fault notes what SteamVR refused. It reports whether the session is
	// to be given up: the refusals have gone on for too long.
	fault := func(what string, err error) bool {
		now := time.Now()
		if faultSince.IsZero() {
			faultSince = now
			log.Warn(what, zap.Error(err))
		}
		retryAt = now.Add(faultRetry)
		return now.Sub(faultSince) >= faultLimit
	}
	defer func() {
		if tex != nil {
			tex.Release()
		}
	}()
	h.dirty.Store(true)

	for {
		turn := time.Now()

		if v := h.followVer.Load(); v != followVer {
			followVer = v
			h.autoLaunch(vr)
		}

		for {
			ev, ok := vr.PollEvent()
			if !ok {
				break
			}
			if ev.Type == openvr.EventQuit {
				return true, true, nil
			}
		}

		if !ready && !time.Now().Before(retryAt) {
			if err := setup(); err != nil {
				if fault("ダッシュボードのタブを設定できません。再試行します", err) {
					return false, true, err
				}
			} else {
				ready, faultSince = true, time.Time{}
				if h.Connected != nil {
					h.Connected()
				}
			}
		}

		redraw := h.dirty.Swap(false)
		if s, d := Seed(), Dark(); s != seed || d != dark {
			seed, dark, redraw = s, d, true
		}

		for {
			ev, ok := ov.PollPointer()
			if !ok {
				break
			}
			// The pointer's Y grows upward, the view's downward.
			x, y := ev.X, Height-ev.Y
			switch ev.Type {
			case openvr.EventMouseMove:
				tt.Move(x, y)
				redraw = true
			case openvr.EventMouseButtonDown:
				if ev.Button == openvr.MouseLeft && !pressed {
					pressed, pressX, pressY = true, x, y
					tt.Move(x, y)
					tt.Press(x, y)
					redraw = true
				}
			case openvr.EventMouseButtonUp:
				if ev.Button == openvr.MouseLeft && pressed {
					pressed = false
					// Pulling the trigger moves the controller: the tile
					// pressed is the one under the pull, not the release.
					tt.Release(pressX, pressY)
					tt.Move(x, y)
					redraw = true
				}
			case openvr.EventScrollSmooth:
				// The scroll has no place of its own: the list fills the
				// panel under its title.
				tt.Wheel(Width/2, Height/2, -ev.X*scrollStep, -ev.Y*scrollStep)
				redraw = true
			case openvr.EventFocusLeave, openvr.EventOverlayHidden:
				if pressed {
					pressed = false
					tt.CancelPress()
				}
				tt.Move(-1, -1)
				redraw = true
			case openvr.EventOverlayShown:
				redraw = true
			}
		}

		now := time.Now()
		shown := ov.Visible()
		if !ready {
			// Nothing is shown before the tab is set up.
			if redraw {
				h.dirty.Store(true)
			}
		} else if shown || first {
			tt.Advance(now.Sub(lastFrame))
			if redraw || first || tt.FramePending() {
				tt.Frame()
			}
			img := tt.Image()
			b := img.Bounds()
			frame = append(frame[:0], img.Pix...)
			if !bytes.Equal(frame, last) && !now.Before(retryAt) {
				if err := upload(ov, &tex, &rawOnly, frame, img.Stride, b.Dx(), b.Dy()); err != nil {
					// The image stays unsent, and is sent again later.
					if fault("オーバーレイの画像を送信できません。再試行します", err) {
						return false, true, err
					}
				} else {
					last = append(last[:0], frame...)
					first = false
					if !faultSince.IsZero() {
						faultSince = time.Time{}
						log.Info("オーバーレイの画像を送信できました")
					}
				}
			}
		} else if redraw {
			// Drawn as the tab is opened again.
			h.dirty.Store(true)
		}
		lastFrame = now

		wait := frameInterval
		if !shown {
			wait = hiddenInterval
		}
		// A turn is that long from its start, whatever its drawing took.
		if !sleep(ctx, wait-time.Since(turn)) {
			return false, true, nil
		}
	}
}

// upload gives the overlay its image: through a texture, which SteamVR
// shows without a blink as it changes, or as raw pixels where a texture
// cannot be had.
func upload(ov *openvr.Overlay, tex **openvr.Texture, rawOnly *bool, pix []byte, stride, width, height int) error {
	log := logs.Named("vr")
	if !*rawOnly {
		if t := *tex; t != nil {
			if w, hh := t.Size(); w != width || hh != height {
				t.Release()
				*tex = nil
			}
		}
		if *tex == nil {
			t, err := openvr.NewTexture(width, height)
			if err != nil {
				// Where there is no texture to share, raw pixels are the way.
				if !errors.Is(err, openvr.ErrNoTexture) {
					log.Warn("オーバーレイのテクスチャを作成できません。画像を直接送信します", zap.Error(err))
				}
				*rawOnly = true
			} else {
				*tex = t
			}
		}
	}
	if t := *tex; t != nil && !*rawOnly {
		err := t.Update(pix, stride)
		if err == nil {
			err = ov.SetTexture(t)
		}
		if err == nil {
			return nil
		}
		log.Warn("オーバーレイのテクスチャを使用できません。画像を直接送信します", zap.Error(err))
		t.Release()
		*tex, *rawOnly = nil, true
	}
	return ov.SetRaw(pix, width, height)
}
