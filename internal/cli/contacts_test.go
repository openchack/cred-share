package cli

import (
	"os"
	"strings"
	"testing"

	"github.com/openchack/cred-share/v2/internal/contact"
	"github.com/openchack/cred-share/v2/internal/keyring"
)

func TestContactsListsNothingWhenNoneSaved(t *testing.T) {
	r := runCLI(t, t.TempDir(), "", "contacts")
	if r.code != 0 || r.stdout != "" || !strings.Contains(r.stderr, "-save NAME") {
		t.Fatalf("code %d, stdout %q, stderr %q: want a hint on how to save one", r.code, r.stdout, r.stderr)
	}
}

func TestContactsRemoveUnknownAndBadUsage(t *testing.T) {
	home := t.TempDir()
	if r := runCLI(t, home, "", "contacts", "rm", "makku"); r.code == 0 || !strings.Contains(r.stderr, "no saved contact") {
		t.Fatalf("rm of an unknown name: code %d, stderr %q", r.code, r.stderr)
	}
	if r := runCLI(t, home, "", "contacts", "delete"); r.code == 0 || !strings.Contains(r.stderr, "usage") {
		t.Fatalf("bad usage: code %d, stderr %q", r.code, r.stderr)
	}
}

func TestDamagedContactsFileIsReported(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(keyring.Dir(home), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(contact.Path(home), []byte("# comment\n\nthakku\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"contacts"}, {"send", "-to", "thakku"}} {
		if r := runCLI(t, home, "x", args...); r.code == 0 || !strings.Contains(r.stderr, "line 3") {
			t.Errorf("%v: code %d, stderr %q: want the bad line reported", args, r.code, r.stderr)
		}
	}
}

func TestSavingTheSameKeyAgainKeepsOneEntry(t *testing.T) {
	sender, receiver := t.TempDir(), t.TempDir()
	key := publicKey(t, receiver)
	for range 2 {
		if r := runCLI(t, sender, "x", "send", "-to", key, "-save", "thakku"); r.code != 0 {
			t.Fatalf("send: %s", r.stderr)
		}
	}
	cs, err := contact.Load(sender)
	if err != nil || len(cs) != 1 {
		t.Fatalf("contacts %v, err %v: want one entry", cs, err)
	}
}
