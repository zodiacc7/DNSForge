package main

import (
	"embed"
	"io/fs"
	"log"

	"dnsforge/core"
	"dnsforge/engines/bundle"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend
var assetsFS embed.FS

// assets is the frontend root (index.html at the top level). Wails serves
// from the FS root, so the "frontend" directory prefix must be stripped.
var assets, _ = fs.Sub(assetsFS, "frontend")

func main() {
	// One DNSForge per user session: a second copy would share the data dir and
	// its settings/results files.
	if !acquireSingleInstance() {
		notifyAlreadyRunning()
		return
	}
	defer releaseSingleInstance()
	// The engine clients are compiled into this exe; core extracts them on demand.
	core.SetEmbeddedEngines(bundle.FS())
	app := NewApp()
	err := wails.Run(&options.App{
		Title:     "DNSForge",
		Width:     1080,
		Height:    760,
		MinWidth:  900,
		MinHeight: 600,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 11, G: 16, B: 32, A: 1},
		OnStartup:        app.startup,
		OnShutdown:       app.shutdown,
		Bind:             []interface{}{app},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
