package cli

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode"

	"filippo.io/age"

	"github.com/openchack/cred-share/v2/internal/keyring"
)

const (
	// messagePrefix marks a cred-share message and its format version.
	messagePrefix = "cs1."

	typeText = "text"
	typeFile = "file"
)

// ErrLegacyFormat is returned for messages made by the RSA-based releases
// (the "t:<type>,d:<data>" format), which this version cannot read.
var ErrLegacyFormat = errors.New("message was made by an older version of cred-share; ask the sender to upgrade and send it again")

// Payload is what gets encrypted. The type and file name travel inside the
// ciphertext, so they are confidential and cannot be altered in transit.
type Payload struct {
	Type string `json:"type"`
	Name string `json:"name,omitempty"`
	Data []byte `json:"data"`
}

// Seal encrypts p to the age X25519 recipient (an "age1..." public key) and
// returns a single-line message that is safe to paste into chat or email.
//
// age wraps a random file key with X25519 and encrypts the payload with
// ChaCha20-Poly1305, so there is no size limit and the ciphertext is
// authenticated.
func Seal(recipient string, p Payload) (string, error) {
	return SealTo([]string{recipient}, p)
}

// SealTo is Seal to several public keys: any one of their private keys
// opens the message, as for a receiver's SSH keys read from GitHub.
func SealTo(recipients []string, p Payload) (string, error) {
	rs := make([]age.Recipient, 0, len(recipients))
	for _, k := range recipients {
		r, _, err := keyring.ParseRecipient(k)
		if err != nil {
			return "", fmt.Errorf("invalid public key: %w", err)
		}
		rs = append(rs, r)
	}
	plain, err := json.Marshal(p)
	if err != nil {
		return "", err
	}

	var buf bytes.Buffer
	w, err := age.Encrypt(&buf, rs...)
	if err != nil {
		return "", err
	}
	if _, err := w.Write(plain); err != nil {
		return "", err
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	return messagePrefix + base64.RawURLEncoding.EncodeToString(buf.Bytes()), nil
}

// Open decrypts a message made by Seal. Whitespace anywhere in msg is
// ignored, so a message a chat client wrapped across lines still opens.
func Open(id age.Identity, msg string) (Payload, error) {
	msg = strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, msg)

	if strings.HasPrefix(msg, "t:") {
		return Payload{}, ErrLegacyFormat
	}
	encoded, ok := strings.CutPrefix(msg, messagePrefix)
	if !ok {
		return Payload{}, fmt.Errorf("not a cred-share message (expected it to start with %q)", messagePrefix)
	}
	ct, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return Payload{}, fmt.Errorf("message is damaged (bad encoding): %w", err)
	}

	r, err := age.Decrypt(bytes.NewReader(ct), id)
	if err != nil {
		return Payload{}, fmt.Errorf("cannot decrypt: it was not encrypted to your key, or it was damaged: %w", err)
	}
	plain, err := io.ReadAll(r)
	if err != nil {
		return Payload{}, fmt.Errorf("message is damaged: %w", err)
	}

	var p Payload
	if err := json.Unmarshal(plain, &p); err != nil {
		return Payload{}, fmt.Errorf("message is damaged: %w", err)
	}
	if p.Type != typeText && p.Type != typeFile {
		return Payload{}, fmt.Errorf("unknown payload type %q", p.Type)
	}
	return p, nil
}

// Fingerprint is a short, readable digest of a public key, for the sender
// and receiver to compare over a second channel (a call, in person) so a
// swapped key in the chat is caught.
func Fingerprint(recipient string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(recipient)))
	h := hex.EncodeToString(sum[:8])
	return h[0:4] + "-" + h[4:8] + "-" + h[8:12] + "-" + h[12:16]
}
