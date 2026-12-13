package openvr

import (
	"errors"
	"fmt"

	vr "github.com/SayukiDev/openvr-go/openvr"
)

// Events of an overlay that takes SteamVR's own pointer, as a tab of the
// dashboard does.
const (
	EventMouseMove       = uint32(vr.VREventMouseMove)
	EventMouseButtonDown = uint32(vr.VREventMouseButtonDown)
	EventMouseButtonUp   = uint32(vr.VREventMouseButtonUp)
	EventScrollSmooth    = uint32(vr.VREventScrollSmooth)
	EventOverlayShown    = uint32(vr.VREventOverlayShown)
	EventOverlayHidden   = uint32(vr.VREventOverlayHidden)
	// EventFocusLeave says the pointer left the overlay.
	EventFocusLeave = uint32(vr.VREventFocusLeave)
)

// FlagSendScroll has the overlay sent the stick's scrolling.
const FlagSendScroll = uint32(vr.VROverlayFlagsSendVRSmoothScrollEvents)

// MouseLeft is the Button of a pointer's trigger.
const MouseLeft = uint32(vr.VRMouseButtonLeft)

// PointerEvent is an event of SteamVR's pointer over an overlay. X and Y
// are in the units given to SetMouseInput, and Y grows upward: the bottom
// left of the overlay is 0,0. For a scroll they are how far it went.
type PointerEvent struct {
	Type   uint32
	X, Y   float32
	Button uint32
}

// CreateDashboardOverlay creates a tab of SteamVR's dashboard: the overlay
// that shows in it, and the thumbnail that stands for it in the dashboard's
// bar. SteamVR places both.
func (s *Session) CreateDashboardOverlay(key, name string) (main, thumb *Overlay, err error) {
	var mh, th vr.VROverlayHandle
	if err := overlayError("CreateDashboardOverlay", s.ov.CreateDashboardOverlay(key, name, &mh, &th)); err != nil {
		return nil, nil, err
	}
	return &Overlay{s: s, h: mh}, &Overlay{s: s, h: th}, nil
}

// SetMouseInput has the overlay take SteamVR's pointer, and gives the size
// its events are measured in.
func (o *Overlay) SetMouseInput(width, height float32) error {
	if err := overlayError("SetOverlayInputMethod", o.s.ov.SetOverlayInputMethod(o.h, vr.VROverlayInputMethodMouse)); err != nil {
		return err
	}
	scale := vr.HmdVector2{V: [2]float32{width, height}}
	return overlayError("SetOverlayMouseScale", o.s.ov.SetOverlayMouseScale(o.h, &scale))
}

// Visible reports whether the overlay shows: for a tab of the dashboard,
// whether the dashboard is open on it.
func (o *Overlay) Visible() bool { return o.s.ov.IsOverlayVisible(o.h) }

// PollPointer returns the next event sent to the overlay, if there is one,
// with what a pointer's event holds.
func (o *Overlay) PollPointer() (PointerEvent, bool) {
	var ev vr.VREvent
	if !o.s.ov.PollNextOverlayEvent(o.h, &ev) {
		return PointerEvent{}, false
	}
	p := PointerEvent{Type: ev.EventType}
	switch p.Type {
	case EventMouseMove, EventMouseButtonDown, EventMouseButtonUp:
		m := ev.Data.Mouse()
		p.X, p.Y, p.Button = m.X, m.Y, m.Button
	case EventScrollSmooth:
		sc := ev.Data.Scroll()
		p.X, p.Y = sc.Xdelta, sc.Ydelta
	}
	return p, true
}

// ErrNoApplications says this SteamVR has no applications interface.
var ErrNoApplications = errors.New("openvr: SteamVR has no " + vr.IVRApplicationsVersion)

func applicationError(op string, code vr.EVRApplicationError) error {
	if err := code.Err(); err != nil {
		return fmt.Errorf("openvr: %s: %w", op, err)
	}
	return nil
}

// RegisterManifest tells SteamVR of the applications in the manifest file
// at path, for good: it remembers them after it quits.
func (s *Session) RegisterManifest(path string) error {
	apps := vr.VRApplications()
	if apps == nil {
		return ErrNoApplications
	}
	return applicationError("AddApplicationManifest", apps.AddApplicationManifest(path, false))
}

// SetAutoLaunch has SteamVR start the application of a registered manifest
// as it starts itself, or no longer.
func (s *Session) SetAutoLaunch(key string, on bool) error {
	apps := vr.VRApplications()
	if apps == nil {
		return ErrNoApplications
	}
	if !apps.IsApplicationInstalled(key) {
		return fmt.Errorf("openvr: %s is not registered", key)
	}
	if apps.GetApplicationAutoLaunch(key) == on {
		return nil
	}
	return applicationError("SetApplicationAutoLaunch", apps.SetApplicationAutoLaunch(key, on))
}
