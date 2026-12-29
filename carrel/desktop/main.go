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
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

// version is set from VERSION at build time; the number is the app's own
// (decision of 14.12.2026): the server's version is a different one.
var version = "dev"

// localAddress is where an instance on this machine answers when there is no
// server binary beside the application (D-3): the first window's behaviour,
// kept as the fallback.
const localAddress = "http://127.0.0.1:8090/"

func main() {
	if err := run(); err != nil {
		slog.Error("carrel-desktop: " + err.Error())
		os.Exit(1)
	}
}

// run starts the window. The address is an instance that already answers
// (CARREL_DESKTOP_URL); without one the application starts the server beside
// itself (D-3) and stops it on exit (D-5.1). Either way the window opens the
// app's own proxy, which names it to the server (D-1.3) and draws the status
// line (D-1.2).
func run() error {
	var local *localService
	var data string
	// startErr is why the local server is not there: the window then says it,
	// with its log and what to try, instead of the program ending unseen
	// (D-5.1, «Служба не поднялась»).
	startErr := ""
	server := os.Getenv("CARREL_DESKTOP_URL")
	// The data directory is read first: it holds the app's settings, and the
	// address of the instance the app was last on (D-2) is one of them.
	data, portable, err := dataDir()
	if err != nil {
		return fmt.Errorf("data directory: %w", err)
	}
	if portable {
		// D-7: a portable copy writes nothing outside its folder. The sign-in
		// secret stays in the process, and on Linux the directories the
		// desktop's libraries write to are pointed into the folder.
		secretStore = memoryStore()
		keepInside(data)
	}
	settings := loadSettings(data)
	if server == "" && settings.UseSaved {
		// The saved address, chosen in the tray (D-2): the window is on it, and
		// there is no local service to stop. Empty falls back to the local one.
		server = settings.Server
	}
	if server == "" {
		local, err = startLocal(data)
		if err != nil {
			slog.Error("carrel-desktop: the local server did not start: " + err.Error())
			startErr = err.Error()
			server = localAddress
		} else if local != nil {
			server = local.addr
		} else {
			server = localAddress
		}
	}

	// The window talks to its own proxy, not to the instance: the proxy names
	// the sign-in as the application's (D-1.3, S-27.2) and carries the status
	// line (D-1.2): both versions as a pair, and in local mode what the
	// address is and where the data live. The notice above it (D-8) is the
	// app-newer-than-server warning, read once here.
	status := statusLine(version, server, local != nil, data, portable)
	notice := ""
	if startErr == "" {
		notice = newerAppNotice(version, serverVersion(server))
	}
	proxy, err := startProxy(server, status, notice, data, startErr)
	if err != nil {
		_ = local.stop()
		return fmt.Errorf("proxy: %w", err)
	}
	if portable {
		proxy.portable = true
		if exe, err := os.Executable(); err == nil {
			proxy.appDir, proxy.exeName = filepath.Dir(exe), filepath.Base(exe)
		}
	}

	// One application per user (D-5.1): a second launch hands itself to the
	// first, which shows its window, and exits.
	var win *application.WebviewWindow
	ns := notifications.New()
	appOptions := application.Options{
		Name: "Carrel",
		Services: []application.Service{
			application.NewService(ns),
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: instanceID(portable),
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if win != nil {
					win.Show()
					win.Focus()
				}
			},
		},
	}
	if portable {
		// The WebView's own profile is part of the copy: it goes beside the
		// data. Wails refuses to start when the path is not there, so it is
		// set only once it exists.
		if dir := filepath.Join(data, "webview"); os.MkdirAll(dir, 0o700) == nil {
			appOptions.Windows.WebviewUserDataPath = dir
		}
	}
	app := application.New(appOptions)
	// Reminders (D-5.4): the queue says what is due, once a minute, through
	// the system's notifications. What fills it from the instance's records
	// is a next step; the hidden title comes from the app's settings. The tick
	// stops with the app.
	reminders := newReminderQueue(systemNotifier{ns: ns})
	reminders.showTitle = settings.ShowReminderTitle
	reminders.setQuietClock(settings.QuietFrom, settings.QuietTo)
	// What is coming due is the instance's to count (GET /api/reminders, a
	// session through the proxy); every tick reads it and says what is due.
	// unreachable is the tray's line of D-5.2: a source that does not answer
	// must meet the eye, not wait for the window. The menu reads it below.
	unreachable := make(chan bool, 1)
	// requestPoll is «Poll now» of the tray (frame desktop-8): the minute's
	// read on request, through the same path, so the queue and the line of
	// an unreachable instance behave as they do by themselves.
	requestPoll := make(chan struct{}, 1)
	poll := reminderPoll{client: &http.Client{Timeout: 20 * time.Second}, base: server, queue: reminders, unreachable: unreachable}
	if poll.base == "" && proxy != nil {
		// The proxy forwards to the instance; the window's address reaches it
		// as any page does (and carries the session the window has).
		poll.base = proxy.addr
	}
	stopReminders := make(chan struct{})
	// todayLines is what the menu's «Today» shows, read every poll (GET
	// /api/today, the instance's day); the menu is rebuilt only when it
	// changes, by the reader below.
	todayChan := make(chan []todayLine, 1)
	today := todayRead{client: &http.Client{Timeout: 20 * time.Second}, base: poll.base}
	go func() {
		t := time.NewTicker(time.Minute)
		defer t.Stop()
		for {
			select {
			case <-t.C:
			case <-requestPoll:
			case <-stopReminders:
				return
			}
			if err := poll.once(); err != nil {
				slog.Debug("carrel-desktop: reminders not read: " + err.Error())
			}
			reminders.tick(time.Now())
			lines, err := today.once()
			if err != nil {
				slog.Debug("carrel-desktop: today not read: " + err.Error())
				continue
			}
			select {
			case <-todayChan:
			default:
			}
			select {
			case todayChan <- lines:
			case <-stopReminders:
				return
			}
		}
	}()

	// D-5.1: the application leaves no service behind. The key is wiped by
	// the server's own shutdown (S-28), so it is let go, not killed, when
	// the application is asked to quit; the window closes with it. What the
	// quick sheet could not send dies with the app too (D-5.3: in memory,
	// never on disk).
	app.OnShutdown(func() {
		close(stopReminders)
		_ = proxy.stop()
		_ = local.stop()
	})

	// The kept quick sheets get their attempt at the same minute the poll
	// has: the instance is asked, and what it takes leaves the box (D-5.3).
	stopPending := make(chan struct{})
	go func() {
		t := time.NewTicker(time.Minute)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				if n := proxy.pendingCount(); n > 0 {
					if err := proxy.retryPending(); err != nil {
						slog.Debug("carrel-desktop: the kept entries still wait: " + err.Error())
					}
				}
			case <-stopPending:
				return
			}
		}
	}()
	app.OnShutdown(func() { close(stopPending) })

	// Updates (D-8, the group «Updates» of frame desktop-13): with the tick on
	// the app reads the releases in the background — at start, when the page
	// turns the tick on, and every half hour when six have passed since the
	// last check — and says once, by a notification, that a newer version is
	// there. With the tick off nothing is asked. The link to the release
	// opens in the system's browser.
	proxy.onOpenExternal = func(at string) {
		if app.Browser != nil {
			_ = app.Browser.OpenURL(at)
		}
	}
	watcher := updateWatcher{checker: updateChecker{dir: data, source: proxy.updates, version: version}, out: systemNotifier{ns: ns}}
	requestUpdate := make(chan struct{}, 1)
	stopUpdates := make(chan struct{})
	proxy.onUpdateSettingsChanged = func() {
		select {
		case requestUpdate <- struct{}{}:
		default:
		}
	}
	go func() {
		t := time.NewTicker(30 * time.Minute)
		defer t.Stop()
		watcher.once()
		for {
			select {
			case <-t.C:
			case <-requestUpdate:
			case <-stopUpdates:
				return
			}
			watcher.once()
		}
	}()
	app.OnShutdown(func() { close(stopUpdates) })

	win = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:      "main",
		Title:     "Carrel",
		URL:       proxy.addr,
		Width:     1200,
		Height:    800,
		MinWidth:  720,
		MinHeight: 480,
		Mac:       application.MacWindow{TitleBar: application.MacTitleBarHiddenInset},
		Windows:   application.WindowsWindow{Theme: application.SystemDefault},
	})
	// Closing the window hides it to the tray when the setting says so (D-5.1,
	// frame desktop-13's «Closing the window hides to the tray»): the product
	// lives in the tray, and Quit there is the way out. Unticked, the close is
	// the end, as a window's close is.
	win.OnWindowEvent(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if !loadSettings(data).CloseToTray {
			return
		}
		e.Cancel()
		win.Hide()
	})

	// The quick sheet of the tray (D-5.2, D-5.3) is the product's own sheet,
	// in a window of the system over everything: the same address the top
	// bar's button opens. The main window is not raised for it, and the sheet
	// window closes itself once saved (the proxy sees the POST's redirect).
	quick := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:        "quick",
		Title:       "New note",
		URL:         proxy.addr,
		Width:       560,
		Height:      480,
		Hidden:      true,
		AlwaysOnTop: true,
		Mac:         application.MacWindow{TitleBar: application.MacTitleBarHiddenInset},
		Windows:     application.WindowsWindow{HiddenOnTaskbar: true},
	})
	proxy.onQuickSheetSaved = func() { quick.Close() }
	openQuick := func(title, path string) {
		quick.SetTitle(title)
		quick.SetURL(proxy.addr + path)
		quick.Show()
		quick.Focus()
	}

	// The tray: the product is visible when the window is closed (D-1.1 #2).
	// A click toggles the window, a right click opens the menu — Wails'
	// defaults for a tray with an attached window and a menu. The items of
	// the frame (desktop-8): what today is, the two quick sheets, the read on
	// request, the window, the end.
	menu := application.NewMenu()
	// «Today» is a submenu the poll refills: the instance's lines, soonest
	// first, or one line saying why it is empty.
	todayMenu := menu.AddSubmenu("Today")
	todayMenu.Add("Nothing read yet").SetEnabled(false)
	menu.Add("New note").OnClick(func(*application.Context) { openQuick("New note", "app/notes/quick/") })
	menu.Add("New event").OnClick(func(*application.Context) { openQuick("New event", "app/calendar/quick/") })
	menu.Add("Poll now").OnClick(func(*application.Context) { requestPoll <- struct{}{} })
	go func() {
		var shown []todayLine
		fresh := true
		for {
			select {
			case lines := <-todayChan:
				if !fresh && sameToday(shown, lines) {
					continue
				}
				shown, fresh = lines, false
				todayMenu.Clear()
				if len(lines) == 0 {
					todayMenu.Add("Nothing today").SetEnabled(false)
				}
				for _, l := range lines {
					todayMenu.Add(l.Label()).SetEnabled(false)
				}
				todayMenu.Update()
			case <-stopReminders:
				return
			}
		}
	}()
	menu.AddSeparator()
	// The app's own settings (frame desktop-13, the account menu's line): the
	// page the proxy serves, in the same window as a quick sheet.
	settingsTitle := "Carrel · application settings"
	if portable {
		settingsTitle = "Carrel · portable"
	}
	menu.Add("Application settings…").OnClick(func(*application.Context) { openQuick(settingsTitle, "app-settings") })
	menu.AddSeparator()
	// «Start at sign-in» (D-5.1, frame desktop-13): the system's registration,
	// ticked as it stands. A refusal is said in the log and the tick stays.
	startAtSignIn := menu.AddCheckbox("Start at sign-in", !portable && autostartOn(app.Autostart))
	startAtSignIn.OnClick(func(*application.Context) {
		if err := setAutostart(app.Autostart, !autostartOn(app.Autostart)); err != nil {
			slog.Warn("carrel-desktop: start at sign-in was not changed: " + err.Error())
		}
		startAtSignIn.SetChecked(autostartOn(app.Autostart))
	})
	if portable {
		// A portable copy has nowhere to register itself without leaving a
		// trace outside its folder (D-7): the item is there, and off.
		startAtSignIn.SetEnabled(false)
	} else {
		// The settings page sets the same registration (its POST carries the
		// tick), and this one follows it: two doors of one command, as D-2
		// says of the instance switcher.
		proxy.autostart = app.Autostart
		proxy.onAutostartChanged = func(on bool) { startAtSignIn.SetChecked(on) }
	}
	// «Closing the window hides to the tray» (frame desktop-13), the next line
	// of the app's settings: the tick saves the choice, and the close reads it.
	// Each tick flips the file as it stands (flipSetting), not the copy read at
	// start: the settings page saves the same file while the app runs.
	hideToTray := menu.AddCheckbox("Closing the window hides to the tray", settings.CloseToTray)
	hideToTray.OnClick(func(*application.Context) {
		on, err := flipSetting(data, func(s *appSettings) *bool { return &s.CloseToTray })
		if err != nil {
			slog.Warn("carrel-desktop: the setting was not saved: " + err.Error())
		}
		hideToTray.SetChecked(on)
	})
	// The instance the window is on (D-2, the switcher of the account menu):
	// the local server beside the app, or the address saved in the settings.
	// Wails has no text prompt, so the address itself is set in desktop.json;
	// this tick only chooses between the two, and says that the next start
	// opens it.
	useSaved := menu.AddCheckbox("Use the saved instance", settings.UseSaved && settings.Server != "")
	useSaved.SetEnabled(settings.Server != "")
	useSaved.OnClick(func(*application.Context) {
		if loadSettings(data).Server == "" {
			return
		}
		on, err := flipSetting(data, func(s *appSettings) *bool { return &s.UseSaved })
		if err != nil {
			slog.Warn("carrel-desktop: the setting was not saved: " + err.Error())
		}
		useSaved.SetChecked(on)
	})
	menu.AddSeparator()
	// The instance that does not answer meets the eye here too (D-5.2): the
	// line stands only while the last poll failed, and says what it means.
	unreachableLine := menu.Add("No answer from the server")
	unreachableLine.SetEnabled(false)
	unreachableLine.SetHidden(true)
	go func() {
		for {
			select {
			case failed := <-unreachable:
				unreachableLine.SetHidden(!failed)
			case <-stopReminders:
				return
			}
		}
	}()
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

	// The global key is the quick note's (D-1.1 #1, D-5.3; the frames name it
	// Ctrl+Shift+N by default): it opens the same quick sheet the tray's item
	// does, in its own window over everything, without raising the main one —
	// the key is pressed not looking at the screen. The settings page changes
	// it, and the callback below moves the one registration to the new key.
	openNote := func() { openQuick("New note", "app/notes/quick/") }
	key := settings.globalKey()
	if err := app.GlobalShortcut.Register(key, openNote); err != nil {
		slog.Warn("carrel-desktop: the global key is taken by another program: " + err.Error())
	}
	proxy.onGlobalKeyChanged = func(next string) {
		if next == key {
			return
		}
		// The old key goes first: Register refuses an accelerator already
		// registered, and a failed new one must not leave the note keyless.
		if err := app.GlobalShortcut.Unregister(key); err != nil {
			slog.Warn("carrel-desktop: the old global key was not released: " + err.Error())
			return
		}
		if err := app.GlobalShortcut.Register(next, openNote); err != nil {
			slog.Warn("carrel-desktop: the new global key was not taken: " + err.Error())
			_ = app.GlobalShortcut.Register(key, openNote)
			return
		}
		key = next
	}

	if err := app.Run(); err != nil {
		return fmt.Errorf("run: %w", err)
	}
	return nil
}
