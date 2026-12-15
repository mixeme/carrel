package main

// Local mode (D-3) is checked with the test binary as the child server: the
// classic helper-process pattern. The helper is this same program, told by an
// environment variable to answer /healthz instead of running the window.

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"testing"
	"time"
)

func TestMain(m *testing.M) {
	if os.Getenv("CARREL_DESKTOP_HELPER") == "1" {
		helperServer()
		return
	}
	os.Exit(m.Run())
}

// helperServer is the child: listen on CARREL_BIND:CARREL_PORT (D-3 assigns a
// free loopback port) and answer like the server does.
func helperServer() {
	port, err := strconv.Atoi(os.Getenv("CARREL_PORT"))
	if err != nil {
		fmt.Fprintln(os.Stderr, "helper: no CARREL_PORT")
		os.Exit(2)
	}
	addr := net.JoinHostPort(os.Getenv("CARREL_BIND"), strconv.Itoa(port))
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	})
	if err := http.ListenAndServe(addr, mux); err != nil {
		fmt.Fprintln(os.Stderr, "helper: "+err.Error())
		os.Exit(2)
	}
}

// TestLocalServiceStartsAndStops: the service is started beside the
// application on a free port, answers, and is gone after stop (D-3.1,
// D-5.1 — no orphaned process with open keys).
func TestLocalServiceStartsAndStops(t *testing.T) {
	if os.Getenv("CARREL_DESKTOP_HELPER") == "1" {
		t.Skip("helper process")
	}
	t.Setenv("CARREL_SERVER_BIN", os.Args[0])
	t.Setenv("CARREL_DESKTOP_HELPER", "1")

	s, err := startLocal(t.TempDir())
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if s == nil {
		t.Fatal("no service: the helper binary was not taken")
	}
	if s.addr == localAddress {
		t.Errorf("the service took the usual address instead of a free port: %s", s.addr)
	}
	if err := s.stop(); err != nil {
		t.Fatalf("stop: %v", err)
	}
	// Answering after stop means the child outlived the application.
	client := &http.Client{Timeout: 300 * time.Millisecond}
	if _, err := client.Get(s.addr + "healthz"); err == nil {
		t.Error("the service still answers after stop")
	}
	// Stopping twice is safe: the application may stop it and then shut down.
	if err := s.stop(); err != nil {
		t.Errorf("second stop: %v", err)
	}
}

// TestNoServerBinaryFallsBack: with no server beside the executable and none
// named, the window still opens — at the local address (D-3 not wired in).
func TestNoServerBinaryFallsBack(t *testing.T) {
	t.Setenv("CARREL_SERVER_BIN", "")
	if p := serverBinary(); p != "" {
		// A build with the server lying beside the test binary is fine too:
		// then the fallback is not what is under test.
		if _, err := os.Stat(p); err == nil {
			t.Skipf("a server binary exists at %s", p)
		}
	}
	s, err := startLocal(t.TempDir())
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if s != nil {
		_ = s.stop()
		t.Fatal("a service was started with no binary")
	}
}
