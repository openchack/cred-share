package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/openchack/cred-share/v2/internal/keyring"
)

// At a terminal, receive --once waits for the message to the new key.
func TestReceiveOnceAtATerminal(t *testing.T) {
	home := t.TempDir()
	// The receiver quits first: the key is kept for later.
	r := runTTY(t, home, "\n", "", nil, "receive", "--once")
	if r.code != 0 || !strings.Contains(r.stderr, "kept until it opens a message") {
		t.Fatalf("quit: %d %s", r.code, r.stderr)
	}
	key := strings.TrimSpace(r.stdout)
	msg := lastLine(runCLI(t, t.TempDir(), key+"\nhunter2", "send").stdout)

	// Then a new one-time key is asked for, but the earlier one's message pasted.
	r = runTTY(t, home, msg+"\n", "", nil, "receive", "--once")
	if r.code != 0 || !strings.HasSuffix(r.stdout, "hunter2\n") || !strings.Contains(r.stderr, "now deleted") {
		t.Fatalf("open: %d %q %s", r.code, r.stdout, r.stderr)
	}
	// One key, the second, is left; no everyday key was made.
	left, _ := filepath.Glob(filepath.Join(onceDir(home), "*"+onceKeySuffix))
	if len(left) != 1 {
		t.Errorf("one-time keys left: %v", left)
	}
	if _, err := os.Stat(keyring.IdentityPath(home)); err == nil {
		t.Error("--once made an everyday key")
	}
	fi, err := os.Stat(left[0])
	if err == nil && fi.Mode().Perm()&0o077 != 0 && !isWindows() {
		t.Errorf("a one-time key is readable by others: %v", fi.Mode())
	}
}

func TestOpenWithABrokenOnceKey(t *testing.T) {
	home := t.TempDir()
	if _, err := newOnceKey(home, false); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(onceDir(home), "bad"+onceKeySuffix), []byte("nonsense"), 0o600); err != nil {
		t.Fatal(err)
	}
	key := publicKey(t, t.TempDir())
	msg := lastLine(runCLI(t, t.TempDir(), key+"\nhunter2", "send").stdout)
	if r := runCLI(t, home, "", "receive", msg); r.code == 0 || !strings.Contains(r.stderr, "bad.key") {
		t.Errorf("%d %s", r.code, r.stderr)
	}
}

func TestOpenWithoutAnyKey(t *testing.T) {
	a := &app{home: t.TempDir(), errOut: &strings.Builder{}}
	key := publicKey(t, t.TempDir())
	msg := lastLine(runCLI(t, t.TempDir(), key+"\nhunter2", "send").stdout)
	if _, _, err := a.open(nil, msg); err == nil || !strings.Contains(err.Error(), "no key here") {
		t.Errorf("err = %v", err)
	}
	if _, _, err := a.open(nil, "cs1.!!"); err == nil {
		t.Error("a damaged message opened")
	}
}

func isWindows() bool { return filepath.Separator == '\\' }
