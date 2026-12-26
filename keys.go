package main

import (
	"errors"
	"fmt"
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

func keyDir(home string) string       { return filepath.Join(home, credShareDir) }
func identityPath(home string) string { return filepath.Join(keyDir(home), identityFile) }

// loadIdentity reads the receiver's private key. It returns an error
// wrapping fs.ErrNotExist when there is none yet.
func loadIdentity(home string) (*age.X25519Identity, error) {
	f, err := os.Open(identityPath(home))
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }() // read-only: nothing to lose on close

	ids, err := age.ParseIdentities(f)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", identityPath(home), err)
	}
	for _, id := range ids {
		if x, ok := id.(*age.X25519Identity); ok {
			return x, nil
		}
	}
	return nil, fmt.Errorf("%s holds no X25519 key", identityPath(home))
}

// generateIdentity creates a new key pair. Without force it refuses to
// replace an existing one, since that makes messages already sent to the
// old key unreadable.
func generateIdentity(home string, force bool) (*age.X25519Identity, error) {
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

	id, err := age.GenerateX25519Identity()
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# created: %s\n", time.Now().Format(time.RFC3339))
	fmt.Fprintf(&b, "# public key: %s\n", id.Recipient())
	fmt.Fprintf(&b, "%s\n", id)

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
func loadOrGenerateIdentity(home string) (id *age.X25519Identity, created bool, err error) {
	id, err = loadIdentity(home)
	if err == nil {
		return id, false, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return nil, false, err
	}
	id, err = generateIdentity(home, false)
	return id, err == nil, err
}
