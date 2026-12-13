package gui

// The icons of the booter's own pages.
var (
	iconApps     = stroke(`<rect x="4" y="4" width="6.5" height="6.5" rx="1.5"/><rect x="13.5" y="4" width="6.5" height="6.5" rx="1.5"/><rect x="4" y="13.5" width="6.5" height="6.5" rx="1.5"/><rect x="13.5" y="13.5" width="6.5" height="6.5" rx="1.5"/>`)
	iconTerminal = stroke(`<rect x="3" y="5" width="18" height="14" rx="2.5"/><path d="M7 10l3 2.5L7 15M12.5 15H17"/>`)
	iconWindow   = stroke(`<rect x="3" y="5" width="18" height="14" rx="2.5"/><path d="M3 9.5h18M6.5 7.3h.01M9 7.3h.01"/>`)
	iconPlay     = stroke(`<path d="M8 5.5v13l10.5-6.5L8 5.5z"/>`)
	iconStop     = stroke(`<rect x="6.5" y="6.5" width="11" height="11" rx="2"/>`)
	iconPlus     = stroke(`<path d="M12 5.5v13M5.5 12h13"/>`)
	iconTrash    = stroke(`<path d="M5 7.5h14M10 7.5V5.5h4v2M7 7.5l.8 11a1.5 1.5 0 0 0 1.5 1.4h5.4a1.5 1.5 0 0 0 1.5-1.4l.8-11M10.5 11v5.5M13.5 11v5.5"/>`)
	// The arrows that move a card have a shaft, to tell them from the one
	// that folds it.
	iconMoveUp   = stroke(`<path d="M12 19V5.5M6.5 11l5.5-5.5 5.5 5.5"/>`)
	iconMoveDown = stroke(`<path d="M12 5v13.5M6.5 13l5.5 5.5 5.5-5.5"/>`)
	iconPower    = stroke(`<path d="M12 4v8"/><path d="M7.5 6.8a7 7 0 1 0 9 0"/>`)
	iconPalette  = stroke(`<path d="M12 3.5a8.5 8.5 0 1 0 0 17c1.4 0 2-.9 2-1.8 0-1.6-1.2-1.7-1.2-2.9 0-1 .8-1.8 1.9-1.8H17a3.5 3.5 0 0 0 3.5-3.5c0-3.9-3.8-7-8.5-7z"/><path d="M8 11h.01M11 7.8h.01M15 8.5h.01"/>`)
)
