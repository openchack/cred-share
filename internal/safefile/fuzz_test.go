package safefile

import (
	"strings"
	"testing"
)

// Run it for longer with, say,
//
//	go test -run '^$' -fuzz '^FuzzSafeFileName$' -fuzztime 1m ./internal/safefile
//
// Plain `go test` runs it against its seed corpus only.

// FuzzSafeFileName: whatever name the sender puts in the message, the file
// is saved inside the receiver's directory.
func FuzzSafeFileName(f *testing.F) {
	for _, seed := range []string{
		"creds.json", "../../.ssh/authorized_keys", "/etc/passwd",
		`..\..\windows\evil.dll`, "", ".", "..", "/", "dir/", " .. ", "a/ ..",
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, name string) {
		got := Name(name)
		if got == "" || got == "." || got == ".." {
			t.Fatalf("Name(%q) = %q", name, got)
		}
		if strings.ContainsAny(got, `/\`) {
			t.Fatalf("Name(%q) = %q, which has a path separator", name, got)
		}
		if strings.TrimSpace(got) == ".." || strings.TrimSpace(got) == "." {
			t.Fatalf("Name(%q) = %q, which names a directory", name, got)
		}
	})
}
