package cli

import (
	"bytes"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/age"

	"github.com/openchack/cred-share/v2/internal/contact"
	"github.com/openchack/cred-share/v2/internal/keyring"
	"github.com/openchack/cred-share/v2/internal/message"
)

// runTTY runs the app as if on a terminal: lines come from stdin as typed,
// and a hidden secret comes from hidden (an error if hiddenErr is set).
func runTTY(t *testing.T, home, stdin, hidden string, hiddenErr error, args ...string) result {
	t.Helper()
	var out, errOut bytes.Buffer
	a := &app{
		home: home, in: strings.NewReader(stdin), out: &out, errOut: &errOut, tty: true,
		readHidden: func() ([]byte, error) { return []byte(hidden), hiddenErr },
	}
	code := a.run(args)
	return result{code: code, stdout: out.String(), stderr: errOut.String()}
}

// The whole exchange as two people do it at a terminal: the receiver waits
// for the message, the sender pastes the key and types the secret hidden.
func TestInteractiveExchange(t *testing.T) {
	receiver, sender := t.TempDir(), t.TempDir()
	key := publicKey(t, receiver)

	s := runTTY(t, sender, key+"\n", "hunter2", nil, "send")
	if s.code != 0 {
		t.Fatalf("send: %s", s.stderr)
	}
	for _, want := range []string{"Receiver's public key", "Secret (input hidden)"} {
		if !strings.Contains(s.stderr, want) {
			t.Errorf("send didn't show %q: %s", want, s.stderr)
		}
	}
	if strings.Contains(s.stdout+s.stderr, "hunter2") {
		t.Fatal("the secret was shown on screen")
	}
	msg := strings.TrimSpace(s.stdout)

	r := runTTY(t, receiver, msg+"\n", "", nil, "receive")
	if r.code != 0 {
		t.Fatalf("receive: %s", r.stderr)
	}
	if !strings.Contains(r.stderr, "Paste the message") || !strings.Contains(r.stderr, "Decrypted secret:") {
		t.Errorf("receive prompts: %s", r.stderr)
	}
	if !strings.HasSuffix(r.stdout, "hunter2\n") || !strings.HasPrefix(r.stdout, key) {
		t.Errorf("receive stdout = %q, want the key, then the secret", r.stdout)
	}
}

func TestInteractiveReceiveEnterQuits(t *testing.T) {
	r := runTTY(t, t.TempDir(), "\n", "", nil, "receive")
	if r.code != 0 || !strings.HasPrefix(r.stdout, "age1") {
		t.Fatalf("code %d, stdout %q: pressing Enter should just quit", r.code, r.stdout)
	}
}

func TestInteractiveSendHiddenReadFails(t *testing.T) {
	key := publicKey(t, t.TempDir())
	r := runTTY(t, t.TempDir(), "", "", errors.New("no terminal"), "send", "-to", key)
	if r.code == 0 || !strings.Contains(r.stderr, "reading secret") {
		t.Fatalf("code %d, stderr %q", r.code, r.stderr)
	}
}

// At a terminal the receiver is asked where to save a file, and can type
// another name or press Enter for the sender's.
func TestInteractiveReceiveFileAsksWhereToSave(t *testing.T) {
	receiver, sender := t.TempDir(), t.TempDir()
	key := publicKey(t, receiver)
	if err := os.WriteFile(filepath.Join(sender, "creds.json"), []byte(`{"a":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	chdir(t, sender)
	s := runCLI(t, sender, "", "send", "-to", key, "-file", "creds.json")
	if s.code != 0 {
		t.Fatalf("send: %s", s.stderr)
	}
	msg := strings.TrimSpace(s.stdout)

	dir := t.TempDir()
	chdir(t, dir)
	for _, c := range []struct{ typed, want string }{{"\n", "creds.json"}, {"mine.json\n", "mine.json"}} {
		r := runTTY(t, receiver, c.typed, "", nil, "receive", msg)
		if r.code != 0 || !strings.Contains(r.stderr, "Save file as [creds.json]") {
			t.Fatalf("typed %q: code %d, stderr %q", c.typed, r.code, r.stderr)
		}
		if _, err := os.Stat(filepath.Join(dir, c.want)); err != nil {
			t.Errorf("typed %q: %v", c.typed, err)
		}
	}
}

func TestSendFilePromptsForPath(t *testing.T) {
	key := publicKey(t, t.TempDir())
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	chdir(t, dir)
	if r := runCLI(t, t.TempDir(), "a.txt\n", "send", "-to", key, "-type", "file"); r.code != 0 || !strings.Contains(r.stderr, "File to send") {
		t.Fatalf("code %d, stderr %q", r.code, r.stderr)
	}
}

// Each way a send or receive can be refused says why.
func TestRefusals(t *testing.T) {
	home := t.TempDir()
	key := publicKey(t, home)
	dir := t.TempDir()
	chdir(t, dir)

	cases := []struct {
		name, stdin string
		args        []string
		code        int
		want        string
	}{
		{"no key given", "", []string{"send"}, 1, "public key is required"},
		{"key from 1.x", "", []string{"send", "-to", "LS0tLS1CRUdJTiBQVUJMSUMgS0VZLS0tLS0K"}, 1, "older version of cred-share"},
		{"not a key", "", []string{"send", "-to", "age1notakey"}, 1, "invalid public key"},
		{"bad -type", "x", []string{"send", "-to", key, "-type", "zip"}, 1, "-type must be text or file"},
		{"no file path", "\n", []string{"send", "-to", key, "-type", "file"}, 1, "file path is required"},
		{"missing file", "", []string{"send", "-to", key, "-file", "nope.txt"}, 1, "reading file"},
		{"bad -save name", "x", []string{"send", "-to", key, "-save", "two words"}, 1, "contact name"},
		{"unknown send flag", "", []string{"send", "-bogus"}, 2, "unknown flag: --bogus"},
		{"unknown receive flag", "", []string{"receive", "--bogus"}, 2, "unknown flag: --bogus"},
		{"unknown keygen flag", "", []string{"keygen", "-x"}, 2, "unknown shorthand flag: 'x'"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := runCLI(t, home, c.stdin, c.args...)
			if r.code != c.code || !strings.Contains(r.stderr, c.want) {
				t.Fatalf("code %d (want %d), stderr %q, want it to say %q", r.code, c.code, r.stderr, c.want)
			}
		})
	}
}

func TestFlagHelpIsNotAnError(t *testing.T) {
	for _, cmd := range []string{"send", "receive", "keygen"} {
		if r := runCLI(t, t.TempDir(), "", cmd, "-h"); r.code != 0 || !strings.Contains(r.stdout, "Usage:\n  cred-share "+cmd) {
			t.Errorf("%s -h: code %d, stdout %q", cmd, r.code, r.stdout)
		}
	}
}

func TestVersionAndHelpAliases(t *testing.T) {
	for _, args := range [][]string{{"version"}, {"--version"}} {
		if r := runCLI(t, t.TempDir(), "", args...); r.code != 0 || strings.TrimSpace(r.stdout) != version {
			t.Errorf("%v: code %d, stdout %q", args, r.code, r.stdout)
		}
	}
	for _, args := range [][]string{{}, {"help"}, {"-h"}, {"--help"}} {
		if r := runCLI(t, t.TempDir(), "", args...); r.code != 0 || !strings.Contains(r.stdout, "contacts    list, add or remove saved contacts") {
			t.Errorf("%v: code %d, help missing contacts", args, r.code)
		}
	}
}

// A key directory that can't be used is reported, not crashed on.
func TestUnusableKeyDirectory(t *testing.T) {
	home := t.TempDir()
	// A file where the key directory should be.
	if err := os.WriteFile(keyring.Dir(home), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"receive"}, {"keygen"}} {
		if r := runCLI(t, home, "", args...); r.code != 1 || !strings.Contains(r.stderr, "Error:") {
			t.Errorf("%v: code %d, stderr %q", args, r.code, r.stderr)
		}
	}
	if err := contact.Save(home, []contact.Contact{{Name: "a", Keys: []string{"age1x"}}}); err == nil {
		t.Error("contact.Save into a file should fail")
	}
}

func TestDamagedIdentityIsReported(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(keyring.Dir(home), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, content := range []string{"not a key\n", "# only a comment\n"} {
		if err := os.WriteFile(keyring.IdentityPath(home), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if r := runCLI(t, home, "", "receive"); r.code != 1 || !strings.Contains(r.stderr, keyring.IdentityPath(home)) {
			t.Errorf("identity %q: code %d, stderr %q", content, r.code, r.stderr)
		}
	}
}

func TestReceiveSaveFileFailureIsReported(t *testing.T) {
	receiver := t.TempDir()
	key := publicKey(t, receiver)
	msg, err := message.Seal(key, message.Payload{Type: message.TypeFile, Name: "a.txt", Data: []byte("x")})
	if err != nil {
		t.Fatal(err)
	}
	r := runCLI(t, receiver, "", "receive", "-o", filepath.Join(t.TempDir(), "no", "such", "dir", "a.txt"), msg)
	if r.code != 1 || !strings.Contains(r.stderr, "saving file") {
		t.Fatalf("code %d, stderr %q", r.code, r.stderr)
	}
}

func TestContactsRemoveKeepsTheOthers(t *testing.T) {
	sender := t.TempDir()
	for _, n := range []string{"thakku", "makku"} {
		key := publicKey(t, t.TempDir())
		if r := runCLI(t, sender, "x", "send", "-to", key, "-save", n); r.code != 0 {
			t.Fatal(r.stderr)
		}
	}
	if r := runCLI(t, sender, "", "contacts", "rm", "thakku"); r.code != 0 {
		t.Fatal(r.stderr)
	}
	r := runCLI(t, sender, "", "contacts")
	if strings.Contains(r.stdout, "thakku") || !strings.HasPrefix(r.stdout, "makku ") {
		t.Fatalf("contacts after rm thakku: %q", r.stdout)
	}
}

// failingReader fails every read, like a closed or broken stdin.
type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("stdin broke") }

func TestBrokenStdinIsReported(t *testing.T) {
	home := t.TempDir()
	key := publicKey(t, home)
	cases := []struct {
		tty  bool
		args []string
		want string
	}{
		{false, []string{"receive"}, "reading message"},
		{true, []string{"receive"}, "reading message"},
		{false, []string{"send"}, "reading public key"},
		{false, []string{"send", "-to", key, "-type", "file"}, "reading file path"},
		{false, []string{"send", "-to", key}, "reading secret"},
	}
	for _, c := range cases {
		var out, errOut bytes.Buffer
		a := &app{home: home, in: failingReader{}, out: &out, errOut: &errOut, tty: c.tty}
		if code := a.run(c.args); code != 1 || !strings.Contains(errOut.String(), c.want) {
			t.Errorf("%v (tty %v): code %d, stderr %q, want %q", c.args, c.tty, code, errOut.String(), c.want)
		}
	}
}

// sealRaw encrypts any bytes the way Seal does, to make messages Seal
// itself never would.
func sealRaw(t *testing.T, key string, plain []byte) string {
	t.Helper()
	r, err := age.ParseX25519Recipient(key)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	w, err := age.Encrypt(&buf, r)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(plain); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return message.Prefix + base64.RawURLEncoding.EncodeToString(buf.Bytes())
}

func TestOpenRejectsPayloadsSealNeverMakes(t *testing.T) {
	id, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	key := id.Recipient().String()
	for plain, want := range map[string]string{
		"not json":                     "message is damaged",
		`{"type":"zip","data":"eA=="}`: "unknown payload type",
	} {
		if _, err := message.Open(id, sealRaw(t, key, []byte(plain))); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: err %v, want %q", plain, err, want)
		}
	}
	if _, err := message.Open(id, message.Prefix+"!!!"); err == nil || !strings.Contains(err.Error(), "bad encoding") {
		t.Errorf("bad base64: err %v", err)
	}
}
