//go:build !windows && !linux

package openvr

// Server is SteamVR's server process. There is none to find here.
type Server struct{}

// FindServer returns nil.
func FindServer() *Server { return nil }

// Alive reports true.
func (s *Server) Alive() bool { return true }

// Close does nothing.
func (s *Server) Close() {}
