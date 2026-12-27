package contact

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/openchack/cred-share/v2/internal/keyring"
)

const (
	ageKey  = "age1-fake-key-for-tests"
	sshKey1 = "ssh-ed25519:fake-key-one"
	sshKey2 = "ssh-rsa:fake-key-two"
)

func TestPathIsInTheKeyDir(t *testing.T) {
	home := t.TempDir()
	if got, want := Path(home), filepath.Join(keyring.Dir(home), "contacts"); got != want {
		t.Errorf("Path = %q, want %q", got, want)
	}
}

func TestLoadWithNoFileIsEmpty(t *testing.T) {
	cs, err := Load(t.TempDir())
	if err != nil || cs != nil {
		t.Errorf("Load = %v, %v; want nil, nil", cs, err)
	}
}

func TestSaveThenLoadKeepsNamesKeysAndOrder(t *testing.T) {
	home := t.TempDir()
	want := []Contact{
		{Name: "thakku", Keys: []string{ageKey}},
		{Name: "makku@work", Keys: []string{sshKey1, sshKey2}},
	}
	if err := Save(home, want); err != nil {
		t.Fatal(err)
	}
	got, err := Load(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("Load = %v, want %v", got, want)
	}
	for i := range want {
		if got[i].Name != want[i].Name || strings.Join(got[i].Keys, " ") != strings.Join(want[i].Keys, " ") {
			t.Errorf("contact %d = %v, want %v", i, got[i], want[i])
		}
	}
}

func TestSaveIsOwnerOnlyAndStartsWithAComment(t *testing.T) {
	home := t.TempDir()
	if err := Save(home, []Contact{{Name: "thakku", Keys: []string{ageKey}}}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(Path(home))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(data), "# ") {
		t.Errorf("file doesn't start with a comment:\n%s", data)
	}
	if runtime.GOOS == "windows" {
		return // no Unix permission bits
	}
	info, err := os.Stat(Path(home))
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("contacts file mode %o, want 600", perm)
	}
}

func TestSaveReplacesTheWholeFileAndLeavesNoTempFiles(t *testing.T) {
	home := t.TempDir()
	if err := Save(home, []Contact{{Name: "old", Keys: []string{ageKey}}}); err != nil {
		t.Fatal(err)
	}
	if err := Save(home, []Contact{{Name: "new", Keys: []string{ageKey}}}); err != nil {
		t.Fatal(err)
	}
	cs, err := Load(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 1 || cs[0].Name != "new" {
		t.Errorf("Load = %v, want only %q", cs, "new")
	}
	entries, err := os.ReadDir(keyring.Dir(home))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.Contains(e.Name(), ".tmp") {
			t.Errorf("temp file left behind: %s", e.Name())
		}
	}
}

func TestSaveNoneLeavesAnEmptyList(t *testing.T) {
	home := t.TempDir()
	if err := Save(home, []Contact{{Name: "thakku", Keys: []string{ageKey}}}); err != nil {
		t.Fatal(err)
	}
	if err := Save(home, nil); err != nil {
		t.Fatal(err)
	}
	if cs, err := Load(home); err != nil || len(cs) != 0 {
		t.Errorf("Load = %v, %v; want none", cs, err)
	}
}

func writeContacts(t *testing.T, home, text string) {
	t.Helper()
	if err := os.MkdirAll(keyring.Dir(home), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(Path(home), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLoadSkipsCommentsBlankLinesAndExtraSpace(t *testing.T) {
	home := t.TempDir()
	writeContacts(t, home, "# saved\n\n   \n  thakku   "+ageKey+"  \r\n# another\nmakku\t"+sshKey1+" "+sshKey2+"\n")
	cs, err := Load(home)
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 2 || cs[0].Name != "thakku" || len(cs[0].Keys) != 1 || cs[0].Keys[0] != ageKey ||
		cs[1].Name != "makku" || len(cs[1].Keys) != 2 {
		t.Errorf("Load = %v", cs)
	}
}

func TestLoadNamesTheBrokenLine(t *testing.T) {
	home := t.TempDir()
	writeContacts(t, home, "# saved\nthakku "+ageKey+"\njustaname\n")
	_, err := Load(home)
	if err == nil || !strings.Contains(err.Error(), "line 3") || !strings.Contains(err.Error(), Path(home)) {
		t.Errorf("Load error = %v; want it to name %s line 3", err, Path(home))
	}
}

func TestLoadReadsALineWithManyKeys(t *testing.T) {
	home := t.TempDir()
	keys := make([]string, 200) // longer than bufio's default 64 KiB line
	for i := range keys {
		keys[i] = "ssh-rsa:" + strings.Repeat("A", 500)
	}
	writeContacts(t, home, "thakku "+strings.Join(keys, " ")+"\n")
	cs, err := Load(home)
	if err != nil || len(cs) != 1 || len(cs[0].Keys) != len(keys) {
		t.Fatalf("Load = %d contacts, err %v; want 1 with %d keys", len(cs), err, len(keys))
	}
}

func TestLoadReportsAnUnreadableFile(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(Path(home), 0o700); err != nil { // a directory where the file should be
		t.Fatal(err)
	}
	if _, err := Load(home); err == nil {
		t.Error("Load of a directory: want an error")
	}
}

func TestValidName(t *testing.T) {
	for _, name := range []string{"thakku", "Makku", "t", "thakku.dev", "t_k", "t-k", "t+k", "me@work", "9lives", strings.Repeat("a", 64)} {
		if err := ValidName(name); err != nil {
			t.Errorf("ValidName(%q) = %v, want ok", name, err)
		}
	}
	for _, name := range []string{"", "-thakku", ".thakku", "@me", "two words", "tab\there", "a/b", "a:b", "née", strings.Repeat("a", 65), "age1thakku", "AGE1x", ageKey} {
		if err := ValidName(name); err == nil {
			t.Errorf("ValidName(%q) = nil, want an error", name)
		}
	}
}

func TestFind(t *testing.T) {
	cs := []Contact{{Name: "thakku", Keys: []string{ageKey}}, {Name: "makku", Keys: []string{sshKey1}}}
	if c, ok := Find(cs, "makku"); !ok || c.Keys[0] != sshKey1 {
		t.Errorf("Find(makku) = %v, %v", c, ok)
	}
	if _, ok := Find(cs, "Thakku"); ok {
		t.Error("Find is case-sensitive: Thakku should not match thakku")
	}
	if _, ok := Find(nil, "thakku"); ok {
		t.Error("Find in no contacts should find nothing")
	}
}

func TestSameKeys(t *testing.T) {
	a := []string{sshKey1, sshKey2}
	cases := []struct {
		b    []string
		want bool
	}{
		{[]string{sshKey1, sshKey2}, true},
		{[]string{sshKey2, sshKey1}, true},
		{[]string{sshKey1}, false},
		{[]string{sshKey1, sshKey2, ageKey}, false},
		{[]string{sshKey1, ageKey}, false},
		{nil, false},
	}
	for _, c := range cases {
		if got := SameKeys(a, c.b); got != c.want {
			t.Errorf("SameKeys(%v, %v) = %v, want %v", a, c.b, got, c.want)
		}
	}
	if !SameKeys(nil, []string{}) {
		t.Error("no keys and empty keys should be the same")
	}
	before := strings.Join(a, " ")
	SameKeys(a, []string{sshKey2, sshKey1})
	if strings.Join(a, " ") != before {
		t.Error("SameKeys reordered its argument")
	}
}

func TestFingerprints(t *testing.T) {
	one := Contact{Name: "thakku", Keys: []string{ageKey}}
	if got, want := one.Fingerprint(), keyring.Fingerprint(ageKey); got != want {
		t.Errorf("one key's fingerprint = %q, want the key's own %q", got, want)
	}
	two := Contact{Name: "makku", Keys: []string{sshKey1, sshKey2}}
	if two.Fingerprint() != KeysFingerprint([]string{sshKey1, sshKey2}) {
		t.Error("Contact.Fingerprint should be KeysFingerprint of its keys")
	}
	if KeysFingerprint([]string{sshKey1, sshKey2}) == KeysFingerprint([]string{sshKey1}) {
		t.Error("different key sets should have different fingerprints")
	}
}
