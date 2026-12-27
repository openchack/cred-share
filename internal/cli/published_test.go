package cli

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/openchack/cred-share/v2/internal/contact"
	"github.com/openchack/cred-share/v2/internal/keyring"
	"github.com/openchack/cred-share/v2/internal/message"
)

// sshHome makes a home with an ed25519 SSH key, published as thakku's keys
// on h, and returns the home and the public key line.
func sshHome(t *testing.T, h *keyHost, passphrase string) (string, string) {
	t.Helper()
	home := t.TempDir()
	priv, pub, err := newSSHKey(passphrase)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "id_ed25519"), priv, 0o600); err != nil {
		t.Fatal(err)
	}
	h.publish("thakku", pub+"\n")
	return home, pub
}

type cliRun struct {
	home, stdin string
	host        *keyHost
	tty         bool
	hidden      []string // what readHidden returns, in turn
}

func (c cliRun) run(t *testing.T, args ...string) result {
	t.Helper()
	var out, errOut bytes.Buffer
	if c.host == nil {
		c.host = &keyHost{}
	}
	a := &app{home: c.home, in: strings.NewReader(c.stdin), out: &out, errOut: &errOut, keysClient: c.host.client(), tty: c.tty}
	a.readHidden = func() ([]byte, error) {
		if len(c.hidden) == 0 {
			return nil, os.ErrClosed
		}
		s := c.hidden[0]
		c.hidden = c.hidden[1:]
		return []byte(s), nil
	}
	code := a.run(args)
	return result{code: code, stdout: out.String(), stderr: errOut.String()}
}

func TestParseKeysList(t *testing.T) {
	_, ed, err := newSSHKey("")
	if err != nil {
		t.Fatal(err)
	}
	sk, err := fakeSKKey()
	if err != nil {
		t.Fatal(err)
	}
	body := "\n" + ed + "\n" + sk + "\necdsa-sha2-nistp256 AAAAE2VjZHNh\n"
	usable, skipped := parseKeysList(body)
	if len(usable) != 1 || !strings.HasPrefix(usable[0], "ssh-ed25519:") {
		t.Errorf("usable %q", usable)
	}
	if len(skipped) != 2 || skipped[0] != "sk-ssh-ed25519@openssh.com" || skipped[1] != "ecdsa-sha2-nistp256" {
		t.Errorf("skipped %q", skipped)
	}
}

func TestSendToPublishedKeysTellsWhatItSkipped(t *testing.T) {
	h := &keyHost{}
	defer h.close()
	_, ed, err := newSSHKey("")
	if err != nil {
		t.Fatal(err)
	}
	sk, err := fakeSKKey()
	if err != nil {
		t.Fatal(err)
	}
	h.publish("thakku", ed+"\n"+sk+"\n")
	r := cliRun{home: t.TempDir(), stdin: "x", host: h}.run(t, "send", "-to", "gh:thakku")
	if r.code != 0 || !strings.Contains(r.stderr, "sk-ssh-ed25519@openssh.com") || !strings.Contains(r.stderr, "https://github.com/thakku.keys") {
		t.Fatalf("%+v", r)
	}
}

func TestStoreUserNamesAreChecked(t *testing.T) {
	h := &keyHost{}
	for _, to := range []string{"gh:", "gh:../x", "gh:a/b", "gh:a?b", "gl:x@", "gl:x@bad/host", "gl:x@a_b", "nope:thakku"} {
		r := cliRun{home: t.TempDir(), stdin: "x", host: h}.run(t, "send", "-to", to)
		if r.code == 0 || r.stdout != "" {
			t.Errorf("%s: %+v", to, r)
		}
	}
	if got := h.urls(); len(got) != 0 {
		t.Errorf("fetched %q", got)
	}
	r := cliRun{home: t.TempDir(), stdin: "x", host: h}.run(t, "send", "-to", "nope:thakku")
	if !strings.Contains(r.stderr, `unknown key store "nope"`) || !strings.Contains(r.stderr, "gh, gl, local") {
		t.Errorf("unknown store: %s", r.stderr)
	}
}

func TestNoNetwork(t *testing.T) {
	r := cliRun{home: t.TempDir(), stdin: "x"}.run(t, "send", "-to", "gh:thakku")
	if r.code == 0 || r.stdout != "" || !strings.Contains(r.stderr, "https://github.com/thakku.keys") {
		t.Fatalf("%+v", r)
	}
}

func TestKeysListTooLargeOrEmpty(t *testing.T) {
	h := &keyHost{}
	defer h.close()
	h.publish("big", strings.Repeat("x", maxKeysSize+1))
	h.publish("none", "")
	r := cliRun{home: t.TempDir(), stdin: "x", host: h}.run(t, "send", "-to", "gh:big")
	if r.code == 0 || !strings.Contains(r.stderr, "too large") {
		t.Errorf("too large: %+v", r)
	}
	r = cliRun{home: t.TempDir(), stdin: "x", host: h}.run(t, "send", "-to", "gh:none")
	if r.code == 0 || !strings.Contains(r.stderr, "no SSH keys") || !strings.Contains(r.stderr, "cred-share public key") {
		t.Errorf("no keys: %+v", r)
	}
}

func TestRedirectAwayFromHTTPSIsRefused(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		http.Redirect(rw, req, "http://evil.example.com/thakku.keys", http.StatusFound)
	}))
	defer srv.Close()
	h := &keyHost{srv: srv}
	r := cliRun{home: t.TempDir(), stdin: "x", host: h}.run(t, "send", "-to", "gh:thakku")
	if r.code == 0 || !strings.Contains(r.stderr, "https") {
		t.Fatalf("%+v", r)
	}
	if got := h.urls(); len(got) != 1 {
		t.Errorf("followed the redirect: %q", got)
	}
}

func TestChangedKeysAtATerminal(t *testing.T) {
	h := &keyHost{}
	defer h.close()
	sender := t.TempDir()
	sshHome(t, h, "")
	if r := (cliRun{home: sender, stdin: "x", host: h}).run(t, "send", "-to", "gh:thakku"); r.code != 0 {
		t.Fatalf("first send: %+v", r)
	}
	sshHome(t, h, "") // new keys
	r := cliRun{home: sender, stdin: "n\n", host: h, tty: true, hidden: []string{"secret"}}.run(t, "send", "-to", "gh:thakku")
	if r.code == 0 || r.stdout != "" || !strings.Contains(r.stderr, "changed") {
		t.Fatalf("answered no: %+v", r)
	}
	r = cliRun{home: sender, stdin: "y\n", host: h, tty: true, hidden: []string{"secret"}}.run(t, "send", "-to", "gh:thakku")
	if r.code != 0 || !strings.HasPrefix(r.stdout, message.Prefix) {
		t.Fatalf("answered yes: %+v", r)
	}
	// Accepted, the new keys are remembered.
	if r := (cliRun{home: sender, stdin: "x", host: h}).run(t, "send", "-to", "gh:thakku"); r.code != 0 {
		t.Fatalf("after accepting: %+v", r)
	}
}

func TestSaveRefusesToRepointAContact(t *testing.T) {
	h := &keyHost{}
	defer h.close()
	sender := t.TempDir()
	key := publicKey(t, t.TempDir())
	if r := runCLI(t, sender, "x", "send", "-to", key, "-save", "thakku"); r.code != 0 {
		t.Fatal(r.stderr)
	}
	sshHome(t, h, "")
	r := cliRun{home: sender, stdin: "x", host: h}.run(t, "send", "-to", "gh:thakku", "-save", "thakku")
	if r.code == 0 || !strings.Contains(r.stderr, "already saved") {
		t.Fatalf("%+v", r)
	}
}

func TestOldAndNewContactLines(t *testing.T) {
	home := t.TempDir()
	key := publicKey(t, t.TempDir())
	_, ed, err := newSSHKey("")
	if err != nil {
		t.Fatal(err)
	}
	ssh1 := sshKeyArg(ed)
	if err := os.MkdirAll(keyring.Dir(home), 0o700); err != nil {
		t.Fatal(err)
	}
	text := "# cred-share saved contacts\nmakku " + key + "\nthakku " + ssh1 + " " + ssh1 + "\n"
	if err := os.WriteFile(contact.Path(home), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	cs, err := contact.Load(home)
	if err != nil || len(cs) != 2 || len(cs[0].Keys) != 1 || len(cs[1].Keys) != 2 {
		t.Fatalf("contacts %+v, err %v", cs, err)
	}
	for _, name := range []string{"makku", "thakku"} {
		if r := runCLI(t, home, "x", "send", "-to", name); r.code != 0 {
			t.Errorf("send to %s: %s", name, r.stderr)
		}
	}
	if r := runCLI(t, home, "", "contacts"); r.code != 0 || !strings.Contains(r.stdout, ssh1) {
		t.Errorf("contacts: %+v", r)
	}
}

func TestReceiveWithAnRSAKey(t *testing.T) {
	home := t.TempDir()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	block, err := ssh.MarshalPrivateKey(k, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".ssh"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".ssh", "id_rsa"), pem.EncodeToMemory(block), 0o600); err != nil {
		t.Fatal(err)
	}
	pub, err := ssh.NewPublicKey(&k.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	h := &keyHost{}
	defer h.close()
	h.publish("thakku", string(ssh.MarshalAuthorizedKey(pub)))
	r := cliRun{home: t.TempDir(), stdin: "rsa secret", host: h}.run(t, "send", "-to", "gh:thakku")
	if r.code != 0 {
		t.Fatal(r.stderr)
	}
	r = runCLI(t, home, "", "receive", strings.TrimSpace(r.stdout))
	if r.code != 0 || r.stdout != "rsa secret\n" {
		t.Fatalf("%+v", r)
	}
}

func TestPassphraseProtectedKeyProblems(t *testing.T) {
	h := &keyHost{}
	defer h.close()
	home, _ := sshHome(t, h, "open sesame")
	r := cliRun{home: t.TempDir(), stdin: "x", host: h}.run(t, "send", "-to", "gh:thakku")
	if r.code != 0 {
		t.Fatal(r.stderr)
	}
	msg := strings.TrimSpace(r.stdout)
	// Not at a terminal, there's no way to ask.
	r = runCLI(t, home, "", "receive", msg)
	if r.code == 0 || !strings.Contains(r.stderr, "passphrase") || !strings.Contains(r.stderr, "terminal") {
		t.Errorf("no terminal: %+v", r)
	}
	r = cliRun{home: home, tty: true, hidden: []string{"wrong"}}.run(t, "receive", msg)
	if r.code == 0 || !strings.Contains(r.stderr, "passphrase") {
		t.Errorf("wrong passphrase: %+v", r)
	}
	r = cliRun{home: home, tty: true, hidden: []string{"open sesame"}}.run(t, "receive", msg)
	if r.code != 0 || r.stdout != "x\n" {
		t.Errorf("right passphrase: %+v", r)
	}
}

func TestMessageForSomeoneElseStillSaysSo(t *testing.T) {
	h := &keyHost{}
	defer h.close()
	home, _ := sshHome(t, h, "open sesame")
	other := publicKey(t, t.TempDir())
	r := runCLI(t, t.TempDir(), "x", "send", "-to", other)
	if r.code != 0 {
		t.Fatal(r.stderr)
	}
	// The SSH key isn't asked to open a message that isn't for it.
	r = cliRun{home: home, tty: true}.run(t, "receive", strings.TrimSpace(r.stdout))
	if r.code == 0 || !strings.Contains(r.stderr, "not encrypted to your key") || strings.Contains(r.stderr, "assphrase") {
		t.Fatalf("%+v", r)
	}
}

func TestMCPSendToPublishedKeys(t *testing.T) {
	h := &keyHost{}
	defer h.close()
	home, _ := sshHome(t, h, "")
	sender := t.TempDir()
	path := filepath.Join(sender, "token.txt")
	if err := os.WriteFile(path, []byte("tok"), 0o600); err != nil {
		t.Fatal(err)
	}
	req := `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"send","arguments":{"to":"gh:thakku","path":` + jsonString(path) + `,"as_text":true}}}` + "\n"
	r := cliRun{home: sender, stdin: req, host: h}.run(t, "mcp")
	i := strings.Index(r.stdout, message.Prefix)
	if r.code != 0 || i < 0 {
		t.Fatalf("%+v", r)
	}
	msg := r.stdout[i:]
	msg = msg[:strings.IndexAny(msg, `"\`)]
	if r := runCLI(t, home, "", "receive", msg); r.code != 0 || r.stdout != "tok\n" {
		t.Fatalf("receive: %+v", r)
	}
}

func jsonString(s string) string {
	return `"` + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), `"`, `\"`) + `"`
}
