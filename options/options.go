// Package options is the app's settings: the apps to start and how the
// booter itself behaves, kept as JSON.
package options

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"sync"
)

// Kinds of a registered app.
const (
	// KindCommand is a command line, run by the shell.
	KindCommand = "command"
	// KindApp is one of the apps installed on the system.
	KindApp = "app"
)

// When an app that starts by itself does so.
const (
	// StartOnSteamVR starts it once the booter has connected to SteamVR:
	// an app of SteamVR is best started when SteamVR is ready for it.
	StartOnSteamVR = "steamvr"
	// StartOnBooter starts it as the booter starts, SteamVR or not.
	StartOnBooter = "booter"
)

// MaxStartDelay is the longest an app waits to start, in seconds.
const MaxStartDelay = 3600

// Themes: which of the light and the dark appearance the window takes.
const (
	ThemeSystem = "system"
	ThemeLight  = "light"
	ThemeDark   = "dark"
)

// App is one app the booter starts.
type App struct {
	// ID tells the app from the others, whatever it is renamed to.
	ID   string `json:"id"`
	Kind string `json:"kind"`
	Name string `json:"name"`
	// Command is the command line of a KindCommand.
	Command string `json:"command,omitempty"`
	// Source is what a KindApp was chosen from: the ID of a desktop entry,
	// or the path of a shortcut. It is read again each time the app starts.
	// Path and Args are what it said as it was chosen, to start by once the
	// source is gone.
	Source string   `json:"source,omitempty"`
	Path   string   `json:"path,omitempty"`
	Args   []string `json:"args,omitempty"`
	// WorkDir is where the app starts. Empty, it is the folder of the
	// program for a command that names it by its path, the user's home for
	// any other, and what the source says for an installed app.
	WorkDir string `json:"work_dir,omitempty"`
	// AutoStart starts the app by itself, and StartOn says when:
	// StartOnSteamVR, which it is when it says nothing, or StartOnBooter.
	AutoStart bool   `json:"auto_start"`
	StartOn   string `json:"start_on,omitempty"`
	// StartDelay is how many seconds after that moment the app starts
	// with AutoStart, to let what it needs come up first. Started by hand,
	// the app does not wait.
	StartDelay int `json:"start_delay,omitempty"`
	// Detached leaves the app running as the booter quits. Without it the
	// app always stops with the booter.
	Detached bool `json:"detached"`
	// Event has the app run by itself only, once as the booter starts and
	// once as it quits, and never by hand: StartOn and StartDelay say when
	// the first is, whatever AutoStart says. StartArgs and ExitArgs are the
	// arguments added each time, as they are typed on a command line.
	Event     bool   `json:"event,omitempty"`
	StartArgs string `json:"start_args,omitempty"`
	ExitArgs  string `json:"exit_args,omitempty"`
}

// StartsOn is when the app starts by itself: StartOnSteamVR unless it was
// set to start with the booter.
func (a App) StartsOn() string {
	if a.StartOn == StartOnBooter {
		return StartOnBooter
	}
	return StartOnSteamVR
}

// Appearance is how the window looks.
type Appearance struct {
	// DynamicColor grows the colors from the desktop's accent color.
	DynamicColor bool `json:"dynamic_color"`
	// Theme is ThemeSystem, ThemeLight or ThemeDark.
	Theme string `json:"theme"`
}

type Config struct {
	Apps []App `json:"apps"`
	// FollowSteamVR has SteamVR start the booter as it starts itself.
	FollowSteamVR bool `json:"follow_steamvr"`
	// QuitOnVRError has the booter that SteamVR started quit when its
	// connection to SteamVR ends by an error, as it does when SteamVR
	// crashes: SteamVR starts it again as it comes back. A booter started
	// by hand waits for SteamVR again, whatever this says.
	QuitOnVRError bool `json:"quit_on_vr_error"`
	// StopAppsOnVRLost stops the apps as SteamVR is gone under a booter
	// that stays: all but the detached ones and those that start with the
	// booter. The apps that start by themselves once SteamVR is connected
	// start again as it is the next time.
	StopAppsOnVRLost bool       `json:"stop_apps_on_vr_lost"`
	Appearance       Appearance `json:"appearance"`
}

type HookFunc func(o *Options) error

type Options struct {
	path  string
	lock  sync.Mutex
	hooks []HookFunc
	*Config
}

func NewOptions(path string) *Options {
	return &Options{
		path: path,
		Config: &Config{
			QuitOnVRError: true,
			Appearance:    Appearance{DynamicColor: true, Theme: ThemeDark},
		},
	}
}

// NewID makes the ID of a new app.
func NewID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// Load reads the settings, writing the defaults where there are none yet.
func (o *Options) Load() error {
	data, err := os.ReadFile(o.path)
	if os.IsNotExist(err) {
		return o.Save()
	}
	if err != nil {
		return err
	}
	o.lock.Lock()
	defer o.lock.Unlock()
	if err := json.Unmarshal(data, o.Config); err != nil {
		return err
	}
	for i := range o.Apps {
		if o.Apps[i].ID == "" {
			o.Apps[i].ID = NewID()
		}
		if o.Apps[i].Kind == "" {
			o.Apps[i].Kind = KindCommand
		}
		// A file edited by hand may say anything.
		o.Apps[i].StartDelay = min(max(o.Apps[i].StartDelay, 0), MaxStartDelay)
	}
	return nil
}

// Save writes the settings. The file is replaced whole, so a crash halfway
// leaves the old one.
func (o *Options) Save() error {
	o.lock.Lock()
	defer o.lock.Unlock()
	data, err := json.MarshalIndent(o.Config, "", "  ")
	if err != nil {
		return err
	}
	tmp := o.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, o.path)
}

// AppList returns a copy of the apps, for those that read them from another
// goroutine than the one that edits them.
func (o *Options) AppList() []App {
	o.lock.Lock()
	defer o.lock.Unlock()
	list := make([]App, len(o.Apps))
	for i, a := range o.Apps {
		a.Args = append([]string(nil), a.Args...)
		list[i] = a
	}
	return list
}

func (o *Options) AddHook(f HookFunc) {
	o.lock.Lock()
	defer o.lock.Unlock()
	o.hooks = append(o.hooks, f)
}

// Updated runs the hooks, so every part of the app follows the settings as
// they are now. Every hook runs even if an earlier one failed; the first
// error is returned.
func (o *Options) Updated() error {
	o.lock.Lock()
	hooks := append([]HookFunc(nil), o.hooks...)
	o.lock.Unlock()
	var first error
	for _, hook := range hooks {
		if err := hook(o); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// Apply saves the settings and has the app follow them.
func (o *Options) Apply() error {
	if err := o.Save(); err != nil {
		return err
	}
	return o.Updated()
}
