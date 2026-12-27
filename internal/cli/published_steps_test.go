package cli

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/cucumber/godog"
	"golang.org/x/crypto/ssh"

	"github.com/openchack/cred-share/v2/internal/contact"
	"github.com/openchack/cred-share/v2/internal/keyring"
	"github.com/openchack/cred-share/v2/internal/message"
)

// keyHost stands in for GitHub, GitLab and any other server that publishes
// users' SSH keys at /USER.keys. cred-share's requests never reach the
// network: keysClient sends them all to an httptest server, whatever host
// they name, and keeps the URLs they asked for.
type keyHost struct {
	mu    sync.Mutex
	srv   *httptest.Server
	keys  map[string]string // user -> the body of /USER.keys
	asked []string          // URLs, as cred-share asked for them
}

func (h *keyHost) ServeHTTP(rw http.ResponseWriter, req *http.Request) {
	h.mu.Lock()
	defer h.mu.Unlock()
	user, ok := strings.CutSuffix(strings.TrimPrefix(req.URL.Path, "/"), ".keys")
	body, found := h.keys[user]
	if !ok || !found {
		http.NotFound(rw, req)
		return
	}
	_, _ = rw.Write([]byte(body))
}

func (h *keyHost) RoundTrip(req *http.Request) (*http.Response, error) {
	h.mu.Lock()
	h.asked = append(h.asked, req.URL.String())
	srv := h.srv
	h.mu.Unlock()
	if srv == nil {
		return nil, errors.New("no network in tests")
	}
	to, err := url.Parse(srv.URL)
	if err != nil {
		return nil, err
	}
	r := req.Clone(req.Context())
	r.URL.Scheme, r.URL.Host = to.Scheme, to.Host
	return srv.Client().Transport.RoundTrip(r)
}

func (h *keyHost) client() *http.Client { return &http.Client{Transport: h} }

func (h *keyHost) publish(user, body string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.srv == nil {
		h.srv = httptest.NewServer(h)
	}
	if h.keys == nil {
		h.keys = map[string]string{}
	}
	h.keys[user] = body
}

func (h *keyHost) urls() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.asked)
}

func (h *keyHost) forget() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.asked = nil
}

func (h *keyHost) close() {
	if h.srv != nil {
		h.srv.Close()
	}
}

// newSSHKey makes an ed25519 SSH key pair, the private key in OpenSSH's
// format (encrypted if passphrase isn't empty), the public key as a line
// of authorized_keys.
func newSSHKey(passphrase string) (private []byte, public string, err error) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, "", err
	}
	var block *pem.Block
	if passphrase == "" {
		block, err = ssh.MarshalPrivateKey(priv, "thakku@laptop")
	} else {
		block, err = ssh.MarshalPrivateKeyWithPassphrase(priv, "thakku@laptop", []byte(passphrase))
	}
	if err != nil {
		return nil, "", err
	}
	sp, err := ssh.NewPublicKey(pub)
	if err != nil {
		return nil, "", err
	}
	return pem.EncodeToMemory(block), strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sp))) + " thakku@laptop", nil
}

// fakeSKKey is a hardware (FIDO) key's public key line, made up at run time.
func fakeSKKey() (string, error) {
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	str := func(b []byte) []byte {
		n := len(b)
		return append([]byte{byte(n >> 24), byte(n >> 16), byte(n >> 8), byte(n)}, b...)
	}
	const typ = "sk-ssh-ed25519@openssh.com"
	wire := slices.Concat(str([]byte(typ)), str(pub), str([]byte("ssh:")))
	return typ + " " + base64.StdEncoding.EncodeToString(wire) + " yubikey", nil
}

const pkSecret = "correct-horse-battery-staple"

func (w *world) people() error {
	if w.receiver == nil {
		if err := w.aReceiverAndASender(); err != nil {
			return err
		}
	}
	return nil
}

func (w *world) writeSSHKey(passphrase string) error {
	if err := w.people(); err != nil {
		return err
	}
	priv, pub, err := newSSHKey(passphrase)
	if err != nil {
		return err
	}
	dir := filepath.Join(w.receiver.home, ".ssh")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "id_ed25519"), priv, 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(dir, "id_ed25519.pub"), []byte(pub+"\n"), 0o600); err != nil {
		return err
	}
	w.sshPub = pub
	w.receiver.passphrase = passphrase
	return nil
}

func (w *world) hasSSHKey() error { return w.writeSSHKey("") }

func (w *world) sshKeyPublished() error {
	w.host.publish("thakku", w.sshPub+"\n")
	return nil
}

func (w *world) sshKeyHasPassphrase() error {
	if err := w.writeSSHKey("open sesame"); err != nil {
		return err
	}
	return w.sshKeyPublished()
}

func (w *world) keysChanged() error {
	if err := w.writeSSHKey(""); err != nil {
		return err
	}
	return w.sshKeyPublished()
}

func (w *world) makkuSendsTo(target, secret string) error {
	if err := w.people(); err != nil {
		return err
	}
	w.sendAs(secret, "-to", target)
	return nil
}

func (w *world) makkuSent(target string) error {
	if err := w.makkuSendsTo(target, pkSecret); err != nil {
		return err
	}
	return w.ok()
}

// makkuRuns runs a cred-share command as Makku, the sender, with the
// secret on stdin for a send.
func (w *world) makkuRuns(command string) error {
	if err := w.people(); err != nil {
		return err
	}
	args := strings.Fields(command)
	if len(args) > 0 && args[0] == "send" {
		w.sendAs(pkSecret, args[1:]...)
		return nil
	}
	w.run(w.sender, "", args...)
	return nil
}

func (w *world) makkuGetsMessage() error {
	if err := w.ok(); err != nil {
		return err
	}
	if !strings.HasPrefix(w.msg, message.Prefix) {
		return fmt.Errorf("no cs1. message: %q", w.last.stdout)
	}
	return nil
}

func (w *world) readKeysFrom(u string) error {
	if got := w.host.urls(); !slices.Contains(got, u) {
		return fmt.Errorf("cred-share read %q, not %q (stderr: %s)", got, u, w.last.stderr)
	}
	return nil
}

func (w *world) thakkuReceives() error {
	w.run(w.receiver, "", "receive", w.msg)
	return nil
}

func (w *world) thakkuSeesSecret() error { return w.receiverSees(pkSecret) }

func (w *world) askedPassphraseHidden() error {
	if err := w.ok(); err != nil {
		return err
	}
	if w.receiver.hiddenReads == 0 {
		return errors.New("the passphrase wasn't read without echo")
	}
	if !strings.Contains(w.last.stderr, "assphrase") {
		return fmt.Errorf("no passphrase prompt: %s", w.last.stderr)
	}
	return w.theyDoNotSee(w.receiver.passphrase)
}

func canonicalSSH(line string) (string, error) {
	_, key, err := keyring.ParseRecipient(sshKeyArg(line))
	return key, err
}

// sshKeyArg turns an authorized_keys line into cred-share's one-word form.
func sshKeyArg(line string) string {
	f := strings.Fields(line)
	if len(f) < 2 {
		return line
	}
	return f[0] + ":" + f[1]
}

func (w *world) savedAsContact(name string) error {
	if err := w.ok(); err != nil {
		return err
	}
	cs, err := contact.Load(w.sender.home)
	if err != nil {
		return err
	}
	c, ok := contact.Find(cs, name)
	if !ok {
		return fmt.Errorf("no contact %q: %v", name, cs)
	}
	want, err := canonicalSSH(w.sshPub)
	if err != nil {
		return err
	}
	if !slices.Equal(c.Keys, []string{want}) {
		return fmt.Errorf("contact %q has keys %q, want %q", name, c.Keys, want)
	}
	return nil
}

func (w *world) nextTimeNoNetwork(target string) error {
	w.host.forget()
	w.sendAs(pkSecret, "-to", target)
	if err := w.makkuGetsMessage(); err != nil {
		return err
	}
	if got := w.host.urls(); len(got) != 0 {
		return fmt.Errorf("the network was used: %q", got)
	}
	if err := w.thakkuReceives(); err != nil {
		return err
	}
	return w.thakkuSeesSecret()
}

func (w *world) savedGitHubKeys(name string) error {
	w.sendAs("first", "-to", "gh:thakku", "-save", name)
	return w.ok()
}

func (w *world) warnedChanged() error {
	if !strings.Contains(w.last.stderr, "changed") {
		return fmt.Errorf("no warning that the keys changed: %s", w.last.stderr)
	}
	return nil
}

func (w *world) noMessageUnlessConfirmed() error {
	if w.last.code == 0 || strings.Contains(w.last.stdout, message.Prefix) {
		return fmt.Errorf("a message was made without confirming: %q", w.last.stdout)
	}
	if !strings.Contains(w.last.stderr, "--accept-new-keys") {
		return fmt.Errorf("not told how to confirm: %s", w.last.stderr)
	}
	// Confirmed, it encrypts to the new keys, and the receiver opens it.
	w.sendAs(pkSecret, "-to", "gh:thakku", "--accept-new-keys")
	if err := w.makkuGetsMessage(); err != nil {
		return err
	}
	if err := w.thakkuReceives(); err != nil {
		return err
	}
	if err := w.thakkuSeesSecret(); err != nil {
		return err
	}
	// And the new keys are now the ones remembered.
	w.sendAs(pkSecret, "-to", "gh:thakku")
	return w.makkuGetsMessage()
}

func (w *world) onlyHardwareKeys() error {
	k, err := fakeSKKey()
	if err != nil {
		return err
	}
	w.host.publish("thakku", k+"\n")
	return nil
}

func (w *world) toldNoUsableKeys() error {
	if err := w.failsWith("none of"); err != nil {
		return err
	}
	return w.failsWith("cred-share public key")
}

func (w *world) clearErrorNoMessage() error {
	if w.last.code == 0 || w.last.stdout != "" {
		return fmt.Errorf("code %d, stdout %q: want a failure and no message", w.last.code, w.last.stdout)
	}
	if !strings.Contains(w.last.stderr, "no-such-user") || !strings.Contains(w.last.stderr, "404") {
		return fmt.Errorf("the error doesn't name the user and what went wrong: %s", w.last.stderr)
	}
	return nil
}

func initPublishedKeySteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^Thakku has an ed25519 SSH key in ~/\.ssh$`, w.hasSSHKey)
	sc.Step(`^its public key is published as Thakku's keys on the code host$`, w.sshKeyPublished)
	sc.Step(`^Makku runs "cred-share send -to ([^"]*)" with the secret "([^"]*)"$`, w.makkuSendsTo)
	sc.Step(`^Makku runs "cred-share ([^"]*)"$`, w.makkuRuns)
	sc.Step(`^Makku gets a cs1\. message$`, w.makkuGetsMessage)
	sc.Step(`^cred-share read the keys from "([^"]*)"$`, w.readKeysFrom)
	sc.Step(`^Makku sent a message to "([^"]*)"$`, w.makkuSent)
	sc.Step(`^Thakku runs "cred-share receive" with that message$`, w.thakkuReceives)
	sc.Step(`^Thakku sees "([^"]*)"$`, w.receiverSees)
	sc.Step(`^Thakku sees the secret$`, w.thakkuSeesSecret)
	sc.Step(`^Thakku's SSH key has a passphrase$`, w.sshKeyHasPassphrase)
	sc.Step(`^cred-share asks for the passphrase without echoing it$`, w.askedPassphraseHidden)
	sc.Step(`^Thakku's published keys are saved as the contact "([^"]*)"$`, w.savedAsContact)
	sc.Step(`^next time "cred-share send -to ([^"]*)" needs no network$`, w.nextTimeNoNetwork)
	sc.Step(`^Makku saved Thakku's GitHub keys as "([^"]*)"$`, w.savedGitHubKeys)
	sc.Step(`^Thakku's keys on GitHub changed since$`, w.keysChanged)
	sc.Step(`^Makku is warned that Thakku's published keys changed$`, w.warnedChanged)
	sc.Step(`^no message is made unless Makku confirms$`, w.noMessageUnlessConfirmed)
	sc.Step(`^the user's published keys are only hardware keys \(sk-ssh-ed25519\)$`, w.onlyHardwareKeys)
	sc.Step(`^Makku is told none of the keys can be used and to ask for a cred-share public key instead$`, w.toldNoUsableKeys)
	sc.Step(`^Makku sees a clear error and no message is made$`, w.clearErrorNoMessage)
	initConfigSteps(sc, w)
}
