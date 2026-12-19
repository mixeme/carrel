package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"carrel.dev/carrel/server/internal/conf"
	"carrel.dev/carrel/server/internal/crypt"
	"carrel.dev/carrel/server/internal/session"
	"carrel.dev/carrel/server/internal/store"
	"carrel.dev/carrel/server/internal/user"
)

func TestIssueConsoleWipeLink(t *testing.T) {
	dir := t.TempDir()
	key, err := crypt.CreateServerKey(dir)
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(dir, key)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := conf.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.DataDir = dir
	mgr := session.NewManager(cfg)
	svc := user.New(st, mgr, cfg)
	if err := svc.SetupFirstAdmin(context.Background(), "admin", "password123"); err != nil {
		t.Fatal(err)
	}

	bin := filepath.Join(t.TempDir(), "carrel-wipe.exe")
	out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput()
	if err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}

	// The server is not running: its store is closed before the command.
	st.Close()

	cmd := exec.Command(bin, "admin")
	cmd.Env = append(os.Environ(), "CARREL_DATA_DIR="+dir)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("run: %v stderr=%q", err, stderr.String())
	}
	link := strings.TrimSpace(stdout.String())
	if !strings.HasPrefix(link, "/forgot/") {
		t.Fatalf("link = %q", link)
	}
	token := strings.TrimPrefix(link, "/forgot/")
	if len(token) < 32 {
		t.Fatalf("token too short: %d", len(token))
	}

	st2, err := store.Open(dir, key)
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	snap := st2.Snapshot()
	admin := snap.UserByLogin("admin")
	if admin == nil {
		t.Fatal("admin missing")
	}
	found := false
	for _, tok := range snap.Tokens {
		if tok.Kind == "console_wipe" && tok.UserID == admin.ID && !tok.Used {
			found = true
			if time.Until(tok.ExpiresAt) > conf.ConsoleWipeLinkTTL {
				t.Fatalf("expires too far: %v", tok.ExpiresAt)
			}
		}
	}
	if !found {
		t.Fatal("console wipe token not stored")
	}
	foundAudit := false
	for _, e := range snap.Audit {
		if e.What == "user.console.wipe" && e.Whom == "admin" {
			foundAudit = true
		}
	}
	if !foundAudit {
		t.Fatal("audit entry missing")
	}

	// A data directory without a volume is a mistake, not a first run: the
	// command must fail and must not plant a server.key there.
	empty := t.TempDir()
	cmd = exec.Command(bin, "admin")
	cmd.Env = append(os.Environ(), "CARREL_DATA_DIR="+empty)
	if err := cmd.Run(); err == nil {
		t.Fatal("carrel-wipe succeeded on an empty data dir")
	}
	if _, err := os.Stat(filepath.Join(empty, crypt.ServerKey)); !os.IsNotExist(err) {
		t.Fatalf("server.key created in an empty data dir (stat err = %v)", err)
	}
}

// Review 15.12.2026, finding 49: with the server running, the command used
// to write its old copy of the state over the file and print a link the
// server never saw. It now refuses while the server holds the state's lock,
// and the file is left as it was.
func TestTheCommandRefusesWhileTheServerHoldsTheState(t *testing.T) {
	dir := t.TempDir()
	key, err := crypt.CreateServerKey(dir)
	if err != nil {
		t.Fatal(err)
	}
	// The "server": its store open on the volume.
	server, err := store.Open(dir, key)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	cfg, err := conf.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.DataDir = dir
	svc := user.New(server, session.NewManager(cfg), cfg)
	if err := svc.SetupFirstAdmin(context.Background(), "admin", "password123"); err != nil {
		t.Fatal(err)
	}
	state, err := os.ReadFile(filepath.Join(dir, store.StateFile))
	if err != nil {
		t.Fatal(err)
	}

	bin := filepath.Join(t.TempDir(), "carrel-wipe.exe")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	cmd := exec.Command(bin, "admin")
	cmd.Env = append(os.Environ(), "CARREL_DATA_DIR="+dir)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err == nil {
		t.Fatalf("the command ran while the server held the state: link %q", strings.TrimSpace(stdout.String()))
	}
	if !strings.Contains(stderr.String(), "another process") && !strings.Contains(stderr.String(), "in use") {
		t.Errorf("the refusal does not say the server is running: %q", stderr.String())
	}
	after, err := os.ReadFile(filepath.Join(dir, store.StateFile))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(state, after) {
		t.Error("the refused command changed the state file")
	}
}
