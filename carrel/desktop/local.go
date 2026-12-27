// Local mode (D-3): the application starts the server itself, on this
// machine, as a child process beside it, and stops it when it exits (D-5.1).
package main

import (
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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

// portableMarker is the file beside the app that makes a copy portable (D-7:
// the third answer of the installer on Windows, and the tar.gz on Linux). The
// installer writes it into the chosen folder; the app only looks for it.
const portableMarker = "portable.txt"

// dataDir is where the local instance keeps its state: the user's profile
// (D-3.3) — only encrypted connections and settings live there, where
// installedDataDir says. A portable copy keeps it in the data folder beside
// the app and writes nothing to the profile; portable says which of the two
// this is.
func dataDir() (string, bool, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", false, err
	}
	return dataDirIn(filepath.Dir(exe))
}

// dataDirIn decides by the folder the app runs from. CARREL_DESKTOP_DATA_DIR
// names the directory outright, and then the copy is not portable: that is
// how a developer runs it.
func dataDirIn(appDir string) (string, bool, error) {
	if d := os.Getenv("CARREL_DESKTOP_DATA_DIR"); d != "" {
		return d, false, nil
	}
	if _, err := os.Stat(filepath.Join(appDir, portableMarker)); err == nil {
		return filepath.Join(appDir, "data"), true, nil
	}
	dir, err := installedDataDir()
	return dir, false, err
}

// installedDataDir is where an installed copy keeps its data (D-3.3). On
// Windows that is %LOCALAPPDATA%\Carrel\data, as the table of the installer
// frames (desktop-3, desktop-4) names it; elsewhere the user's configuration
// directory.
func installedDataDir() (string, error) {
	if base := os.Getenv("LOCALAPPDATA"); base != "" && runtime.GOOS == "windows" {
		return filepath.Join(base, "Carrel", "data"), nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "Carrel"), nil
}

// instanceID names the one-application-per-user lock (D-5.1). A portable
// copy is another application: it runs beside an installed one, and a second
// launch of the same copy still hands itself to the first.
func instanceID(portable bool) string {
	if portable {
		return "ru.mixdep.carrel.desktop.portable"
	}
	return "ru.mixdep.carrel.desktop"
}

// keepInside points the directories a Linux desktop's libraries write to —
// the WebView's profile among them — into the copy's own folder, so that a
// portable copy leaves nothing in the profile (D-7). Windows is told where
// the WebView keeps its data by the application options; this is the same for
// WebKitGTK, which reads these when it starts. It has not been run on Linux:
// the development machine is Windows, and the Linux packages are verified
// there when they are built.
func keepInside(data string) {
	if runtime.GOOS == "windows" {
		return
	}
	for env, name := range map[string]string{"XDG_DATA_HOME": "data", "XDG_CACHE_HOME": "cache", "XDG_CONFIG_HOME": "config"} {
		dir := filepath.Join(data, "xdg", name)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			slog.Warn("carrel-desktop: " + env + " was not pointed into the portable folder: " + err.Error())
			continue
		}
		_ = os.Setenv(env, dir)
	}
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
