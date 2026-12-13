package openvr

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"

	vr "github.com/SayukiDev/openvr-go/openvr"
)

// Texture is a Direct3D 11 texture an overlay shows. SteamVR takes an
// overlay's image as raw pixels too (SetRaw), but makes the overlay's texture
// anew on each, which blinks: a texture it shares is updated in place.
//
// Like a Session, it is used from one thread only.
type Texture struct {
	dev, ctx, tex unsafe.Pointer
	w, h          int
}

var (
	d3d11             = syscall.NewLazyDLL("d3d11.dll")
	d3d11CreateDevice = d3d11.NewProc("D3D11CreateDevice")
)

// Indexes into the vtables of ID3D11Device and ID3D11DeviceContext.
const (
	comRelease            = 2
	deviceCreateTexture2D = 5
	contextUpdateSubres   = 48
	contextFlush          = 111
)

type texture2DDesc struct {
	Width, Height, MipLevels, ArraySize uint32
	Format                              uint32
	SampleCount, SampleQuality          uint32
	Usage                               uint32
	BindFlags, CPUAccessFlags           uint32
	MiscFlags                           uint32
}

func comCall(obj unsafe.Pointer, index int, args ...uintptr) uintptr {
	vtbl := *(*unsafe.Pointer)(obj)
	fn := *(*uintptr)(unsafe.Add(vtbl, uintptr(index)*unsafe.Sizeof(uintptr(0))))
	r, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(obj)}, args...)...)
	return r
}

// NewTexture makes a texture of width×height RGBA pixels, on the default
// graphics adapter.
func NewTexture(width, height int) (*Texture, error) {
	if width <= 0 || height <= 0 {
		return nil, errors.New("openvr: NewTexture: no size")
	}
	if err := d3d11CreateDevice.Find(); err != nil {
		return nil, err
	}
	t := &Texture{w: width, h: height}
	const (
		driverHardware = 1
		sdkVersion     = 7
	)
	hr, _, _ := d3d11CreateDevice.Call(0, driverHardware, 0, 0, 0, 0, sdkVersion,
		uintptr(unsafe.Pointer(&t.dev)), 0, uintptr(unsafe.Pointer(&t.ctx)))
	if int32(hr) < 0 {
		return nil, fmt.Errorf("openvr: D3D11CreateDevice: 0x%08x", uint32(hr))
	}
	const (
		formatRGBA8        = 28   // DXGI_FORMAT_R8G8B8A8_UNORM
		bindShaderResource = 0x8  // D3D11_BIND_SHADER_RESOURCE
		bindRenderTarget   = 0x20 // D3D11_BIND_RENDER_TARGET
		miscShared         = 0x2  // D3D11_RESOURCE_MISC_SHARED: SteamVR opens it
	)
	desc := texture2DDesc{
		Width: uint32(width), Height: uint32(height), MipLevels: 1, ArraySize: 1,
		Format: formatRGBA8, SampleCount: 1,
		BindFlags: bindShaderResource | bindRenderTarget, MiscFlags: miscShared,
	}
	hr = comCall(t.dev, deviceCreateTexture2D, uintptr(unsafe.Pointer(&desc)), 0, uintptr(unsafe.Pointer(&t.tex)))
	if int32(hr) < 0 {
		t.Release()
		return nil, fmt.Errorf("openvr: CreateTexture2D: 0x%08x", uint32(hr))
	}
	return t, nil
}

// Size is the texture's size in pixels.
func (t *Texture) Size() (width, height int) { return t.w, t.h }

// Update fills the texture with pix: its width×height RGBA pixels, stride
// bytes a row.
func (t *Texture) Update(pix []byte, stride int) error {
	if stride < t.w*4 || len(pix) < stride*(t.h-1)+t.w*4 {
		return errors.New("openvr: Texture.Update: short buffer")
	}
	comCall(t.ctx, contextUpdateSubres, uintptr(t.tex), 0, 0, uintptr(unsafe.Pointer(&pix[0])), uintptr(stride), 0)
	// SteamVR reads the texture from its own process: what was drawn is
	// handed to the GPU now.
	comCall(t.ctx, contextFlush)
	return nil
}

// Release frees the texture and its device.
func (t *Texture) Release() {
	for _, obj := range []*unsafe.Pointer{&t.tex, &t.ctx, &t.dev} {
		if *obj != nil {
			comCall(*obj, comRelease)
			*obj = nil
		}
	}
}

// SetTexture has the overlay show the texture, as it is now and as it is
// updated after.
func (o *Overlay) SetTexture(t *Texture) error {
	tex := vr.Texture{Handle: t.tex, Type: vr.TextureTypeDirectX, ColorSpace: vr.ColorSpaceAuto}
	return overlayError("SetOverlayTexture", o.s.ov.SetOverlayTexture(o.h, &tex))
}
