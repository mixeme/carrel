// Command carrel-desktop is the Carrel desktop application (D-1.5): a window
// on the system's WebView over a local Carrel server, a tray icon and a global
// key for the quick note.
//
// The window shows the same screens a browser does (D-1.2): Wails is asked
// for a window and pointed at the local address, and nothing of the product is
// redrawn here. What is native is what the browser cannot do: the frame, the
// tray, the global key, notifications (D-1.1).
package main

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// version is set from VERSION at build time; the number is the app's own
// (decision of 14.12.2026): the server's version is a different one.
var version = "dev"

// localAddress is where an instance on this machine answers until the app
// starts the service itself (D-3). A free port is taken at every start then;
// the local server is not wired in yet.
const localAddress = "http://127.0.0.1:8090/"

func main() {
	if err := run(); err != nil {
		slog.Error("carrel-desktop: " + err.Error())
		os.Exit(1)
	}
}

// run starts the window. The address is an instance that already answers:
// CARREL_DESKTOP_URL, else the local one.
func run() error {
	addr := os.Getenv("CARREL_DESKTOP_URL")
	if addr == "" {
		addr = localAddress
	}

	app := application.New(application.Options{Name: "Carrel"})

	win := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:      "main",
		Title:     "Carrel",
		URL:       addr,
		Width:     1200,
		Height:    800,
		MinWidth:  720,
		MinHeight: 480,
		Mac:       application.MacWindow{TitleBar: application.MacTitleBarHiddenInset},
		Windows:   application.WindowsWindow{Theme: application.SystemDefault},
	})

	// The tray: the product is visible when the window is closed (D-1.1 #2).
	// A click toggles the window, a right click opens the menu — Wails'
	// defaults for a tray with an attached window and a menu.
	menu := application.NewMenu()
	menu.Add("Open Carrel").OnClick(func(*application.Context) {
		win.Show()
		win.Focus()
	})
	menu.AddSeparator()
	menu.Add("Quit").OnClick(func(*application.Context) { app.Quit() })
	tray := app.SystemTray.New()
	tray.SetTooltip("Carrel " + version)
	tray.SetMenu(menu)
	tray.AttachWindow(win)

	// A global key for the quick note (D-1.1 #1): the sheet itself is opened
	// by the page, so the key brings the window forward for now.
	if err := app.GlobalShortcut.Register("Ctrl+Alt+N", func() {
		win.Show()
		win.Focus()
	}); err != nil {
		slog.Warn("carrel-desktop: the global key is taken by another program: " + err.Error())
	}

	if err := app.Run(); err != nil {
		return fmt.Errorf("run: %w", err)
	}
	return nil
}
