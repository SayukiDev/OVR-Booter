//go:build !windows && !linux

package openvr

// Texture is a texture an overlay shows, shared with SteamVR. There is one
// on Windows, a Direct3D 11 texture, and on Linux, one of OpenGL: elsewhere
// an overlay is given its image as raw pixels (SetRaw).
type Texture struct{}

// NewTexture reports ErrNoTexture.
func NewTexture(width, height int) (*Texture, error) { return nil, ErrNoTexture }

// Size is the texture's size in pixels.
func (t *Texture) Size() (width, height int) { return 0, 0 }

// Update reports ErrNoTexture.
func (t *Texture) Update(pix []byte, stride int) error { return ErrNoTexture }

// Release does nothing.
func (t *Texture) Release() {}

// SetTexture reports ErrNoTexture.
func (o *Overlay) SetTexture(t *Texture) error { return ErrNoTexture }
