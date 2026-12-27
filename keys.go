package main

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"filippo.io/age"
)

const (
	credShareDir = ".cred-share"
	identityFile = "identity"
)

var errKeyExists = errors.New("key pair already exists")

// pqKeyLen is the length of a post-quantum (hybrid) public key, age1pq1…
const pqKeyLen = 1959

// identity is a receiver's private key and its public key: X25519
// (age1…), or post-quantum hybrid ML-KEM-768 + X25519 (age1pq1…).
type identity struct {
	age.Identity
	Public string
}

func asIdentity(i age.Identity) (*identity, bool) {
	switch k := i.(type) {
	case *age.X25519Identity:
		return &identity{k, k.Recipient().String()}, true
	case *age.HybridIdentity:
		return &identity{k, k.Recipient().String()}, true
	}
	return nil, false
}

// newKey makes a key pair, post-quantum if pq, and returns it with the
// private key's encoding.
func newKey(pq bool) (*identity, string, error) {
	if pq {
		k, err := age.GenerateHybridIdentity()
		if err != nil {
			return nil, "", err
		}
		return &identity{k, k.Recipient().String()}, k.String(), nil
	}
	k, err := age.GenerateX25519Identity()
	if err != nil {
		return nil, "", err
	}
	return &identity{k, k.Recipient().String()}, k.String(), nil
}

// parseKeyFile reads the first X25519 or post-quantum key in a key file.
func parseKeyFile(r io.Reader, name string) (*identity, error) {
	ids, err := age.ParseIdentities(r)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", name, err)
	}
	for _, i := range ids {
		if k, ok := asIdentity(i); ok {
			return k, nil
		}
	}
	return nil, fmt.Errorf("%s holds no key cred-share can use", name)
}

// parseRecipient parses a public key, X25519 or post-quantum, ignoring
// any whitespace a chat client put inside it, and returns it with its
// canonical form.
func parseRecipient(s string) (age.Recipient, string, error) {
	s = strings.Join(strings.Fields(s), "")
	if strings.HasPrefix(s, "age1pq1") {
		r, err := age.ParseHybridRecipient(s)
		return r, s, err
	}
	r, err := age.ParseX25519Recipient(s)
	return r, s, err
}

func keyDir(home string) string       { return filepath.Join(home, credShareDir) }
func identityPath(home string) string { return filepath.Join(keyDir(home), identityFile) }

// loadIdentity reads the receiver's private key. It returns an error
// wrapping fs.ErrNotExist when there is none yet.
func loadIdentity(home string) (*identity, error) {
	f, err := os.Open(identityPath(home))
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }() // read-only: nothing to lose on close
	return parseKeyFile(f, identityPath(home))
}

// generateIdentity creates a new key pair. Without force it refuses to
// replace an existing one, since that makes messages already sent to the
// old key unreadable.
func generateIdentity(home string, force, pq bool) (*identity, error) {
	dir := keyDir(home)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	// MkdirAll leaves an existing directory's mode alone. A directory needs
	// its x bit to be entered, so 0700 is owner-only here.
	if err := os.Chmod(dir, 0o700); err != nil { // #nosec G302 -- owner-only directory
		return nil, err
	}

	path := identityPath(home)
	if _, err := os.Stat(path); err == nil && !force {
		return nil, errKeyExists
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}

	id, secret, err := newKey(pq)
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# created: %s\n", time.Now().Format(time.RFC3339))
	fmt.Fprintf(&b, "# public key: %s\n", id.Public)
	fmt.Fprintf(&b, "%s\n", secret)

	// Write a sibling and rename over the old key, so a failure part way
	// never leaves a truncated key behind.
	tmp, err := os.CreateTemp(dir, identityFile+".tmp*")
	if err != nil {
		return nil, err
	}
	// Cleans up after a failure; after the rename there is nothing left to remove.
	defer func() { _ = os.Remove(tmp.Name()) }()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return nil, err
	}
	if _, err := tmp.WriteString(b.String()); err != nil {
		_ = tmp.Close()
		return nil, err
	}
	if err := tmp.Close(); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return nil, err
	}
	return id, nil
}

// loadOrGenerateIdentity returns the existing key pair, creating one on
// first use.
func loadOrGenerateIdentity(home string) (id *identity, created bool, err error) {
	id, err = loadIdentity(home)
	if err == nil {
		return id, false, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return nil, false, err
	}
	id, err = generateIdentity(home, false, false)
	return id, err == nil, err
}
