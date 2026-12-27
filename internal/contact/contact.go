// Package contact is the sender's saved contacts: a name and the public
// keys it encrypts to, kept in ~/.cred-share.
package contact

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/openchack/cred-share/v2/internal/keyring"
)

// Saved contacts: a sender keeps a receiver's public key under a name, so
// the receiver needn't send it again. The file holds a name and its keys
// on each line: one age key, or the SSH keys read from a key store such as
// GitHub, each as TYPE:BASE64. Public keys aren't secret, but the file decides who a name
// encrypts to, so it is owner-only like the key pair, and a saved name is
// never pointed at a different key without removing it first.

const contactsFile = "contacts"

// Path is the contacts file in home.
func Path(home string) string { return filepath.Join(keyring.Dir(home), contactsFile) }

// Contact is a saved name and its public keys.
type Contact struct {
	Name string
	Keys []string
}

// Fingerprint is the contact's keys' fingerprint; for one key, the key's.
func (c Contact) Fingerprint() string { return KeysFingerprint(c.Keys) }

// KeysFingerprint is the fingerprint of keys, taken together.
func KeysFingerprint(keys []string) string { return keyring.Fingerprint(strings.Join(keys, " ")) }

// SameKeys reports whether a and b hold the same keys, in any order.
func SameKeys(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}

var contactNameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@+-]{0,63}$`)

// ValidName rejects names that could be mistaken for a key or that
// wouldn't survive the file format.
func ValidName(name string) error {
	if !contactNameRE.MatchString(name) || strings.HasPrefix(strings.ToLower(name), "age1") {
		return fmt.Errorf("contact name %q: use letters, digits and . _ @ + - (up to 64), not starting with age1", name)
	}
	return nil
}

// Load reads the saved contacts; none saved yet is not an error.
func Load(home string) ([]Contact, error) {
	f, err := os.Open(Path(home))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }() // read-only: nothing to lose on close

	var cs []Contact
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20) // a contact may have many SSH keys
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return nil, fmt.Errorf("%s line %d: want a name and a key", Path(home), n)
		}
		cs = append(cs, Contact{Name: fields[0], Keys: fields[1:]})
	}
	return cs, sc.Err()
}

// Save replaces the contacts file. It writes a sibling and renames
// it over the old file, so a failure part way never loses the others.
func Save(home string, cs []Contact) error {
	var b strings.Builder
	b.WriteString("# cred-share saved contacts: a name, then their public keys\n")
	for _, c := range cs {
		fmt.Fprintf(&b, "%s %s\n", c.Name, strings.Join(c.Keys, " "))
	}
	return keyring.ReplaceFile(home, contactsFile, b.String())
}

// Find returns the contact in cs called name.
func Find(cs []Contact, name string) (Contact, bool) {
	for _, c := range cs {
		if c.Name == name {
			return c, true
		}
	}
	return Contact{}, false
}
