package main

import (
	"embed"
	"flag"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/logger"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"

	"github.com/KnightChaser/hashlab/internal/storage"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	portable := flag.Bool("portable", false, "store settings and history in HashLabData beside the executable")
	flag.Parse()

	var store *storage.Store
	dir, isPortable, err := storage.ResolveDir(*portable)
	if err == nil {
		store, err = storage.Open(dir, isPortable)
	}
	webviewData := ""
	if err == nil {
		webviewData = filepath.Join(dir, "WebView2")
	}
	app := NewApp(store, err)

	theme := windows.Dark
	if store != nil {
		switch store.Settings().Theme {
		case "light":
			theme = windows.Light
		case "system":
			theme = windows.SystemDefault
		}
	}
	bg := &options.RGBA{R: 0x10, G: 0x13, B: 0x18, A: 255}
	if theme == windows.Light {
		bg = &options.RGBA{R: 0xF3, G: 0xF4, B: 0xF6, A: 255}
	}

	runErr := wails.Run(&options.App{
		Title:                    "HashLab",
		Width:                    1280,
		Height:                   820,
		MinWidth:                 900,
		MinHeight:                620,
		AssetServer:              &assetserver.Options{Assets: assets},
		BackgroundColour:         bg,
		OnStartup:                app.startup,
		OnBeforeClose:            app.beforeClose,
		OnShutdown:               app.shutdown,
		EnableDefaultContextMenu: true, // native cut/copy/paste in editors; devtools stay disabled in production
		LogLevel:                 logger.ERROR,
		LogLevelProduction:       logger.ERROR,
		// The frontend registers runtime.OnFileDrop, whose listeners prevent
		// WebView navigation and forward native file objects; DisableWebViewDrop
		// would block external drops entirely.
		DragAndDrop: &options.DragAndDrop{EnableFileDrop: true},
		Bind: []interface{}{app},
		Windows: &windows.Options{
			Theme:                theme,
			WebviewUserDataPath:  webviewData,
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			DisablePinchZoom:     true,
		},
	})
	if runErr != nil {
		println("Error:", runErr.Error())
		os.Exit(1)
	}
}
