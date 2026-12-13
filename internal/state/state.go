// Package state holds what the booter is doing right now, as opposed to how
// it is configured: the desktop window and the SteamVR overlay both read it,
// and the launcher and the overlay's host write it.
package state

import (
	"maps"
	"sync"
	"time"
)

// VRStatus is where the SteamVR connection is.
type VRStatus int

const (
	VRSearching VRStatus = iota
	VRConnected
	VRError
)

// AppStatus is what became of an app the booter started.
type AppStatus struct {
	Running bool
	// External says the running app was not started by the booter: it ran
	// already, and the booter only follows it.
	External bool
	// Note is how the app ended last, or why it could not be started; Failed
	// says it is a failure.
	Note   string
	Failed bool
	// StartAt is when the app starts by itself, while it waits out its
	// delay; the zero time otherwise.
	StartAt time.Time
}

// Waiting reports whether the app waits to start by itself.
func (s AppStatus) Waiting() bool {
	return !s.StartAt.IsZero()
}

// Snapshot is the whole runtime state at one moment.
type Snapshot struct {
	VR    VRStatus
	VRErr string
	// AutoLaunchErr is why SteamVR could not be told to start the booter
	// with itself, or "".
	AutoLaunchErr string
	// Apps is the status of each app by its ID. One never started has none.
	Apps map[string]AppStatus
}

// Store is the shared runtime state. It is safe for concurrent use.
type Store struct {
	mu   sync.Mutex
	s    Snapshot
	subs []func()
}

func New() *Store {
	return &Store{s: Snapshot{Apps: map[string]AppStatus{}}}
}

// Get returns the state as it is now.
func (st *Store) Get() Snapshot {
	st.mu.Lock()
	defer st.mu.Unlock()
	s := st.s
	s.Apps = maps.Clone(s.Apps)
	return s
}

// change runs fn on the state, which reports whether it changed anything,
// and tells the subscribers when it did.
func (st *Store) change(fn func(s *Snapshot) bool) {
	st.mu.Lock()
	changed := fn(&st.s)
	subs := st.subs
	st.mu.Unlock()
	if !changed {
		return
	}
	for _, f := range subs {
		f()
	}
}

// SetVR sets where the SteamVR connection is.
func (st *Store) SetVR(status VRStatus, err error) {
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	st.change(func(s *Snapshot) bool {
		if s.VR == status && s.VRErr == msg {
			return false
		}
		s.VR, s.VRErr = status, msg
		return true
	})
}

// SetAutoLaunchErr sets why SteamVR could not be told to start the booter.
func (st *Store) SetAutoLaunchErr(err error) {
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	st.change(func(s *Snapshot) bool {
		if s.AutoLaunchErr == msg {
			return false
		}
		s.AutoLaunchErr = msg
		return true
	})
}

// SetApp sets the status of the app with an ID.
func (st *Store) SetApp(id string, status AppStatus) {
	st.change(func(s *Snapshot) bool {
		if was, ok := s.Apps[id]; ok && was == status {
			return false
		}
		s.Apps[id] = status
		return true
	})
}

// Subscribe has fn called after every change, from the goroutine that made
// it. fn must not block.
func (st *Store) Subscribe(fn func()) {
	st.mu.Lock()
	defer st.mu.Unlock()
	st.subs = append(st.subs[:len(st.subs):len(st.subs)], fn)
}
