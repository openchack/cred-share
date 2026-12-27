package cli

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"filippo.io/age"

	"github.com/openchack/cred-share/v2/internal/keyring"
	"github.com/openchack/cred-share/v2/internal/message"
	"github.com/openchack/cred-share/v2/internal/safefile"
)

// One-time keys: made by receive --once, each opens one message and is
// then deleted, so a message left in a chat or an AI agent's transcript
// can't be opened later even if the receiver's files leak. One that's
// never used is deleted after onceTTL.
const (
	onceDirName   = "once"
	onceKeySuffix = ".key"
	onceUsedFile  = "used" // marks that a one-time key has been used or expired
	onceTTL       = 7 * 24 * time.Hour
)

func onceDir(home string) string { return filepath.Join(keyring.Dir(home), onceDirName) }

// newOnceKey makes a one-time key pair and keeps its private key, readable
// only by the receiver, until it's used.
func newOnceKey(home string, pq bool) (*keyring.Identity, error) {
	dir := onceDir(home)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	if err := os.Chmod(keyring.Dir(home), 0o700); err != nil { // #nosec G302 -- owner-only directory
		return nil, err
	}
	id, secret, err := keyring.NewKey(pq)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256([]byte(id.Public))
	path := filepath.Join(dir, hex.EncodeToString(sum[:8])+onceKeySuffix)
	if err := safefile.Write(path, []byte(secret+"\n")); err != nil {
		return nil, err
	}
	return id, nil
}

type onceKey struct {
	path string
	id   *keyring.Identity
}

// onceKeys returns the unused one-time keys, deleting any that expired.
func onceKeys(home string, now time.Time) (keys []onceKey, expired int, err error) {
	paths, err := filepath.Glob(filepath.Join(onceDir(home), "*"+onceKeySuffix))
	if err != nil {
		return nil, 0, err
	}
	for _, p := range paths {
		fi, err := os.Stat(p)
		if err != nil {
			continue
		}
		if now.Sub(fi.ModTime()) > onceTTL {
			if removeOnceKey(home, p) == nil {
				expired++
			}
			continue
		}
		data, err := os.ReadFile(p) // #nosec G304 -- a one-time key file of our own
		if err != nil {
			return nil, expired, err
		}
		id, err := keyring.ParseIdentity(strings.NewReader(string(data)), p)
		if err != nil {
			return nil, expired, err
		}
		keys = append(keys, onceKey{p, id})
	}
	return keys, expired, nil
}

// removeOnceKey deletes a one-time key and notes that one was used, so a
// later message to it gets a clear reason it can't be opened.
func removeOnceKey(home, path string) error {
	if err := os.Remove(path); err != nil {
		return err
	}
	_ = safefile.Write(filepath.Join(onceDir(home), onceUsedFile), nil)
	return nil
}

// open opens msg with the receiver's everyday key, if there is one, or
// else with one of their one-time keys, or else with their SSH key. Call used once the secret has been
// saved or handed on: it deletes a one-time key that opened the message.
// Until then the key is kept, so a secret that couldn't be delivered (a
// file that exists, output that isn't printed) isn't lost with it.
func (a *app) open(id *keyring.Identity, msg string) (p message.Payload, used func() error, err error) {
	noop := func() error { return nil }
	if id != nil {
		if p, err = message.Open(id, msg); err == nil || !notForKey(err) {
			return p, noop, err
		}
	}
	keys, expired, kerr := onceKeys(a.home, time.Now())
	if kerr != nil {
		return message.Payload{}, noop, kerr
	}
	for _, k := range keys {
		p, oerr := message.Open(k.id, msg)
		if oerr == nil {
			return p, func() error {
				if rerr := removeOnceKey(a.home, k.path); rerr != nil {
					return fmt.Errorf("deleting the one-time key: %w", rerr)
				}
				fmt.Fprintln(a.errOut, "Opened with a one-time key, now deleted.")
				return nil
			}, nil
		}
		if !notForKey(oerr) {
			return message.Payload{}, noop, oerr
		}
		err = oerr
	}
	// Then the receiver's SSH keys, for a message to the keys they publish.
	p, ok, serr := a.openWithSSH(msg, err)
	if ok {
		return p, noop, nil
	}
	if serr != nil && !notForKey(serr) {
		return message.Payload{}, noop, serr
	}
	err = serr
	if err == nil {
		// No key to try: still say if the message itself is damaged.
		probe, gerr := age.GenerateX25519Identity()
		if gerr != nil {
			return message.Payload{}, noop, gerr
		}
		if _, perr := message.Open(probe, msg); perr != nil && !notForKey(perr) {
			return message.Payload{}, noop, perr
		}
		err = errors.New("cannot decrypt: there's no key here to open it")
	}
	if _, serr := os.Stat(filepath.Join(onceDir(a.home), onceUsedFile)); serr == nil || expired > 0 {
		return message.Payload{}, noop, fmt.Errorf("%w. If it was sent to a one-time key (receive --once), that key was for one message only: it has been used, or it expired after 7 days", err)
	}
	return message.Payload{}, noop, err
}

// notForKey reports whether err means the message was for another key.
func notForKey(err error) bool {
	var nm *age.NoIdentityMatchError
	return errors.As(err, &nm)
}
