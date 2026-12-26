package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestSafeFileName(t *testing.T) {
	cases := map[string]string{
		"creds.json":                 "creds.json",
		"../../.ssh/authorized_keys": "authorized_keys",
		"/etc/passwd":                "passwd",
		`..\..\windows\evil.dll`:     "evil.dll",
		"":                           defaultFileName,
		".":                          defaultFileName,
		"..":                         defaultFileName,
		"/":                          defaultFileName,
		"dir/":                       defaultFileName,
	}
	for in, want := range cases {
		if got := SafeFileName(in); got != want {
			t.Errorf("SafeFileName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWriteNewFileIsPrivateAndRefusesOverwrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "secret")
	if err := WriteNewFile(path, []byte("one")); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Fatalf("mode = %o, want 600", perm)
		}
	}

	if err := WriteNewFile(path, []byte("two")); err == nil {
		t.Fatal("WriteNewFile overwrote an existing file")
	}
	got, _ := os.ReadFile(path)
	if string(got) != "one" {
		t.Fatalf("existing file was changed to %q", got)
	}
}
