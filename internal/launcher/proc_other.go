//go:build !windows && !linux

package launcher

import "errors"

// Supervise reports false.
func Supervise() bool { return false }

func findRunning(path string, args []string) handle { return nil }

func startProc(sp spec, detached bool) (handle, error) {
	return nil, errors.New("launcher: not supported on this system")
}
