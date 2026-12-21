// «Start at sign-in» (D-5.1, the first item of the app's settings, frame
// desktop-13): the system's registration of the app to launch at login. Wails
// v3 keeps it in Autostart; the helpers here are the one place the app asks
// it, so a test can put its own registration in place.
package main

import "github.com/wailsapp/wails/v3/pkg/application"

// autostart is what the system gives: turn the registration on or off, and
// read whether it is on.
type autostart interface {
	Enable() error
	Disable() error
	Status() (application.AutostartStatus, error)
}

// autostartOn reads the tick: a system that cannot say reads off.
func autostartOn(a autostart) bool {
	st, err := a.Status()
	return err == nil && st.Enabled
}

// setAutostart turns the registration on or off, and says why when it cannot.
func setAutostart(a autostart, on bool) error {
	if on {
		return a.Enable()
	}
	return a.Disable()
}
