// Package openvr is the small part of OpenVR an overlay app needs: a session
// with SteamVR, its overlays and the controllers. The binding itself is
// github.com/SayukiDev/openvr-go; this package finds SteamVR's OpenVR library
// (openvr_api.dll, or libopenvr_api.so on Linux) and puts the calls an overlay
// makes into the shape this app uses.
package openvr

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
	"unsafe"

	vr "github.com/SayukiDev/openvr-go/openvr"
)

// Overlay flags (VROverlayFlags).
const (
	FlagSortWithNonSceneOverlays         = uint32(vr.VROverlayFlagsSortWithNonSceneOverlays)
	FlagMakeOverlaysInteractiveIfVisible = uint32(vr.VROverlayFlagsMakeOverlaysInteractiveIfVisible)
)

// Event types (EVREventType).
const (
	EventQuit = uint32(vr.VREventQuit)
)

// Controller roles (ETrackedControllerRole).
const (
	RoleLeftHand  = int(vr.TrackedControllerRoleLeftHand)
	RoleRightHand = int(vr.TrackedControllerRoleRightHand)
)

// Controller buttons (EVRButtonId), as bits of ControllerState.Pressed.
const (
	ButtonApplicationMenu = uint(vr.ButtonApplicationMenu)
	ButtonGrip            = uint(vr.ButtonGrip)
	ButtonA               = uint(vr.ButtonA)
	ButtonTrigger         = uint(vr.ButtonSteamVRTrigger)
)

// InvalidDevice is the tracked device index of no device.
const InvalidDevice = uint32(vr.TrackedDeviceIndexInvalid)

// HMD is the tracked device index of the headset.
const HMD = uint32(vr.TrackedDeviceIndexHmd)

// ErrNotRunning says SteamVR is not installed or not running: try again
// later.
var ErrNotRunning = errors.New("SteamVR is not running")

// ErrNoTexture says this system has no texture to share with SteamVR: an
// overlay is given its image as raw pixels there.
var ErrNoTexture = errors.New("openvr: no shared texture on this system")

// Matrix34 is HmdMatrix34_t: a row-major 3×4 transform, rotation in the
// left 3×3 and translation in the last column.
type Matrix34 [3][4]float32

// Identity returns the transform that moves nothing.
func Identity() Matrix34 {
	return Matrix34{{1, 0, 0, 0}, {0, 1, 0, 0}, {0, 0, 1, 0}}
}

// Mul returns the transform that applies b, then a.
func (a Matrix34) Mul(b Matrix34) Matrix34 {
	var m Matrix34
	for r := 0; r < 3; r++ {
		for c := 0; c < 4; c++ {
			m[r][c] = a[r][0]*b[0][c] + a[r][1]*b[1][c] + a[r][2]*b[2][c]
		}
		m[r][3] += a[r][3]
	}
	return m
}

// Event is the part of VREvent_t an overlay reads.
type Event struct {
	Type   uint32
	Device uint32
}

// ControllerState is the part of VRControllerState_t this package reads.
type ControllerState struct {
	Packet  uint32
	Pressed uint64
}

// Down reports whether button is held.
func (s ControllerState) Down(button uint) bool {
	return s.Pressed&(1<<button) != 0
}

// runtimePaths reads where SteamVR registered its runtime: the file
// openvrpaths.vrpath in dir, which every OpenVR app goes by.
func runtimePaths(dir string) []string {
	data, err := os.ReadFile(filepath.Join(dir, "openvrpaths.vrpath"))
	if err != nil {
		return nil
	}
	var paths struct {
		Runtime []string `json:"runtime"`
	}
	if json.Unmarshal(data, &paths) != nil {
		return nil
	}
	return paths.Runtime
}

var (
	loadMu sync.Mutex
	loaded bool
)

// load has the binding load the OpenVR library from where SteamVR put it. Until
// one is found it looks again on each call: SteamVR may be installed while
// this app runs.
func load() error {
	loadMu.Lock()
	defer loadMu.Unlock()
	if loaded {
		return nil
	}
	for _, p := range libraryCandidates() {
		if _, err := os.Stat(p); err != nil {
			continue
		}
		if err := vr.SetLibraryPath(p); err != nil {
			return err
		}
		if err := vr.Load(); err != nil {
			return err
		}
		loaded = true
		return nil
	}
	return fmt.Errorf("%w: %s not found", ErrNotRunning, libraryName)
}

func initError(err error) error {
	var ie *vr.InitError
	if !errors.As(err, &ie) {
		return err
	}
	switch ie.Code {
	// Without a path registry SteamVR was never run for this user.
	case vr.VRInitErrorInitInstallationNotFound, vr.VRInitErrorInitHmdNotFound, vr.VRInitErrorInitNoServerForBackgroundApp,
		vr.VRInitErrorInitPathRegistryNotFound:
		return fmt.Errorf("%w: %s", ErrNotRunning, ie.Description)
	}
	return fmt.Errorf("openvr init: %s (%d)", ie.Description, int32(ie.Code))
}

// Session is a connection to SteamVR as an overlay application. Its methods
// must all be called from the goroutine that called Init, which Init locks to
// its thread.
type Session struct {
	ov  *vr.IVROverlay
	sys *vr.IVRSystem
	// models is nil where SteamVR has no render models interface.
	models *vr.IVRRenderModels

	poses [vr.MaxTrackedDeviceCount]vr.TrackedDevicePose
}

// Init connects to SteamVR. It returns an error wrapping ErrNotRunning when
// SteamVR is not up, which is not a failure: the caller tries again later.
func Init() (*Session, error) {
	if err := load(); err != nil {
		return nil, err
	}
	runtime.LockOSThread()

	// Connecting as an overlay application launches SteamVR when it is not
	// running, and this app only waits for it. A background application
	// never launches it, so that is how to ask whether it is up.
	if err := vr.Init(vr.VRApplicationBackground); err != nil {
		runtime.UnlockOSThread()
		return nil, initError(err)
	}
	vr.Shutdown()

	if err := vr.Init(vr.VRApplicationOverlay); err != nil {
		runtime.UnlockOSThread()
		return nil, initError(err)
	}

	s := &Session{ov: vr.VROverlay(), sys: vr.VRSystem(), models: vr.VRRenderModels()}
	if s.ov == nil || s.sys == nil {
		vr.Shutdown()
		runtime.UnlockOSThread()
		return nil, errors.New("openvr: SteamVR has no " + vr.IVROverlayVersion + " / " + vr.IVRSystemVersion)
	}
	return s, nil
}

// Close disconnects from SteamVR.
func (s *Session) Close() {
	vr.Shutdown()
	runtime.UnlockOSThread()
}

func overlayError(op string, code vr.EVROverlayError) error {
	if err := code.Err(); err != nil {
		return fmt.Errorf("openvr: %s: %w", op, err)
	}
	return nil
}

// Overlay is one overlay of a Session.
type Overlay struct {
	s *Session
	h vr.VROverlayHandle
}

// CreateOverlay creates an overlay. key must be unique among all overlays of
// the system; name is what SteamVR shows for it.
func (s *Session) CreateOverlay(key, name string) (*Overlay, error) {
	var h vr.VROverlayHandle
	if err := overlayError("CreateOverlay", s.ov.CreateOverlay(key, name, &h)); err != nil {
		return nil, err
	}
	return &Overlay{s: s, h: h}, nil
}

func (o *Overlay) Destroy() { o.s.ov.DestroyOverlay(o.h) }

func (o *Overlay) SetFlag(flag uint32, on bool) error {
	return overlayError("SetOverlayFlag", o.s.ov.SetOverlayFlag(o.h, vr.VROverlayFlags(flag), on))
}

func (o *Overlay) SetAlpha(alpha float32) error {
	return overlayError("SetOverlayAlpha", o.s.ov.SetOverlayAlpha(o.h, alpha))
}

func (o *Overlay) SetWidthInMeters(m float32) error {
	return overlayError("SetOverlayWidthInMeters", o.s.ov.SetOverlayWidthInMeters(o.h, m))
}

// SetTransformAbsolute places the overlay in the standing play space.
func (o *Overlay) SetTransformAbsolute(m Matrix34) error {
	t := vr.HmdMatrix34{M: m}
	return overlayError("SetOverlayTransformAbsolute", o.s.ov.SetOverlayTransformAbsolute(o.h, vr.TrackingUniverseStanding, &t))
}

// SetTransformRelative attaches the overlay to a tracked device.
func (o *Overlay) SetTransformRelative(device uint32, m Matrix34) error {
	t := vr.HmdMatrix34{M: m}
	return overlayError("SetOverlayTransformTrackedDeviceRelative",
		o.s.ov.SetOverlayTransformTrackedDeviceRelative(o.h, vr.TrackedDeviceIndex(device), &t))
}

func (o *Overlay) Show() error { return overlayError("ShowOverlay", o.s.ov.ShowOverlay(o.h)) }
func (o *Overlay) Hide() error { return overlayError("HideOverlay", o.s.ov.HideOverlay(o.h)) }

// SetNoInput has the overlay take no input: the pointer goes through it.
func (o *Overlay) SetNoInput() error {
	return overlayError("SetOverlayInputMethod", o.s.ov.SetOverlayInputMethod(o.h, vr.VROverlayInputMethodNone))
}

// SetRaw uploads the overlay's image: width×height pixels of RGBA.
func (o *Overlay) SetRaw(pix []byte, width, height int) error {
	if len(pix) < width*height*4 || width <= 0 || height <= 0 {
		return errors.New("openvr: SetRaw: short buffer")
	}
	return overlayError("SetOverlayRaw", o.s.ov.SetOverlayRaw(o.h, unsafe.Pointer(&pix[0]), uint32(width), uint32(height), 4))
}

func decode(ev *vr.VREvent) Event {
	return Event{Type: ev.EventType, Device: uint32(ev.TrackedDeviceIndex)}
}

// PollEvent returns the next event sent to the overlay, if there is one.
func (o *Overlay) PollEvent() (Event, bool) {
	var ev vr.VREvent
	if !o.s.ov.PollNextOverlayEvent(o.h, &ev) {
		return Event{}, false
	}
	return decode(&ev), true
}

// PollEvent returns the next system event, if there is one.
func (s *Session) PollEvent() (Event, bool) {
	var ev vr.VREvent
	if !s.sys.PollNextEvent(&ev) {
		return Event{}, false
	}
	return decode(&ev), true
}

// ControllerIndex returns the tracked device index of the controller in a
// role, or InvalidDevice.
func (s *Session) ControllerIndex(role int) uint32 {
	return uint32(s.sys.GetTrackedDeviceIndexForControllerRole(vr.ETrackedControllerRole(role)))
}

// ControllerState reads the buttons of a controller.
func (s *Session) ControllerState(device uint32) (ControllerState, bool) {
	var st vr.VRControllerState
	if !s.sys.GetControllerState(vr.TrackedDeviceIndex(device), &st) {
		return ControllerState{}, false
	}
	return ControllerState{Packet: st.PacketNum, Pressed: st.ButtonPressed}, true
}

// Stick reads where a controller's thumbstick is held: x to the right and y
// forward, each -1 to 1. A controller without one is read by its trackpad,
// and it reports false for one with neither.
func (s *Session) Stick(device uint32) (x, y float32, ok bool) {
	var st vr.VRControllerState
	if !s.sys.GetControllerState(vr.TrackedDeviceIndex(device), &st) {
		return 0, 0, false
	}
	// Which of the axes it is differs by controller: each tells its kind.
	pad := -1
	for i := range st.Axis {
		var perr vr.ETrackedPropertyError
		kind := s.sys.GetInt32TrackedDeviceProperty(vr.TrackedDeviceIndex(device), vr.PropAxis0TypeInt32+vr.ETrackedDeviceProperty(i), &perr)
		if perr != vr.TrackedPropSuccess {
			continue
		}
		switch vr.EVRControllerAxisType(kind) {
		case vr.ControllerAxisJoystick:
			return st.Axis[i].X, st.Axis[i].Y, true
		case vr.ControllerAxisTrackPad:
			if pad < 0 {
				pad = i
			}
		}
	}
	if pad < 0 {
		return 0, 0, false
	}
	return st.Axis[pad].X, st.Axis[pad].Y, true
}

// LowerButton reports whether a controller's lower face button (X or A) is
// held. Most controllers send it as ButtonA. An Index controller sends its A
// as ButtonGrip, which a squeeze of its grip sets too: the two cannot be told
// apart there.
func (s *Session) LowerButton(device uint32, cs ControllerState) bool {
	if cs.Down(ButtonA) {
		return true
	}
	return cs.Down(ButtonGrip) && s.IsIndex(device)
}

// stringProp reads a string property of a device: empty when it has none.
func (s *Session) stringProp(device uint32, prop vr.ETrackedDeviceProperty) string {
	var perr vr.ETrackedPropertyError
	v := s.sys.GetStringTrackedDeviceProperty(vr.TrackedDeviceIndex(device), prop, &perr)
	if perr != vr.TrackedPropSuccess {
		return ""
	}
	return v
}

// IsIndex reports whether a device is a Valve Index controller.
func (s *Session) IsIndex(device uint32) bool {
	return s.stringProp(device, vr.PropControllerTypeString) == "knuckles"
}

// TipPose returns where a controller's tip is from the controller's own
// pose: the point and direction its pointer goes from, which SteamVR's laser
// uses too. A controller's pose itself points along its handle on many
// controllers, well above where the hand feels it points. It reports false
// for a controller whose model names no tip.
func (s *Session) TipPose(device uint32) (Matrix34, bool) {
	if s.models == nil {
		return Matrix34{}, false
	}
	name := s.stringProp(device, vr.PropRenderModelNameString)
	if name == "" {
		return Matrix34{}, false
	}
	var (
		st   vr.VRControllerState
		mode vr.RenderModelControllerModeState
		out  vr.RenderModelComponentState
	)
	s.sys.GetControllerState(vr.TrackedDeviceIndex(device), &st)
	if !s.models.GetComponentState(name, "tip", &st, &mode, &out) {
		return Matrix34{}, false
	}
	tip := Matrix34(out.TrackingToComponentLocal.M)
	return tip, tip != (Matrix34{})
}

// HapticPulse buzzes a controller for d, at most some 4 ms: SteamVR takes
// one pulse a frame, so a longer buzz is a pulse each frame.
func (s *Session) HapticPulse(device uint32, d time.Duration) {
	micros := min(max(d.Microseconds(), 0), 3999)
	s.sys.TriggerHapticPulse(vr.TrackedDeviceIndex(device), 0, uint16(micros))
}

// FrameTiming returns how long the headset shows one frame, and how long
// after a frame is handed to its display the light of it reaches the eyes.
// A headset that does not say runs at 90 Hz, with no time to the eyes.
func (s *Session) FrameTiming() (frame, toPhotons time.Duration) {
	frame = time.Second / 90
	var perr vr.ETrackedPropertyError
	if hz := s.sys.GetFloatTrackedDeviceProperty(vr.TrackedDeviceIndexHmd, vr.PropDisplayFrequencyFloat, &perr); perr == vr.TrackedPropSuccess && hz >= 30 && hz <= 500 {
		frame = time.Duration(float64(time.Second) / float64(hz))
	}
	if sec := s.sys.GetFloatTrackedDeviceProperty(vr.TrackedDeviceIndexHmd, vr.PropSecondsFromVsyncToPhotonsFloat, &perr); perr == vr.TrackedPropSuccess && sec > 0 && sec < 0.1 {
		toPhotons = time.Duration(float64(sec) * float64(time.Second))
	}
	return frame, toPhotons
}

// DevicePose returns where a tracked device is in the standing play space.
func (s *Session) DevicePose(device uint32) (Matrix34, bool) {
	return s.DevicePoseAt(device, 0)
}

// DevicePoseAt returns where a tracked device will be in the standing play
// space, ahead from now, as SteamVR predicts from how it moves. What is
// drawn from a pose shows some frames later: the pose of then is the one
// that matches what SteamVR itself fixes to the device, which it places by
// where the device is as the frame shows.
func (s *Session) DevicePoseAt(device uint32, ahead time.Duration) (Matrix34, bool) {
	if device >= uint32(len(s.poses)) {
		return Matrix34{}, false
	}
	s.sys.GetDeviceToAbsoluteTrackingPose(vr.TrackingUniverseStanding, float32(max(ahead, 0).Seconds()), s.poses[:])
	p := &s.poses[device]
	return Matrix34(p.DeviceToAbsoluteTracking.M), p.PoseIsValid && p.DeviceIsConnected
}
