package safefile

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestName(t *testing.T) {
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
		if got := Name(in); got != want {
			t.Errorf("Name(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestWriteIsPrivateAndRefusesOverwrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "secret")
	if err := Write(path, []byte("one")); err != nil {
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

	if err := Write(path, []byte("two")); err == nil {
		t.Fatal("Write overwrote an existing file")
	}
	got, _ := os.ReadFile(path)
	if string(got) != "one" {
		t.Fatalf("existing file was changed to %q", got)
	}
}
