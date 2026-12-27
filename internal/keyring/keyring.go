// Package keyring is the receiver's key pair in ~/.cred-share, and the
// public keys a sender encrypts to: age X25519, post-quantum hybrid, and
// SSH keys.
package keyring

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"filippo.io/age"
	"filippo.io/age/agessh"
	"golang.org/x/crypto/ssh"
)

// The key pair is kept in IdentityFile, in DirName in the home directory.
const (
	DirName      = ".cred-share"
	IdentityFile = "identity"
)

// ErrExists is returned by Generate, without force, when there is a key
// pair already.
var ErrExists = errors.New("key pair already exists")

// PQKeyLen is the length of a post-quantum (hybrid) public key, age1pq1…
const PQKeyLen = 1959

// Identity is a receiver's private key and its public key: X25519
// (age1…), or post-quantum hybrid ML-KEM-768 + X25519 (age1pq1…).
type Identity struct {
	age.Identity
	Public string
}

func asIdentity(i age.Identity) (*Identity, bool) {
	switch k := i.(type) {
	case *age.X25519Identity:
		return &Identity{k, k.Recipient().String()}, true
	case *age.HybridIdentity:
		return &Identity{k, k.Recipient().String()}, true
	}
	return nil, false
}

// NewKey makes a key pair, post-quantum if pq, and returns it with the
// private key's encoding.
func NewKey(pq bool) (*Identity, string, error) {
	if pq {
		k, err := age.GenerateHybridIdentity()
		if err != nil {
			return nil, "", err
		}
		return &Identity{k, k.Recipient().String()}, k.String(), nil
	}
	k, err := age.GenerateX25519Identity()
	if err != nil {
		return nil, "", err
	}
	return &Identity{k, k.Recipient().String()}, k.String(), nil
}

// ParseIdentity reads the first X25519 or post-quantum key in a key file.
func ParseIdentity(r io.Reader, name string) (*Identity, error) {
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

// ParseRecipient parses a public key, X25519 or post-quantum, ignoring
// any whitespace a chat client put inside it, and returns it with its
// canonical form. It also parses an SSH key in cred-share's one-word form,
// TYPE:BASE64, as saved contacts hold the keys read from a key store.
func ParseRecipient(s string) (age.Recipient, string, error) {
	s = strings.Join(strings.Fields(s), "")
	if t, b64, ok := strings.Cut(s, ":"); ok && (t == sshEd25519 || t == sshRSA) {
		return ParseSSHRecipient(t + " " + b64)
	}
	if strings.HasPrefix(s, "age1pq1") {
		r, err := age.ParseHybridRecipient(s)
		return r, s, err
	}
	r, err := age.ParseX25519Recipient(s)
	return r, s, err
}

const (
	sshEd25519 = "ssh-ed25519"
	sshRSA     = "ssh-rsa"
)

// ParseSSHRecipient parses an SSH public key, a line of authorized_keys,
// that age can encrypt to: ssh-ed25519 or ssh-rsa. Its canonical form is
// TYPE:BASE64, without the comment.
func ParseSSHRecipient(line string) (age.Recipient, string, error) {
	pk, _, _, _, err := ssh.ParseAuthorizedKey([]byte(line))
	if err != nil {
		return nil, "", fmt.Errorf("malformed SSH key: %w", err)
	}
	var r age.Recipient
	switch pk.Type() {
	case sshEd25519:
		r, err = agessh.NewEd25519Recipient(pk)
	case sshRSA:
		r, err = agessh.NewRSARecipient(pk)
	default:
		return nil, "", fmt.Errorf("unsupported SSH key type %s", pk.Type())
	}
	if err != nil {
		return nil, "", err
	}
	return r, pk.Type() + ":" + base64.StdEncoding.EncodeToString(pk.Marshal()), nil
}

// ReadSSHPublicKey reads an SSH public key file, such as id_ed25519.pub.
func ReadSSHPublicKey(path string) (ssh.PublicKey, error) {
	data, err := os.ReadFile(path) // #nosec G304 -- the receiver's own SSH public key
	if err != nil {
		return nil, err
	}
	pk, _, _, _, err := ssh.ParseAuthorizedKey(data)
	return pk, err
}

// Dir is where cred-share keeps its files in home.
func Dir(home string) string { return filepath.Join(home, DirName) }

// IdentityPath is the receiver's private key file in home.
func IdentityPath(home string) string { return filepath.Join(Dir(home), IdentityFile) }

// Load reads the receiver's private key. It returns an error
// wrapping fs.ErrNotExist when there is none yet.
func Load(home string) (*Identity, error) {
	f, err := os.Open(IdentityPath(home))
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }() // read-only: nothing to lose on close
	return ParseIdentity(f, IdentityPath(home))
}

// Generate creates a new key pair. Without force it refuses to
// replace an existing one, since that makes messages already sent to the
// old key unreadable.
func Generate(home string, force, pq bool) (*Identity, error) {
	dir := Dir(home)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	// MkdirAll leaves an existing directory's mode alone. A directory needs
	// its x bit to be entered, so 0700 is owner-only here.
	if err := os.Chmod(dir, 0o700); err != nil { // #nosec G302 -- owner-only directory
		return nil, err
	}

	path := IdentityPath(home)
	if _, err := os.Stat(path); err == nil && !force {
		return nil, ErrExists
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}

	id, secret, err := NewKey(pq)
	if err != nil {
		return nil, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# created: %s\n", time.Now().Format(time.RFC3339))
	fmt.Fprintf(&b, "# public key: %s\n", id.Public)
	fmt.Fprintf(&b, "%s\n", secret)

	// Write a sibling and rename over the old key, so a failure part way
	// never leaves a truncated key behind.
	tmp, err := os.CreateTemp(dir, IdentityFile+".tmp*")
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

// LoadOrGenerate returns the existing key pair, creating one on
// first use.
func LoadOrGenerate(home string) (id *Identity, created bool, err error) {
	id, err = Load(home)
	if err == nil {
		return id, false, nil
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return nil, false, err
	}
	id, err = Generate(home, false, false)
	return id, err == nil, err
}

// Fingerprint is a short, readable digest of a public key, for the sender
// and receiver to compare over a second channel (a call, in person) so a
// swapped key in the chat is caught.
func Fingerprint(recipient string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(recipient)))
	h := hex.EncodeToString(sum[:8])
	return h[0:4] + "-" + h[4:8] + "-" + h[8:12] + "-" + h[12:16]
}

// ReplaceFile replaces a file in ~/.cred-share, readable only by the
// user. It writes a sibling and renames it over the old file, so a failure
// part way never loses what was there.
func ReplaceFile(home, name, text string) error {
	dir := Dir(home)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, name+".tmp*")
	if err != nil {
		return err
	}
	// Cleans up after a failure; after the rename there is nothing left to remove.
	defer func() { _ = os.Remove(tmp.Name()) }()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.WriteString(text); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(dir, name))
}
