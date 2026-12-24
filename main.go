package main

import (
	"embed"
	"log"
	"os"

	"cursorbridge/internal/bridge"
	"cursorbridge/internal/logutil"

	// Side-effect imports: each gen package's init() registers its message
	// types in the global proto registry so that protocodec can look up
	// response messages by Connect URL path.
	_ "cursorbridge/internal/protocodec/gen/agent/v1"
	_ "cursorbridge/internal/protocodec/gen/aiserver/v1"
	_ "cursorbridge/internal/protocodec/gen/anyrun/v1"
	_ "cursorbridge/internal/protocodec/gen/internapi/v1"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed all:frontend/dist
var assets embed.FS

//go:embed build/appicon.png
var trayIcon []byte

func init() {
	application.RegisterEvent[bool]("proxyState")
	// Fired by main.go's WindowClosing hook when the user clicks the close
	// button AND hasn't pinned a preference yet. The frontend listens for
	// it and renders the "Quit or minimize to tray?" modal.
	application.RegisterEvent[bool]("closeRequested")
}

func main() {
	if err := logutil.Init(os.Getenv("CURSORBRIDGE_LOG_LEVEL")); err != nil {
		log.Printf("logutil init: %v", err)
	}
	defer logutil.Close()
	proxySvc, err := bridge.NewProxyService()
	if err != nil {
		log.Fatalf("failed to init proxy service: %v", err)
	}

	app := application.New(application.Options{
		Name:        "CursorBridge",
		Description: "CursorBridge - Local MITM Proxy & BYOK Gateway for Cursor IDE",
		Services: []application.Service{
			application.NewService(proxySvc),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: false,
		},
	})

	updateSvc := bridge.NewUpdateService(func() {
		proxySvc.Shutdown()
		app.Quit()
	})
	app.RegisterService(application.NewService(updateSvc))

	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:         "CursorBridge",
		Width:         1000,
		Height:        540,
		MinWidth:      800,
		MinHeight:     400,
		DisableResize: false,
		Frameless:     true,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: 50,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
		BackgroundColour: application.NewRGB(9, 9, 11),
		URL:              "/",
	})

	// Clicking the window close button routes through the user's saved
	// preference. First-run = unset → cancel the close and ask the frontend
	// to show the "Quit or minimize to tray?" modal. After the user picks
	// once (with "Don't ask again" checked), GetCloseAction returns the
	// pinned value and we short-circuit straight to the chosen action.
	window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		switch proxySvc.GetCloseAction() {
		case "tray":
			window.Hide()
			e.Cancel()
		case "quit":
			// Tear down the proxy before letting the window close so the
			// system proxy / Cursor settings get reverted cleanly. Let the
			// close event proceed — app.Quit ensures the process exits
			// even on macOS where a closed window wouldn't otherwise.
			go func() {
				proxySvc.Shutdown()
				app.Quit()
			}()
		default:
			// No pinned preference yet. Keep the window visible while the
			// frontend modal is open so the user can see what they're
			// choosing; the modal's buttons then call RequestQuit or
			// RequestHide via the Wails bindings.
			e.Cancel()
			app.Event.Emit("closeRequested", true)
		}
	})

	// Frontend modal callbacks. Both run in a Wails goroutine (see
	// RequestQuit / RequestHide), so window operations below are safe.
	proxySvc.SetHideCallback(func() {
		window.Hide()
	})
	proxySvc.SetQuitCallback(func() {
		proxySvc.Shutdown()
		app.Quit()
	})

	// ---------------- System tray ----------------
	tray := app.SystemTray.New()
	tray.SetIcon(trayIcon)
	tray.SetTooltip("CursorBridge - Stopped")

	menu := app.NewMenu()

	menu.Add("Show CursorBridge").OnClick(func(_ *application.Context) {
		window.Show()
		window.Focus()
	})
	menu.AddSeparator()

	startItem := menu.Add("Start Proxy")
	stopItem := menu.Add("Stop Proxy")

	startItem.OnClick(func(_ *application.Context) {
		go func() {
			if _, err := proxySvc.StartProxy(); err != nil {
				app.Dialog.Warning().
					SetTitle("CursorBridge").
					SetMessage("Start failed:\n" + err.Error()).
					Show()
			}
		}()
	})
	stopItem.OnClick(func(_ *application.Context) {
		go func() {
			if _, err := proxySvc.StopProxy(); err != nil {
				app.Dialog.Warning().
					SetTitle("CursorBridge").
					SetMessage("Stop failed:\n" + err.Error()).
					Show()
			}
		}()
	})

	menu.AddSeparator()
	menu.Add("Open Settings Folder").OnClick(func(_ *application.Context) {
		_ = proxySvc.OpenSettingsFolder()
	})
	menu.AddSeparator()
	menu.Add("Quit").OnClick(func(_ *application.Context) {
		proxySvc.Shutdown()
		app.Quit()
	})

	tray.SetMenu(menu)

	// Left-click the tray icon brings the window to front.
	tray.OnClick(func() {
		window.Show()
		window.Focus()
	})

	applyTrayState := func(running bool) {
		if running {
			tray.SetTooltip("CursorBridge - Running")
		} else {
			tray.SetTooltip("CursorBridge - Stopped")
		}
		startItem.SetEnabled(!running)
		stopItem.SetEnabled(running)
	}
	applyTrayState(false)

	proxySvc.SetStateCallback(func(running bool) {
		applyTrayState(running)
		app.Event.Emit("proxyState", running)
	})

	if err := app.Run(); err != nil {
		proxySvc.Shutdown()
		log.Fatal(err)
	}
	proxySvc.Shutdown()
}
