package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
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
	if code := runMain([]string{"receive"}, stdin, &out, &errOut); code != 0 {
		t.Fatalf("code %d: %s", code, errOut.String())
	}
	if !strings.HasPrefix(out.String(), "age1") {
		t.Errorf("stdout %q, want the public key", out.String())
	}
	if _, err := os.Stat(filepath.Join(home, credShareDir, identityFile)); err != nil {
		t.Errorf("key pair not made in $HOME: %v", err)
	}
}

func TestRunMainWithoutAHomeDirectory(t *testing.T) {
	if runtime.GOOS == "windows" || runtime.GOOS == "plan9" {
		t.Skip("home directory comes from other variables")
	}
	t.Setenv("HOME", "")
	var out, errOut bytes.Buffer
	if code := runMain([]string{"receive"}, os.Stdin, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "home directory") {
		t.Fatalf("code %d, stderr %q", code, errOut.String())
	}
}
