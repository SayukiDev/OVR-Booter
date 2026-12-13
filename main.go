package main

import (
	_ "embed"
	"flag"

	"OVR-Booter/internal/app"
	"OVR-Booter/internal/launcher"
)

// icon is the booter's icon: in the notification area and in the bar of
// SteamVR's dashboard.
//
//go:embed winres/icon.png
var icon []byte

func main() {
	// Run again by the launcher, the program only watches over one app.
	if launcher.Supervise() {
		return
	}

	cfg := app.Config{Icon: icon}
	flag.BoolVar(&cfg.VR, "vr", false, "started by SteamVR: show no window")
	flag.BoolVar(&cfg.OverlayPreview, "overlay-preview", false, "show the dashboard panel in a desktop window")
	flag.BoolVar(&cfg.Quit, "quit", false, "quit the running instance")
	flag.Parse()

	app.Run(cfg)
}
