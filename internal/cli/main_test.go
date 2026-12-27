package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/openchack/cred-share/v2/internal/keyring"
)

func TestRunMainUsesTheHomeDirectoryAndStdin(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	stdin, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stdin.Close() }()

	var out, errOut bytes.Buffer
	if code := Main([]string{"receive"}, stdin, &out, &errOut); code != 0 {
		t.Fatalf("code %d: %s", code, errOut.String())
	}
	if !strings.HasPrefix(out.String(), "age1") {
		t.Errorf("stdout %q, want the public key", out.String())
	}
	if _, err := os.Stat(filepath.Join(home, keyring.DirName, keyring.IdentityFile)); err != nil {
		t.Errorf("key pair not made in $HOME: %v", err)
	}
}

func TestRunMainWithoutAHomeDirectory(t *testing.T) {
	if runtime.GOOS == "windows" || runtime.GOOS == "plan9" {
		t.Skip("home directory comes from other variables")
	}
	t.Setenv("HOME", "")
	var out, errOut bytes.Buffer
	if code := Main([]string{"receive"}, os.Stdin, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "home directory") {
		t.Fatalf("code %d, stderr %q", code, errOut.String())
	}
}

func TestIsPipe(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close(); _ = w.Close() }()
	f, err := os.Create(filepath.Join(t.TempDir(), "out"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if !isPipe(w) {
		t.Error("a pipe isn't a pipe")
	}
	if isPipe(f) || isPipe(&bytes.Buffer{}) {
		t.Error("a file or a buffer is a pipe")
	}
}

// Run as an AI agent runs it, with stdout a pipe, receive doesn't print a
// text secret.
func TestRunMainKeepsASecretOutOfAPipe(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	key := publicKey(t, home)
	s := runCLI(t, t.TempDir(), key+"\nhunter2", "send")
	msg := lastLine(s.stdout)

	stdin, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stdin.Close() }()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	var errOut bytes.Buffer
	code := Main([]string{"receive", msg}, stdin, w, &errOut)
	_ = w.Close()
	var out bytes.Buffer
	_, _ = out.ReadFrom(r)
	_ = r.Close()
	if code == 0 || strings.Contains(out.String(), "hunter2") || !strings.Contains(errOut.String(), "--print") {
		t.Errorf("code %d, stdout %q, stderr %q", code, out.String(), errOut.String())
	}
}
