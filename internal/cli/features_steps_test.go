package cli

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/cucumber/godog"

	"github.com/openchack/cred-share/v2/internal/keyring"
	"github.com/openchack/cred-share/v2/internal/message"
)

// person is one side of the exchange, on their own "computer": a home
// directory for their key and a working directory they run cred-share in.
type person struct {
	home, dir string
	broken    bool // stdout fails every write
	piped     bool // stdout is a pipe to a program, as an AI agent reads it

	passphrase  string // their SSH key's; set, they run cred-share at a terminal
	hiddenReads int    // how many times cred-share read input without echo
}

type stepResult struct {
	code           int
	stdout, stderr string
}

// world is one scenario's state. InitializeScenario makes a new one per
// scenario, in a new temporary directory, so scenarios share nothing.
type world struct {
	root                      string
	receiver, sender, someone *person

	key                 string // the receiver's public key, as the sender got it
	otherKey            string // someone else's public key
	receiverFingerprint string // as the receiver was shown it
	msg                 string // the message, as it travels through the chat
	keys                []string
	before              map[string]bool // files under root before the receiver opened a message

	last stepResult

	receiverIdentity []byte              // the everyday key file, before a one-time key was made
	mcp              map[int]mcpResponse // cred-share mcp's responses, by request id

	inst installed // cred-share as installed, for the update scenarios
	rel  *releases

	host   *keyHost // GitHub, GitLab and other servers of SSH keys
	sshPub string   // the receiver's SSH public key, as published
	cfg    cfg      // the sender's config file, as a scenario sets it

	upd   *updater         // an update check, for scenarios that need one due
	check *completionCheck // counts that check's requests
}

var fingerprintRE = regexp.MustCompile(`Fingerprint: ([0-9a-f]{4}(?:-[0-9a-f]{4}){3})`)

func (w *world) newPerson(name string) (*person, error) {
	p := &person{home: filepath.Join(w.root, name, "home"), dir: filepath.Join(w.root, name, "work")}
	for _, d := range []string{p.home, p.dir} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return nil, err
		}
	}
	return p, nil
}

// run runs cred-share as p, in p's working directory, with stdin piped.
// Scenarios run one at a time, so changing the process's directory is safe.
func (w *world) run(p *person, stdin string, args ...string) stepResult {
	var out, errOut bytes.Buffer
	a := &app{home: p.home, in: strings.NewReader(stdin), out: &out, errOut: &errOut}
	if p.broken {
		a.out = brokenWriter{}
	}
	a.outToProgram = p.piped
	a.keysClient = w.host.client()
	a.upd = w.upd
	if p.passphrase != "" {
		a.tty = true
		a.readHidden = func() ([]byte, error) {
			p.hiddenReads++
			return []byte(p.passphrase), nil
		}
	}
	old, err := os.Getwd()
	if err == nil && os.Chdir(p.dir) == nil {
		defer func() { _ = os.Chdir(old) }()
	}
	w.last = stepResult{code: a.run(args), stdout: out.String(), stderr: errOut.String()}
	return w.last
}

func (w *world) ok() error {
	if w.last.code != 0 {
		return fmt.Errorf("the command failed (exit %d): %s", w.last.code, w.last.stderr)
	}
	return nil
}

// --- people and keys -------------------------------------------------------

func (w *world) aReceiverAndASender() (err error) {
	if w.receiver, err = w.newPerson("receiver"); err != nil {
		return err
	}
	w.sender, err = w.newPerson("sender")
	return err
}

func (w *world) aNewReceiver() (err error) {
	w.receiver, err = w.newPerson("receiver")
	return err
}

func (w *world) receiverAsksForKey() error {
	r := w.run(w.receiver, "", "receive")
	if err := w.ok(); err != nil {
		return err
	}
	w.keys = append(w.keys, strings.TrimSpace(r.stdout))
	if m := fingerprintRE.FindStringSubmatch(r.stderr); m != nil {
		w.receiverFingerprint = m[1]
	}
	return nil
}

func (w *world) receiverSharesKey() error {
	if err := w.receiverAsksForKey(); err != nil {
		return err
	}
	w.key = w.keys[len(w.keys)-1]
	return nil
}

func (w *world) keyPrinted(prefix string) error {
	out := w.last.stdout
	key := strings.TrimSuffix(out, "\n")
	if !strings.HasPrefix(key, prefix) || strings.ContainsAny(key, "\n ") {
		return fmt.Errorf("stdout should be just the public key, got %q", out)
	}
	return nil
}

func (w *world) toldGenerated() error {
	if !strings.Contains(w.last.stderr, "generated") {
		return fmt.Errorf("the receiver wasn't told a key pair was generated: %s", w.last.stderr)
	}
	return nil
}

func ownerOnly(path string) error {
	if runtime.GOOS == "windows" {
		return nil // no Unix permission bits to check
	}
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.Mode().Perm()&0o077 != 0 {
		return fmt.Errorf("%s has mode %v; others can read it", filepath.Base(path), info.Mode().Perm())
	}
	return nil
}

func (w *world) privateKeyOwnerOnly() error { return ownerOnly(keyring.IdentityPath(w.receiver.home)) }

func (w *world) keysSame() error {
	if len(w.keys) != 2 || w.keys[0] != w.keys[1] {
		return fmt.Errorf("expected the same key twice, got %q", w.keys)
	}
	return nil
}

// --- sending ---------------------------------------------------------------

func (w *world) sendSecret(secret string) error {
	r := w.run(w.sender, w.key+"\n"+secret, "send")
	if r.code == 0 {
		w.msg = strings.TrimSpace(r.stdout)
	}
	return nil // a failure is checked by a later step
}

func (w *world) sendSecretDoc(doc *godog.DocString) error { return w.sendSecret(doc.Content) }

func (w *world) senderHasFile(name, content string) error {
	return os.WriteFile(filepath.Join(w.sender.dir, name), []byte(content), 0o600)
}

func (w *world) senderHasFileDoc(name string, doc *godog.DocString) error {
	return w.senderHasFile(name, doc.Content)
}

func (w *world) sendFile(name string) error {
	r := w.run(w.sender, w.key+"\n", "send", "-file", name)
	if err := w.ok(); err != nil {
		return err
	}
	w.msg = strings.TrimSpace(r.stdout)
	return nil
}

// messageNamesFile builds the message a sender who doesn't use cred-share
// could make, with any file name in it.
func (w *world) messageNamesFile(name string) error {
	msg, err := message.Seal(w.key, message.Payload{Type: message.TypeFile, Name: name, Data: []byte("x")})
	if err != nil {
		return err
	}
	w.msg = msg
	w.before, err = filesUnder(w.root)
	return err
}

func (w *world) messageStartsWith(prefix string) error {
	if err := w.ok(); err != nil {
		return err
	}
	if !strings.HasPrefix(w.msg, prefix) {
		return fmt.Errorf("message %q doesn't start with %q", w.msg, prefix)
	}
	return nil
}

func (w *world) messageLacks(s string) error {
	if strings.Contains(w.msg, s) {
		return fmt.Errorf("the message contains %q in the clear", s)
	}
	return nil
}

func (w *world) receiverAsksForKeyWithFingerprint() error {
	r := w.run(w.receiver, "", "receive", "--fingerprint")
	if err := w.ok(); err != nil {
		return err
	}
	m := fingerprintRE.FindStringSubmatch(r.stderr)
	if m == nil {
		return fmt.Errorf("no fingerprint shown: %s", r.stderr)
	}
	w.receiverFingerprint = m[1]
	return nil
}

func (w *world) sendSecretWithFingerprint(secret string) error {
	r := w.run(w.sender, w.key+"\n"+secret, "send", "--fingerprint")
	if r.code == 0 {
		w.msg = strings.TrimSpace(r.stdout)
	}
	return nil
}

func (w *world) noFingerprintShown() error {
	if err := w.ok(); err != nil {
		return err
	}
	if w.receiverFingerprint != "" || fpOnly.MatchString(w.last.stderr) {
		return fmt.Errorf("a fingerprint was shown (receiver %q, sender %q)", w.receiverFingerprint, w.last.stderr)
	}
	return nil
}

var fpOnly = regexp.MustCompile(`[0-9a-f]{4}(?:-[0-9a-f]{4}){3}`)

func (w *world) senderShownFingerprint() error {
	if w.receiverFingerprint == "" {
		return fmt.Errorf("the receiver was shown no fingerprint")
	}
	if !strings.Contains(w.last.stderr, w.receiverFingerprint) {
		return fmt.Errorf("the sender wasn't shown the receiver's fingerprint %s: %s", w.receiverFingerprint, w.last.stderr)
	}
	return nil
}

// --- saved contacts ------------------------------------------------------

// sendAs sends secret as the sender with the given send flags, keeping the
// message when it works; a failure is checked by a later step.
func (w *world) sendAs(stdin string, args ...string) {
	r := w.run(w.sender, stdin, append([]string{"send"}, args...)...)
	if r.code == 0 {
		w.msg = strings.TrimSpace(r.stdout)
	}
}

func (w *world) sendSecretSaving(secret, name string) error {
	w.sendAs(secret, "-to", w.key, "-save", name)
	return nil
}

func (w *world) senderSaved(name string) error {
	w.sendAs("first", "-to", w.key, "-save", name)
	return w.ok()
}

func (w *world) toldSaved(name string) error {
	if err := w.ok(); err != nil {
		return err
	}
	if !strings.Contains(w.last.stderr, "Saved") || !strings.Contains(w.last.stderr, name) {
		return fmt.Errorf("the sender wasn't told the key was saved as %q: %s", name, w.last.stderr)
	}
	return nil
}

func (w *world) sendSecretTo(secret, name string) error {
	w.sendAs(secret, "-to", name)
	return nil
}

func (w *world) sendSecretTyping(secret, name string) error {
	w.sendAs(name + "\n" + secret)
	return nil
}

func (w *world) someoneHasKey() (err error) {
	if w.someone, err = w.newPerson("someone"); err != nil {
		return err
	}
	r := w.run(w.someone, "", "receive")
	if err := w.ok(); err != nil {
		return err
	}
	w.otherKey = strings.TrimSpace(r.stdout)
	return nil
}

func (w *world) sendToSomeoneSaving(secret, name string) error {
	w.sendAs(secret, "-to", w.otherKey, "-save", name)
	return nil
}

func (w *world) senderSeesContact(name string) error {
	if err := w.ok(); err != nil {
		return err
	}
	for _, line := range strings.Split(w.last.stdout, "\n") {
		if strings.Contains(line, name) && strings.Contains(line, keyring.Fingerprint(w.key)) {
			return nil
		}
	}
	return fmt.Errorf("no line lists %q with fingerprint %s: %q", name, keyring.Fingerprint(w.key), w.last.stdout)
}

func (w *world) contactsOwnerOnly() error {
	return ownerOnly(filepath.Join(w.sender.home, keyring.DirName, "contacts"))
}

// --- in the chat -----------------------------------------------------------

func (w *world) chatWraps(n int) error {
	var b strings.Builder
	for i, r := range w.msg {
		if i > 0 && i%n == 0 {
			b.WriteString("\n")
		}
		b.WriteRune(r)
	}
	w.msg = b.String()
	return nil
}

func (w *world) oneCharChanged() error {
	i := len(message.Prefix) + (len(w.msg)-len(message.Prefix))/2
	c := byte('A')
	if w.msg[i] == 'A' {
		c = 'B'
	}
	w.msg = w.msg[:i] + string(c) + w.msg[i+1:]
	return nil
}

// --- receiving -------------------------------------------------------------

func (w *world) receiverOpens() error {
	w.run(w.receiver, w.msg, "receive")
	return nil
}

func (w *world) receiverOpensText(msg string) error {
	w.msg = msg
	return w.receiverOpens()
}

func (w *world) receiverOpensSavingAs(name string) error {
	w.run(w.receiver, w.msg, "receive", "-o", name)
	return nil
}

func (w *world) someoneElseOpens() (err error) {
	if w.someone, err = w.newPerson("someone"); err != nil {
		return err
	}
	w.run(w.someone, w.msg, "receive")
	return nil
}

func (w *world) receiverSees(secret string) error {
	if err := w.ok(); err != nil {
		return err
	}
	if got := strings.TrimSuffix(w.last.stdout, "\n"); got != secret {
		return fmt.Errorf("the receiver sees %q, want %q", got, secret)
	}
	return nil
}

func (w *world) receiverSeesDoc(doc *godog.DocString) error { return w.receiverSees(doc.Content) }

func (w *world) receiverOutputPiped() error { w.receiver.piped = true; return nil }

func (w *world) receiverOpensPrinting() error {
	w.run(w.receiver, w.msg, "receive", "--print")
	return nil
}

func (w *world) receiverTold(s string) error {
	if !strings.Contains(w.last.stderr, s) {
		return fmt.Errorf("the receiver isn't told %q: %s", s, w.last.stderr)
	}
	return nil
}

func (w *world) theyDoNotSee(s string) error {
	if strings.Contains(w.last.stdout+w.last.stderr, s) {
		return fmt.Errorf("they can see %q", s)
	}
	return nil
}

func (w *world) receiverHasFile(name string) error {
	if err := w.ok(); err != nil {
		return err
	}
	_, err := os.Stat(filepath.Join(w.receiver.dir, name))
	return err
}

func (w *world) receiverHasFileContaining(name, want string) error {
	if err := w.receiverHasFile(name); err != nil {
		return err
	}
	return w.receiverFileContains(name, want)
}

func (w *world) receiverHasFileDoc(name string, doc *godog.DocString) error {
	return w.receiverHasFileContaining(name, doc.Content)
}

func (w *world) receiverFileContains(name, want string) error {
	got, err := os.ReadFile(filepath.Join(w.receiver.dir, name))
	if err != nil {
		return err
	}
	if string(got) != want {
		return fmt.Errorf("%s contains %q, want %q", name, got, want)
	}
	return nil
}

func (w *world) receiverAlreadyHas(name, content string) error {
	return os.WriteFile(filepath.Join(w.receiver.dir, name), []byte(content), 0o600)
}

func (w *world) onlyReceiverReads(name string) error {
	return ownerOnly(filepath.Join(w.receiver.dir, name))
}

func filesUnder(root string) (map[string]bool, error) {
	files := map[string]bool{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files[path] = true
		}
		return err
	})
	return files, err
}

func (w *world) nothingOutside() error {
	after, err := filesUnder(w.root)
	if err != nil {
		return err
	}
	for path := range after {
		if !w.before[path] && filepath.Dir(path) != w.receiver.dir {
			return fmt.Errorf("a file was written outside the receiver's folder: %s", path)
		}
	}
	return nil
}

// --- commands and failures -------------------------------------------------

func (w *world) outputBroken(who string) error {
	w.personNamed(who).broken = true
	return nil
}

func (w *world) personNamed(who string) *person {
	if who == "sender" {
		return w.sender
	}
	return w.receiver
}

// runs maps the commands in the feature files to cred-share invocations.
func (w *world) runs(who, command string) error {
	p := w.personNamed(who)
	switch command {
	case "receive the message":
		w.run(p, w.msg, "receive")
	case "send the secret hunter2":
		w.run(p, w.key+"\nhunter2", "send")
	default:
		w.run(p, "", w.commandWords(command)...)
	}
	return nil
}

func (w *world) failsWith(s string) error {
	if w.last.code == 0 {
		return fmt.Errorf("it succeeded, but should have failed with %q", s)
	}
	if !strings.Contains(w.last.stderr, s) {
		return fmt.Errorf("it failed, but stderr doesn't say %q: %s", s, w.last.stderr)
	}
	return nil
}

// InitializeScenario wires the steps in features/*.feature to the world.
func InitializeScenario(sc *godog.ScenarioContext) {
	w := &world{}
	sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
		*w = world{}
		root, err := os.MkdirTemp("", "cred-share-bdd-")
		w.root = root
		w.host = &keyHost{}
		return ctx, err
	})
	sc.After(func(ctx context.Context, _ *godog.Scenario, err error) (context.Context, error) {
		if w.rel != nil {
			w.rel.srv.Close()
		}
		w.host.close()
		_ = os.RemoveAll(w.root)
		return ctx, err
	})

	// People and keys.
	sc.Step(`^a receiver and a sender on different computers$`, w.aReceiverAndASender)
	sc.Step(`^a receiver who has never used cred-share$`, w.aNewReceiver)
	sc.Step(`^the receiver has shared their public key with the sender$`, w.receiverSharesKey)
	sc.Step(`^the receiver asks for their public key(?: again)?$`, w.receiverAsksForKey)
	sc.Step(`^a public key starting with "([^"]*)" is printed, and nothing else$`, w.keyPrinted)
	sc.Step(`^the receiver is told it was generated$`, w.toldGenerated)
	sc.Step(`^the receiver's private key is readable only by them$`, w.privateKeyOwnerOnly)
	sc.Step(`^both public keys are the same$`, w.keysSame)

	// Sending.
	sc.Step(`^the sender sends the secret "([^"]*)"$`, w.sendSecret)
	sc.Step(`^the sender sends the secret:$`, w.sendSecretDoc)
	sc.Step(`^the sender has a file "([^"]*)" containing "([^"]*)"$`, w.senderHasFile)
	sc.Step(`^the sender has a file "([^"]*)" containing:$`, w.senderHasFileDoc)
	sc.Step(`^the sender sends the file "([^"]*)"$`, w.sendFile)
	sc.Step(`^a sender's message names the file "([^"]*)"$`, w.messageNamesFile)
	sc.Step(`^the sender gets a message that starts with "([^"]*)"$`, w.messageStartsWith)
	sc.Step(`^the message does not contain "([^"]*)"$`, w.messageLacks)
	sc.Step(`^the sender is shown the receiver's fingerprint$`, w.senderShownFingerprint)
	sc.Step(`^the receiver asks for their public key with --fingerprint$`, w.receiverAsksForKeyWithFingerprint)
	sc.Step(`^the sender sends the secret "([^"]*)" with --fingerprint$`, w.sendSecretWithFingerprint)
	sc.Step(`^neither side was shown a fingerprint$`, w.noFingerprintShown)

	// Saved contacts.
	sc.Step(`^the sender sends the secret "([^"]*)", saving the key as "([^"]*)"$`, w.sendSecretSaving)
	sc.Step(`^the sender saved the receiver's key as "([^"]*)"$`, w.senderSaved)
	sc.Step(`^the sender is told the key was saved as "([^"]*)"$`, w.toldSaved)
	sc.Step(`^the sender sends the secret "([^"]*)" to "([^"]*)"$`, w.sendSecretTo)
	sc.Step(`^the sender sends the secret "([^"]*)", typing "([^"]*)" for the key$`, w.sendSecretTyping)
	sc.Step(`^someone else has their own key$`, w.someoneHasKey)
	sc.Step(`^the sender sends the secret "([^"]*)" to someone else, saving the key as "([^"]*)"$`, w.sendToSomeoneSaving)
	sc.Step(`^the sender sees "([^"]*)" with the receiver's fingerprint$`, w.senderSeesContact)
	sc.Step(`^the sender's contacts are readable only by them$`, w.contactsOwnerOnly)

	// In the chat.
	sc.Step(`^the chat wraps the message every (\d+) characters$`, w.chatWraps)
	sc.Step(`^one character of the message is changed$`, w.oneCharChanged)

	// Receiving.
	sc.Step(`^the receiver opens the message$`, w.receiverOpens)
	sc.Step(`^the receiver opens the message "([^"]*)"$`, w.receiverOpensText)
	sc.Step(`^the receiver opens the message, saving it as "([^"]*)"$`, w.receiverOpensSavingAs)
	sc.Step(`^the receiver opens the message with --print$`, w.receiverOpensPrinting)
	sc.Step(`^the receiver's output goes to a program$`, w.receiverOutputPiped)
	sc.Step(`^the receiver is told "([^"]*)"$`, w.receiverTold)
	sc.Step(`^someone else with their own key opens the message$`, w.someoneElseOpens)
	sc.Step(`^the receiver sees the secret "([^"]*)"$`, w.receiverSees)
	sc.Step(`^the receiver sees the secret:$`, w.receiverSeesDoc)
	sc.Step(`^they do not see "([^"]*)"$`, w.theyDoNotSee)
	sc.Step(`^the receiver has a file "([^"]*)"$`, w.receiverHasFile)
	sc.Step(`^the receiver has a file "([^"]*)" containing "([^"]*)"$`, w.receiverHasFileContaining)
	sc.Step(`^the receiver has a file "([^"]*)" containing:$`, w.receiverHasFileDoc)
	sc.Step(`^the receiver already has a file "([^"]*)" containing "([^"]*)"$`, w.receiverAlreadyHas)
	sc.Step(`^the receiver's file "([^"]*)" still contains "([^"]*)"$`, w.receiverFileContains)
	sc.Step(`^only the receiver can read "([^"]*)"$`, w.onlyReceiverReads)
	sc.Step(`^nothing was written outside the receiver's folder$`, w.nothingOutside)

	// Commands and failures.
	sc.Step(`^the (receiver|sender)'s output can't be written$`, w.outputBroken)
	sc.Step(`^the (receiver|sender) runs "([^"]*)"$`, w.runs)
	sc.Step(`^it fails with "([^"]*)"$`, w.failsWith)

	initUpdateSteps(sc, w)
	initPQSteps(sc, w)
	initMCPSteps(sc, w)
	initTemplateSteps(sc, w)
	initRunSteps(sc, w)
	initOnceSteps(sc, w)
	initPublishedKeySteps(sc, w)
	initCompletionSteps(sc, w)
	initKubectlSteps(sc, w)
}
