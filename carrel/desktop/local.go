// Local mode (D-3): the application starts the server itself, on this
// machine, as a child process beside it, and stops it when it exits (D-5.1).
package main

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

// localService is the child server this process started.
type localService struct {
	cmd  *exec.Cmd
	addr string
	done chan error
	// once: stop may be called twice — the application's shutdown and a check
	// both call it — and the process is waited on and killed only once.
	once sync.Once
}

// freePort asks the system for a port free right now (D-3.1): the local
// instance has no reason to hold one number, and every reason not to argue
// with whatever already listens on the usual one.
func freePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

// serverBinary is the server beside this executable, or CARREL_SERVER_BIN.
// Empty when there is none: the caller then points at the local instance on
// the usual address, as the first window did.
func serverBinary() string {
	if p := os.Getenv("CARREL_SERVER_BIN"); p != "" {
		return p
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	name := "carrel-server"
	if filepath.Ext(exe) == ".exe" {
		name += ".exe"
	}
	p := filepath.Join(filepath.Dir(exe), name)
	if _, err := os.Stat(p); err != nil {
		return ""
	}
	return p
}

// dataDir is where the local instance keeps its state: the user's profile
// (D-3.3) — only encrypted connections and settings live there.
func dataDir() (string, error) {
	if d := os.Getenv("CARREL_DESKTOP_DATA_DIR"); d != "" {
		return d, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "Carrel"), nil
}

// startLocal starts the server beside this process on a free loopback port
// and waits until it answers. A nil service with a nil error means there is
// no server binary to start; the caller falls back to localAddress.
func startLocal(data string) (*localService, error) {
	bin := serverBinary()
	if bin == "" {
		return nil, nil
	}
	port, err := freePort()
	if err != nil {
		return nil, fmt.Errorf("free port: %w", err)
	}
	if err := os.MkdirAll(data, 0o700); err != nil {
		return nil, fmt.Errorf("data directory: %w", err)
	}
	cmd := exec.Command(bin)
	cmd.Env = append(os.Environ(),
		"CARREL_BIND=127.0.0.1",
		fmt.Sprintf("CARREL_PORT=%d", port),
		"CARREL_DATA_DIR="+data,
	)
	hideWindow(cmd)
	s := &localService{
		cmd:  cmd,
		addr: fmt.Sprintf("http://127.0.0.1:%d/", port),
		done: make(chan error, 1),
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start %s: %w", bin, err)
	}
	go func() { s.done <- cmd.Wait() }()
	client := &http.Client{Timeout: time.Second}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-s.done:
			return nil, fmt.Errorf("the local server exited before it answered: %v", err)
		default:
		}
		resp, err := client.Get(s.addr + "healthz")
		if err == nil {
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return s, nil
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	_ = s.stop()
	return nil, fmt.Errorf("the local server did not answer at %s within 10 s", s.addr)
}

// stop ends the child server. D-5.1: the application leaves no service
// behind — an orphaned process with open keys in memory is the worst outcome
// there is. Safe to call twice, and never fails: a child killed on purpose
// exits by a signal, and that is not a refusal.
func (s *localService) stop() error {
	if s == nil || s.cmd == nil || s.cmd.Process == nil {
		return nil
	}
	s.once.Do(func() {
		// Kill on an exited process fails on Windows; the wait below is what
		// says it ended, and an already exited child has.
		_ = s.cmd.Process.Kill()
		<-s.done
	})
	return nil
}
