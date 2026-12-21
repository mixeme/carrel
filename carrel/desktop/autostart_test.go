package main

import (
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// fakeAutostart stands for the system's registration (D-5.1: «Start at
// sign-in» of the app's settings).
type fakeAutostart struct {
	on  bool
	err error
	set int
}

func (f *fakeAutostart) Enable() error {
	f.set++
	if f.err == nil {
		f.on = true
	}
	return f.err
}

func (f *fakeAutostart) Disable() error {
	f.set++
	if f.err == nil {
		f.on = false
	}
	return f.err
}

func (f *fakeAutostart) Status() (application.AutostartStatus, error) {
	return application.AutostartStatus{Enabled: f.on}, f.err
}

// The tick of «Start at sign-in» reads the system's registration and turns it
// on or off; a refusal leaves it as it was and is said, not swallowed.
func TestStartAtSignInTurnsTheRegistration(t *testing.T) {
	a := &fakeAutostart{}
	if autostartOn(a) {
		t.Error("an unregistered app reads as starting at sign-in")
	}
	if err := setAutostart(a, true); err != nil {
		t.Fatal(err)
	}
	if !autostartOn(a) {
		t.Error("turned on, and reads off")
	}
	if err := setAutostart(a, false); err != nil {
		t.Fatal(err)
	}
	if autostartOn(a) {
		t.Error("turned off, and reads on")
	}

	a.err = application.ErrAutostartNotSupported
	if err := setAutostart(a, true); err == nil {
		t.Error("a refusal was swallowed")
	}
	if autostartOn(a) {
		t.Error("a refused turn-on changed the tick")
	}
}
