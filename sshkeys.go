package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"filippo.io/age"
	"filippo.io/age/agessh"
	"golang.org/x/crypto/ssh"
)

// The receiver's SSH keys, for messages sent to the keys they publish on
// GitHub or GitLab. They're tried after cred-share's own keys.
var sshKeyFiles = []string{"id_ed25519", "id_rsa"}

type sshKey struct {
	path string
	id   age.Identity
	// problem is set when the key couldn't be used: a passphrase that
	// couldn't be asked for, or was wrong.
	problem *error
}

// sshKeys reads the receiver's SSH private keys that age can use. A key
// with a passphrase asks for it, without echo, only if a message is for it.
func (a *app) sshKeys() []sshKey {
	var keys []sshKey
	for _, name := range sshKeyFiles {
		path := filepath.Join(a.home, ".ssh", name)
		pemBytes, err := os.ReadFile(path) // #nosec G304 -- the receiver's own SSH key
		if err != nil {
			continue
		}
		id, err := agessh.ParseIdentity(pemBytes)
		if err == nil {
			keys = append(keys, sshKey{path: path, id: id})
			continue
		}
		var missing *ssh.PassphraseMissingError
		if !errors.As(err, &missing) {
			continue // a key type age can't use, or not a key
		}
		pub := missing.PublicKey
		if pub == nil {
			if pub, err = readPublicKey(path + ".pub"); err != nil {
				continue
			}
		}
		k := sshKey{path: path, problem: new(error)}
		k.id, err = agessh.NewEncryptedSSHIdentity(pub, pemBytes, func() ([]byte, error) {
			if !a.tty || a.readHidden == nil {
				*k.problem = fmt.Errorf("the message is for your SSH key %s, which has a passphrase: run cred-share in a terminal to type it", path)
				return nil, *k.problem
			}
			fmt.Fprintf(a.errOut, "Passphrase for %s (input hidden): ", path)
			pass, err := a.readHidden()
			if err != nil {
				*k.problem = fmt.Errorf("reading the passphrase for %s: %w", path, err)
				return nil, *k.problem
			}
			if _, err := ssh.ParseRawPrivateKeyWithPassphrase(pemBytes, pass); err != nil {
				*k.problem = fmt.Errorf("wrong passphrase for %s", path)
				return nil, *k.problem
			}
			return pass, nil
		})
		if err == nil {
			keys = append(keys, k)
		}
	}
	return keys
}

func readPublicKey(path string) (ssh.PublicKey, error) {
	data, err := os.ReadFile(path) // #nosec G304 -- the receiver's own SSH public key
	if err != nil {
		return nil, err
	}
	pk, _, _, _, err := ssh.ParseAuthorizedKey(data)
	return pk, err
}

// openWithSSH tries the receiver's SSH keys on msg. It returns err, the
// error so far, unchanged when none of them is the message's key.
func (a *app) openWithSSH(msg string, err error) (Payload, bool, error) {
	for _, k := range a.sshKeys() {
		p, oerr := Open(k.id, msg)
		if oerr == nil {
			return p, true, nil
		}
		if k.problem != nil && *k.problem != nil {
			return Payload{}, false, *k.problem
		}
		if !notForKey(oerr) {
			return Payload{}, false, oerr
		}
		err = oerr
	}
	return Payload{}, false, err
}
