package main

import (
	"bytes"
	"strings"
	"testing"

	"filippo.io/age"
)

// Fuzz tests for the inputs that come from someone else: the message a
// sender pastes, and the file name inside it. Run one for longer with, say,
//
//	go test -run '^$' -fuzz '^FuzzOpen$' -fuzztime 1m
//
// Plain `go test` runs each against its seed corpus only.

func mustFuzzIdentity(f *testing.F) *age.X25519Identity {
	f.Helper()
	id, err := age.GenerateX25519Identity()
	if err != nil {
		f.Fatal(err)
	}
	return id
}

// FuzzOpen: whatever is pasted, Open never panics, and anything it accepts
// is a well-formed payload.
func FuzzOpen(f *testing.F) {
	id := mustFuzzIdentity(f)
	good, err := Seal(id.Recipient().String(), Payload{Type: typeText, Data: []byte("hunter2")})
	if err != nil {
		f.Fatal(err)
	}
	for _, seed := range []string{
		good,
		good[:len(good)/2],
		strings.ToUpper(good),
		messagePrefix,
		messagePrefix + "!!!",
		"t:text,d:abc",
		"",
		" \n\t",
		"age1qz",
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, msg string) {
		p, err := Open(id, msg)
		if err != nil {
			return
		}
		if p.Type != typeText && p.Type != typeFile {
			t.Fatalf("Open accepted a payload of type %q", p.Type)
		}
	})
}

// FuzzSealOpen: any secret and file name survive a round trip unchanged.
func FuzzSealOpen(f *testing.F) {
	id := mustFuzzIdentity(f)
	recipient := id.Recipient().String()
	f.Add(false, "", []byte("hunter2"))
	f.Add(false, "", []byte("  spaces and\nnew lines \n"))
	f.Add(true, "creds.json", []byte(`{"k":"v"}`))
	f.Add(true, "../../.ssh/authorized_keys", []byte{0, 1, 2, 0xff})
	f.Add(true, "ünïcødé  .txt", []byte{})

	f.Fuzz(func(t *testing.T, isFile bool, name string, data []byte) {
		in := Payload{Type: typeText, Data: data}
		if isFile {
			in = Payload{Type: typeFile, Name: name, Data: data}
		}
		msg, err := Seal(recipient, in)
		if err != nil {
			t.Fatal(err)
		}
		out, err := Open(id, msg)
		if err != nil {
			t.Fatalf("Open(Seal(p)) failed: %v", err)
		}
		if out.Type != in.Type || !bytes.Equal(out.Data, in.Data) {
			t.Fatalf("round trip changed the payload: got type %q, %d bytes; want type %q, %d bytes",
				out.Type, len(out.Data), in.Type, len(in.Data))
		}
		// encoding/json replaces invalid UTF-8 in strings, so compare the
		// name only when it is valid UTF-8.
		if isFile && strings.ToValidUTF8(name, "�") == name && out.Name != name {
			t.Fatalf("round trip changed the file name: got %q, want %q", out.Name, name)
		}
	})
}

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
		got := SafeFileName(name)
		if got == "" || got == "." || got == ".." {
			t.Fatalf("SafeFileName(%q) = %q", name, got)
		}
		if strings.ContainsAny(got, `/\`) {
			t.Fatalf("SafeFileName(%q) = %q, which has a path separator", name, got)
		}
		if strings.TrimSpace(got) == ".." || strings.TrimSpace(got) == "." {
			t.Fatalf("SafeFileName(%q) = %q, which names a directory", name, got)
		}
	})
}
