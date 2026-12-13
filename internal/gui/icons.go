package gui

import "github.com/egoist/mygo/ui"

// The window's own icons, drawn as strokes in the color of the text around
// them, for what the component library's symbols do not cover.
func stroke(paths string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">` + paths + `</svg>`))
}

var (
	iconStatus   = stroke(`<path d="M4 7h7M15 7h5M4 17h3M11 17h9"/><circle cx="13" cy="7" r="2"/><circle cx="9" cy="17" r="2"/>`)
	iconKeyboard = stroke(`<rect x="3" y="6" width="18" height="12" rx="2.5"/><path d="M7 10h.01M11 10h.01M15 10h.01M7.5 14h9"/>`)
	iconVoice    = stroke(`<path d="M4 10v4h3l4 4V6L7 10H4z"/><path d="M15 9a4 4 0 0 1 0 6M17.5 6.5a7.5 7.5 0 0 1 0 11"/>`)
	iconList     = stroke(`<path d="M8 7h12M8 12h12M8 17h12M4 7h.01M4 12h.01M4 17h.01"/>`)
	iconSettings = stroke(`<circle cx="12" cy="12" r="3"/><path d="M12 3v2.5M12 18.5V21M3 12h2.5M18.5 12H21M5.6 5.6l1.8 1.8M16.6 16.6l1.8 1.8M5.6 18.4l1.8-1.8M16.6 7.4l1.8-1.8"/>`)
	iconEngine   = stroke(`<rect x="7" y="7" width="10" height="10" rx="1.5"/><path d="M10 3.5V7M14 3.5V7M10 17v3.5M14 17v3.5M3.5 10H7M3.5 14H7M17 10h3.5M17 14h3.5"/>`)
	iconUp       = stroke(`<path d="M6 14.5l6-6 6 6"/>`)
	iconDown     = stroke(`<path d="M6 9.5l6 6 6-6"/>`)
	iconWords    = stroke(`<path d="M4 6.5a2 2 0 0 1 2-2h12a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2h-6l-4.5 3.5v-3.5H6a2 2 0 0 1-2-2z"/><path d="M8 9h8M8 12.5h5"/>`)
	iconRefresh  = stroke(`<path d="M20 12a8 8 0 1 1-2.4-5.7"/><path d="M20 4v4.5h-4.5"/>`)
	iconLeft     = stroke(`<path d="M14.5 6l-6 6 6 6"/>`)
	iconGrip     = stroke(`<path d="M9 6v.01M15 6v.01M9 12v.01M15 12v.01M9 18v.01M15 18v.01" stroke-width="2.4"/>`)
	iconSend     = stroke(`<path d="M5 12h13"/><path d="M12.5 6l6 6-6 6"/>`)
	iconClose    = stroke(`<path d="M6.5 6.5l11 11M17.5 6.5l-11 11"/>`)
	iconMinimize = stroke(`<path d="M6.5 12h11"/>`)
	iconMaximize = stroke(`<rect x="6.5" y="6.5" width="11" height="11" rx="1.5"/>`)
	iconRestore  = stroke(`<rect x="6" y="9" width="9" height="9" rx="1.5"/><path d="M9.5 6h7a1.5 1.5 0 0 1 1.5 1.5v7"/>`)
	iconFolder   = stroke(`<path d="M3.5 7.5a2 2 0 0 1 2-2h4l2 2.5h7a2 2 0 0 1 2 2v7.5a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2z"/>`)
	iconRight    = stroke(`<path d="M9.5 6l6 6-6 6"/>`)
	iconLink     = stroke(`<path d="M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1"/><path d="M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1"/>`)
	iconHeadset  = stroke(`<path d="M3 10a3 3 0 0 1 3-3h12a3 3 0 0 1 3 3v5a2 2 0 0 1-2 2h-3.2a2 2 0 0 1-1.7-1l-.4-.7a2 2 0 0 0-3.4 0l-.4.7a2 2 0 0 1-1.7 1H5a2 2 0 0 1-2-2v-5z"/>`)
	iconInfo     = stroke(`<circle cx="12" cy="12" r="9"/><path d="M12 11v5.5M12 7.6h.01"/>`)
	iconWarning  = stroke(`<path d="M12 4l9 15.5H3L12 4z"/><path d="M12 10v4.5M12 17h.01"/>`)
	iconCheck    = stroke(`<circle cx="12" cy="12" r="9"/><path d="M8 12.5l2.8 2.8L16.2 9.5"/>`)
)
