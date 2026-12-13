package openvr

import (
	"errors"
	"fmt"
	"sync"
	"unsafe"

	vr "github.com/SayukiDev/openvr-go/openvr"
	"github.com/ebitengine/purego"
)

// Texture is an OpenGL texture an overlay shows. SteamVR takes an overlay's
// image as raw pixels too (SetRaw), but makes the overlay's texture anew on
// each, which blinks: one texture, given again as it changes, does not.
//
// The texture has an OpenGL context of its own, of GLX: SteamVR's client
// library reads the texture through the context that is current as it is
// given, and knows those of GLX only. It needs an X server, as SteamVR does
// (XWayland on a Wayland desktop), and draws nothing to a window.
//
// Like a Session, it is used from one thread only.
type Texture struct {
	dpy     unsafe.Pointer
	ctx     unsafe.Pointer
	pbuffer uintptr
	id      uint32
	w, h    int
	// flipped holds the image with its rows from the bottom up, as OpenGL
	// has them.
	flipped []byte
}

var (
	glLoad sync.Once
	glErr  error

	xOpenDisplay   func(name *byte) unsafe.Pointer
	xCloseDisplay  func(dpy unsafe.Pointer) int32
	xDefaultScreen func(dpy unsafe.Pointer) int32
	xFree          func(p unsafe.Pointer) int32

	glXChooseFBConfig     func(dpy unsafe.Pointer, screen int32, attribs *int32, n *int32) *unsafe.Pointer
	glXCreatePbuffer      func(dpy, config unsafe.Pointer, attribs *int32) uintptr
	glXDestroyPbuffer     func(dpy unsafe.Pointer, pbuffer uintptr)
	glXCreateNewContext   func(dpy, config unsafe.Pointer, renderType int32, share unsafe.Pointer, direct int32) unsafe.Pointer
	glXDestroyContext     func(dpy, ctx unsafe.Pointer)
	glXMakeContextCurrent func(dpy unsafe.Pointer, draw, read uintptr, ctx unsafe.Pointer) int32

	glGenTextures    func(n int32, ids *uint32)
	glDeleteTextures func(n int32, ids *uint32)
	glBindTexture    func(target, id uint32)
	glTexParameteri  func(target, name uint32, value int32)
	glPixelStorei    func(name uint32, value int32)
	glTexImage2D     func(target uint32, level, internal, w, h, border int32, format, typ uint32, pix unsafe.Pointer)
	glTexSubImage2D  func(target uint32, level, x, y, w, h int32, format, typ uint32, pix unsafe.Pointer)
	glGetError       func() uint32
	glFlush          func()
)

const (
	glxDrawableType  = 0x8010
	glxRenderType    = 0x8011
	glxPbufferBit    = 0x4
	glxRGBABit       = 0x1
	glxRGBAType      = 0x8014
	glxRedSize       = 8
	glxGreenSize     = 9
	glxBlueSize      = 10
	glxAlphaSize     = 11
	glxPbufferHeight = 0x8040
	glxPbufferWidth  = 0x8041

	glTexture2D       = 0x0DE1
	glRGBA            = 0x1908
	glRGBA8           = 0x8058
	glUnsignedByte    = 0x1401
	glLinear          = 0x2601
	glTextureMagFiler = 0x2800
	glTextureMinFiler = 0x2801
	glTextureWrapS    = 0x2802
	glTextureWrapT    = 0x2803
	glClampToEdge     = 0x812F
	glTextureMaxLevel = 0x813D
	glUnpackAlignment = 0x0CF5
)

// loadGL loads Xlib and OpenGL, once. Its error is that of every call after.
func loadGL() error {
	glLoad.Do(func() {
		defer func() {
			if r := recover(); r != nil {
				glErr = fmt.Errorf("openvr: OpenGL: %v", r)
			}
		}()
		x11, err := purego.Dlopen("libX11.so.6", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			glErr = fmt.Errorf("openvr: %w", err)
			return
		}
		gl, err := purego.Dlopen("libGL.so.1", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			glErr = fmt.Errorf("openvr: %w", err)
			return
		}
		for name, fn := range map[string]any{
			"XOpenDisplay":   &xOpenDisplay,
			"XCloseDisplay":  &xCloseDisplay,
			"XDefaultScreen": &xDefaultScreen,
			"XFree":          &xFree,
		} {
			purego.RegisterLibFunc(fn, x11, name)
		}
		for name, fn := range map[string]any{
			"glXChooseFBConfig":     &glXChooseFBConfig,
			"glXCreatePbuffer":      &glXCreatePbuffer,
			"glXDestroyPbuffer":     &glXDestroyPbuffer,
			"glXCreateNewContext":   &glXCreateNewContext,
			"glXDestroyContext":     &glXDestroyContext,
			"glXMakeContextCurrent": &glXMakeContextCurrent,
			"glGenTextures":         &glGenTextures,
			"glDeleteTextures":      &glDeleteTextures,
			"glBindTexture":         &glBindTexture,
			"glTexParameteri":       &glTexParameteri,
			"glPixelStorei":         &glPixelStorei,
			"glTexImage2D":          &glTexImage2D,
			"glTexSubImage2D":       &glTexSubImage2D,
			"glGetError":            &glGetError,
			"glFlush":               &glFlush,
		} {
			purego.RegisterLibFunc(fn, gl, name)
		}
	})
	return glErr
}

// NewTexture makes a texture of width×height RGBA pixels, and the OpenGL
// context it is in.
func NewTexture(width, height int) (*Texture, error) {
	if width <= 0 || height <= 0 {
		return nil, errors.New("openvr: NewTexture: no size")
	}
	if err := loadGL(); err != nil {
		return nil, err
	}
	t := &Texture{w: width, h: height, flipped: make([]byte, width*height*4)}
	if t.dpy = xOpenDisplay(nil); t.dpy == nil {
		return nil, errors.New("openvr: NewTexture: no X display")
	}

	// The context draws to nothing that shows: a pbuffer of one pixel.
	attribs := []int32{
		glxDrawableType, glxPbufferBit,
		glxRenderType, glxRGBABit,
		glxRedSize, 8, glxGreenSize, 8, glxBlueSize, 8, glxAlphaSize, 8,
		0,
	}
	var n int32
	configs := glXChooseFBConfig(t.dpy, xDefaultScreen(t.dpy), &attribs[0], &n)
	if configs == nil || n == 0 {
		t.Release()
		return nil, errors.New("openvr: NewTexture: no GLX configuration")
	}
	config := *configs
	xFree(unsafe.Pointer(configs))

	size := []int32{glxPbufferWidth, 1, glxPbufferHeight, 1, 0}
	if t.pbuffer = glXCreatePbuffer(t.dpy, config, &size[0]); t.pbuffer == 0 {
		t.Release()
		return nil, errors.New("openvr: NewTexture: no GLX pbuffer")
	}
	if t.ctx = glXCreateNewContext(t.dpy, config, glxRGBAType, nil, 1); t.ctx == nil {
		t.Release()
		return nil, errors.New("openvr: NewTexture: no GLX context")
	}
	if !t.current() {
		t.Release()
		return nil, errors.New("openvr: NewTexture: the GLX context cannot be used")
	}

	glGenTextures(1, &t.id)
	glBindTexture(glTexture2D, t.id)
	glTexParameteri(glTexture2D, glTextureMinFiler, glLinear)
	glTexParameteri(glTexture2D, glTextureMagFiler, glLinear)
	glTexParameteri(glTexture2D, glTextureWrapS, glClampToEdge)
	glTexParameteri(glTexture2D, glTextureWrapT, glClampToEdge)
	glTexParameteri(glTexture2D, glTextureMaxLevel, 0)
	glTexImage2D(glTexture2D, 0, glRGBA8, int32(width), int32(height), 0, glRGBA, glUnsignedByte, nil)
	if e := glGetError(); e != 0 || t.id == 0 {
		t.Release()
		return nil, fmt.Errorf("openvr: NewTexture: OpenGL error 0x%04x", e)
	}
	return t, nil
}

// current makes the texture's context the thread's.
func (t *Texture) current() bool {
	return t.ctx != nil && glXMakeContextCurrent(t.dpy, t.pbuffer, t.pbuffer, t.ctx) != 0
}

// Size is the texture's size in pixels.
func (t *Texture) Size() (width, height int) { return t.w, t.h }

// Update fills the texture with pix: its width×height RGBA pixels, stride
// bytes a row.
func (t *Texture) Update(pix []byte, stride int) error {
	if stride < t.w*4 || len(pix) < stride*(t.h-1)+t.w*4 {
		return errors.New("openvr: Texture.Update: short buffer")
	}
	if !t.current() {
		return errors.New("openvr: Texture.Update: no GLX context")
	}
	// The first row of an OpenGL texture is its bottom one.
	row := t.w * 4
	for y := range t.h {
		copy(t.flipped[(t.h-1-y)*row:][:row], pix[y*stride:])
	}
	glBindTexture(glTexture2D, t.id)
	glPixelStorei(glUnpackAlignment, 1)
	glTexSubImage2D(glTexture2D, 0, 0, 0, int32(t.w), int32(t.h), glRGBA, glUnsignedByte, unsafe.Pointer(&t.flipped[0]))
	glFlush()
	if e := glGetError(); e != 0 {
		return fmt.Errorf("openvr: Texture.Update: OpenGL error 0x%04x", e)
	}
	return nil
}

// Release frees the texture and its context.
func (t *Texture) Release() {
	if t.dpy == nil {
		return
	}
	if t.ctx != nil {
		if t.id != 0 && t.current() {
			glDeleteTextures(1, &t.id)
		}
		glXMakeContextCurrent(t.dpy, 0, 0, nil)
		glXDestroyContext(t.dpy, t.ctx)
	}
	if t.pbuffer != 0 {
		glXDestroyPbuffer(t.dpy, t.pbuffer)
	}
	xCloseDisplay(t.dpy)
	*t = Texture{}
}

// SetTexture has the overlay show the texture as it is now. SteamVR reads
// it through the texture's context, there and then: after an Update, the
// texture is given again.
func (o *Overlay) SetTexture(t *Texture) error {
	if !t.current() {
		return errors.New("openvr: SetTexture: no GLX context")
	}
	// The handle of an OpenGL texture is its name, as a pointer.
	name := uintptr(t.id)
	tex := vr.Texture{Handle: *(*unsafe.Pointer)(unsafe.Pointer(&name)), Type: vr.TextureTypeOpenGL, ColorSpace: vr.ColorSpaceAuto}
	return overlayError("SetOverlayTexture", o.s.ov.SetOverlayTexture(o.h, &tex))
}
