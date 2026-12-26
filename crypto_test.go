package main

import (
	"bytes"
	"crypto/rand"
	"errors"
	"strings"
	"testing"

	"filippo.io/age"
)

func newTestIdentity(t *testing.T) *age.X25519Identity {
	t.Helper()
	id, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// RSA-OAEP capped payloads at 190 bytes, so any real file failed to send.
func TestSealOpenLargePayload(t *testing.T) {
	id := newTestIdentity(t)
	data := make([]byte, 1<<20)
	if _, err := rand.Read(data); err != nil {
		t.Fatal(err)
	}

	msg, err := Seal(id.Recipient().String(), Payload{Type: typeFile, Name: "big.bin", Data: data})
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	got, err := Open(id, msg)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if got.Type != typeFile || got.Name != "big.bin" || !bytes.Equal(got.Data, data) {
		t.Fatalf("round trip mismatch: type=%q name=%q len=%d", got.Type, got.Name, len(got.Data))
	}
}

func TestSealOpenTextKeepsWhitespace(t *testing.T) {
	id := newTestIdentity(t)
	secret := "hunter2 secret\nsecond line\t "
	msg, err := Seal(id.Recipient().String(), Payload{Type: typeText, Data: []byte(secret)})
	if err != nil {
		t.Fatal(err)
	}
	got, err := Open(id, msg)
	if err != nil {
		t.Fatal(err)
	}
	if string(got.Data) != secret {
		t.Fatalf("got %q, want %q", got.Data, secret)
	}
}

// The message must be one chat-safe token, and still open after a chat
// client wraps it across lines or adds surrounding spaces.
func TestMessageIsOneTokenAndSurvivesWrapping(t *testing.T) {
	id := newTestIdentity(t)
	msg, err := Seal(id.Recipient().String(), Payload{Type: typeText, Data: []byte("s3cret")})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(msg, messagePrefix) || strings.ContainsAny(msg, " \t\r\n") {
		t.Fatalf("message is not a single prefixed token: %q", msg)
	}

	var wrapped strings.Builder
	wrapped.WriteString("  ")
	for i, r := range msg {
		if i > 0 && i%40 == 0 {
			wrapped.WriteString("\r\n")
		}
		wrapped.WriteRune(r)
	}
	wrapped.WriteString(" \n")

	got, err := Open(id, wrapped.String())
	if err != nil {
		t.Fatalf("Open wrapped: %v", err)
	}
	if string(got.Data) != "s3cret" {
		t.Fatalf("got %q", got.Data)
	}
}

func TestOpenWithWrongKeyFails(t *testing.T) {
	msg, err := Seal(newTestIdentity(t).Recipient().String(), Payload{Type: typeText, Data: []byte("x")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Open(newTestIdentity(t), msg); err == nil {
		t.Fatal("Open with the wrong key succeeded")
	}
}

func TestOpenRejectsTamperedMessage(t *testing.T) {
	id := newTestIdentity(t)
	msg, err := Seal(id.Recipient().String(), Payload{Type: typeText, Data: []byte("x")})
	if err != nil {
		t.Fatal(err)
	}
	b := []byte(msg)
	i := len(b) - 5
	if b[i] == 'A' {
		b[i] = 'B'
	} else {
		b[i] = 'A'
	}
	if _, err := Open(id, string(b)); err == nil {
		t.Fatal("Open accepted a tampered message")
	}
}

func TestOpenLegacyFormatGivesClearError(t *testing.T) {
	_, err := Open(newTestIdentity(t), "t:t,d:QUJD")
	if !errors.Is(err, ErrLegacyFormat) {
		t.Fatalf("got %v, want ErrLegacyFormat", err)
	}
}

func TestSealRejectsBadRecipient(t *testing.T) {
	if _, err := Seal("not-a-key", Payload{Type: typeText, Data: []byte("x")}); err == nil {
		t.Fatal("Seal accepted an invalid public key")
	}
}

func TestFingerprint(t *testing.T) {
	a := newTestIdentity(t).Recipient().String()
	b := newTestIdentity(t).Recipient().String()
	fa := Fingerprint(a)
	if fa != Fingerprint(a) {
		t.Fatal("fingerprint is not deterministic")
	}
	if fa == Fingerprint(b) {
		t.Fatal("different keys share a fingerprint")
	}
	if len(fa) != len("xxxx-xxxx-xxxx-xxxx") {
		t.Fatalf("unexpected fingerprint shape %q", fa)
	}
}
