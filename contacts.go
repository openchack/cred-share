package main

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Saved contacts: a sender keeps a receiver's public key under a name, so
// the receiver needn't send it again. The file holds one "name key" pair
// per line. Public keys aren't secret, but the file decides who a name
// encrypts to, so it is owner-only like the key pair, and a saved name is
// never pointed at a different key without removing it first.

const contactsFile = "contacts"

func contactsPath(home string) string { return filepath.Join(keyDir(home), contactsFile) }

type contact struct{ Name, Key string }

var contactNameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@+-]{0,63}$`)

// validContactName rejects names that could be mistaken for a key or that
// wouldn't survive the file format.
func validContactName(name string) error {
	if !contactNameRE.MatchString(name) || strings.HasPrefix(strings.ToLower(name), "age1") {
		return fmt.Errorf("contact name %q: use letters, digits and . _ @ + - (up to 64), not starting with age1", name)
	}
	return nil
}

// loadContacts reads the saved contacts; none saved yet is not an error.
func loadContacts(home string) ([]contact, error) {
	f, err := os.Open(contactsPath(home))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }() // read-only: nothing to lose on close

	var cs []contact
	sc := bufio.NewScanner(f)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return nil, fmt.Errorf("%s line %d: want a name and a key", contactsPath(home), n)
		}
		cs = append(cs, contact{Name: fields[0], Key: fields[1]})
	}
	return cs, sc.Err()
}

// saveContacts replaces the contacts file. It writes a sibling and renames
// it over the old file, so a failure part way never loses the others.
func saveContacts(home string, cs []contact) error {
	dir := keyDir(home)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString("# cred-share saved contacts: a name, then their public key\n")
	for _, c := range cs {
		fmt.Fprintf(&b, "%s %s\n", c.Name, c.Key)
	}
	tmp, err := os.CreateTemp(dir, contactsFile+".tmp*")
	if err != nil {
		return err
	}
	// Cleans up after a failure; after the rename there is nothing left to remove.
	defer func() { _ = os.Remove(tmp.Name()) }()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.WriteString(b.String()); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), contactsPath(home))
}

func findContact(cs []contact, name string) (contact, bool) {
	for _, c := range cs {
		if c.Name == name {
			return c, true
		}
	}
	return contact{}, false
}
