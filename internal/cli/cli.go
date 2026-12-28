package cli

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/openchack/cred-share/v2/internal/contact"
	"github.com/openchack/cred-share/v2/internal/keyring"
	"github.com/openchack/cred-share/v2/internal/message"
	"github.com/openchack/cred-share/v2/internal/safefile"
)

// app is the CLI. Data the user may pipe onward (a public key, a message, a
// decrypted secret) goes to out; prompts and status go to errOut.
type app struct {
	home   string
	in     io.Reader
	out    io.Writer
	errOut io.Writer
	// tty reports whether in is an interactive terminal. When it is not,
	// secrets and messages are read from in as a whole, for piping.
	tty bool
	// readHidden reads one line from the terminal without echoing it.
	readHidden func() ([]byte, error)
	// readTerm, if set, reads one line from the terminal, shown or not,
	// however long it is (see termLines). Without it, lines are read from in.
	readTerm func(show bool) (string, error)
	// outToProgram reports whether out is a pipe or socket, as when an AI
	// agent runs cred-share and reads its output. A received text secret
	// is then not printed unless --print asks for it.
	outToProgram bool
	// upd finds and installs new versions; nil means it never looks.
	upd *updater
	// keysClient reads SSH keys from key stores such as GitHub; nil means
	// a plain client. Tests point it at a stand-in for the network.
	keysClient *http.Client

	br *bufio.Reader
}

// emit writes to out what the command exists to produce (a key, a message,
// a secret). If that fails, the command fails: exiting 0 with nothing
// printed would lose it silently.
func (a *app) emit(data []byte) int {
	if _, err := a.out.Write(data); err != nil {
		return a.fail("writing output: %v", err)
	}
	return 0
}

func (a *app) emitLine(s string) int { return a.emit([]byte(s + "\n")) }

func (a *app) reader() *bufio.Reader {
	if a.br == nil {
		a.br = bufio.NewReader(a.in)
	}
	return a.br
}

// readLine prompts on errOut and reads one line, without its line ending.
func (a *app) readLine(prompt string) (string, error) {
	fmt.Fprint(a.errOut, prompt)
	if a.tty && a.readTerm != nil {
		return a.readTerm(true)
	}
	line, err := a.reader().ReadString('\n')
	if err != nil && (!errors.Is(err, io.EOF) || line == "") {
		if !a.tty {
			fmt.Fprintln(a.errOut)
		}
		return "", err
	}
	if !a.tty {
		fmt.Fprintln(a.errOut)
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func (a *app) readAll() ([]byte, error) { return io.ReadAll(a.reader()) }

func (a *app) fail(format string, args ...any) int {
	fmt.Fprintf(a.errOut, "Error: "+format+"\n", args...)
	return 1
}

// run runs the command in args. Once a week, while it runs, it also looks
// for a newer release, and says so after: never holding the command up
// for more than a moment, nor failing it.
func (a *app) run(args []string) int {
	var notice chan string
	if len(args) > 0 && !noUpdateCheck[args[0]] && a.upd.due(a.home) {
		notice = make(chan string, 1)
		go func() { notice <- a.upd.check(a.home) }()
	}
	code := a.dispatch(args)
	if notice != nil {
		select {
		case msg := <-notice:
			if msg != "" {
				fmt.Fprintf(a.errOut, "\n%s\n", msg)
			}
		case <-time.After(checkWait):
		}
	}
	return code
}

// noUpdateCheck are the commands that never look for a new release: update
// itself, and completion, which runs on every Tab press.
var noUpdateCheck = map[string]bool{"update": true, completeCommand: true, "completion": true}

func (a *app) dispatch(args []string) int {
	if len(args) == 0 {
		a.help()
		return 0
	}
	switch args[0] {
	case "help", "-h", "--help":
		a.help()
		return 0
	case "version", "--version":
		return a.emitLine(version)
	case "keygen":
		return a.keygen(args[1:])
	case "receive":
		return a.receive(args[1:])
	case "send":
		return a.send(args[1:])
	case "contacts":
		return a.contacts(args[1:])
	case "config":
		return a.config(args[1:])
	case "templates":
		return a.templates(args[1:])
	case "run":
		return a.runCommand(args[1:])
	case "mcp":
		return a.mcp(args[1:])
	case "update":
		return a.update(args[1:])
	case "completion":
		return a.completion(args[1:])
	case completeCommand:
		return a.complete(args[1:])
	default:
		fmt.Fprintf(a.errOut, "Unknown command: %s\n\n", args[0])
		a.helpTo(a.errOut)
		return 2
	}
}

const errPQAndClassic = "--pq and --classic ask for different keys: choose one (keys are post-quantum by default)"

func (a *app) keygen(args []string) int {
	fs := a.flags("keygen")
	force, pq, classic, showFP := keygenFlags(fs)
	if code, ok := a.parseFlags(fs, args); !ok {
		return code
	}
	if *pq && *classic {
		return a.fail(errPQAndClassic)
	}

	id, err := keyring.Generate(a.home, *force, !*classic)
	if errors.Is(err, keyring.ErrExists) {
		return a.fail("a key pair already exists in %s. Use --force to replace it; messages sent to the old key can then no longer be read.", keyring.Dir(a.home))
	}
	if err != nil {
		return a.fail("generating key pair: %v", err)
	}
	key := id.Public
	fmt.Fprintf(a.errOut, "Key pair generated in %s\n", keyring.Dir(a.home))
	if *showFP {
		fmt.Fprintf(a.errOut, "Fingerprint: %s\n", keyring.Fingerprint(key))
	}
	return a.emitLine(key)
}

func (a *app) receive(args []string) int {
	fs := a.flags("receive")
	f := receiveFlags(fs)
	output, printIt, once, showFP := f.output, f.printIt, f.once, f.showFP
	if code, ok := a.parseFlags(fs, args); !ok {
		return code
	}
	if *f.pq && *f.classic {
		return a.fail(errPQAndClassic)
	}
	if *once {
		return a.receiveOnce(fs.Args(), !*f.classic, *showFP)
	}
	if *f.classic {
		return a.fail("--classic is for a one-time key, with --once. For a classic everyday key, run: cred-share keygen --classic --force")
	}
	if *f.pq {
		return a.fail("--pq is for a one-time key, with --once, and keys are post-quantum by default now. To replace a classic everyday key, run: cred-share keygen --force")
	}

	id, created, err := keyring.LoadOrGenerate(a.home)
	if err != nil {
		return a.fail("%v", err)
	}
	if created {
		fmt.Fprintf(a.errOut, "No key pair found; generated one in %s\n", keyring.Dir(a.home))
	}

	// Whitespace inside a message is ignored, so a message split across
	// arguments by the shell still works.
	msg := strings.Join(fs.Args(), "")

	// Piped in, a message is opened straight away, so stdout carries only
	// the secret (`pbpaste | cred-share receive > secret.txt`). With nothing
	// piped in, the public key is shown as usual.
	if msg == "" && !a.tty {
		b, err := a.readAll()
		if err != nil && !errors.Is(err, io.EOF) {
			return a.fail("reading message: %v", err)
		}
		msg = strings.TrimSpace(string(b))
		if msg == "" {
			key := id.Public
			fmt.Fprintln(a.errOut, "Your public key (send it to the sender):")
			if code := a.emitLine(key); code != 0 {
				return code
			}
			a.fingerprint(*showFP, key)
			return 0
		}
	}

	if msg == "" {
		key := id.Public
		fmt.Fprintln(a.errOut, "Your public key (send it to the sender):")
		if code := a.emitLine(key); code != 0 {
			return code
		}
		a.fingerprint(*showFP, key)
		fmt.Fprintln(a.errOut)

		msg, err = a.readLine("Paste the message from the sender, or press Enter to quit: ")
		if err != nil && !errors.Is(err, io.EOF) {
			return a.fail("reading message: %v", err)
		}
		if strings.TrimSpace(msg) == "" {
			return 0
		}
	}

	return a.received(id, msg, *output, *printIt)
}

// received opens msg and prints or saves what's in it.
func (a *app) received(id *keyring.Identity, msg, output string, printIt bool) int {
	p, used, err := a.open(id, msg)
	if err != nil {
		return a.fail("%v", err)
	}
	code := a.deliver(p, output, printIt)
	if code == 0 {
		if err := used(); err != nil {
			return a.fail("%v", err)
		}
	}
	return code
}

// deliver prints or saves what a message held.
func (a *app) deliver(p message.Payload, output string, printIt bool) int {
	switch p.Type {
	case message.TypeText:
		if output != "" {
			return a.saveText(p.Data, output)
		}
		if a.outToProgram && !printIt {
			return a.fail("the secret was not printed, because output goes to a program, not a terminal, and whatever reads it (an AI agent, a log) would see it. Save it to a file with -o PATH, or print it anyway with --print.")
		}
		if a.tty {
			fmt.Fprintln(a.errOut, "Decrypted secret:")
		}
		out := p.Data
		if !bytes.HasSuffix(out, []byte("\n")) {
			out = append(out, '\n')
		}
		return a.emit(out)
	default: // message.TypeFile
		return a.saveFile(p, output)
	}
}

// saveText saves a received text secret to dest, readable only by the
// receiver, and says where it went without showing it.
// receiveOnce prints a new one-time public key and, at a terminal, waits
// for the message to it. Otherwise, or if the receiver quits, the key is
// kept for cred-share receive MESSAGE, for up to 7 days.
func (a *app) receiveOnce(rest []string, pq, showFP bool) int {
	if len(rest) > 0 {
		return a.fail("--once makes a new key, so there's no message for it yet. Open a message to a one-time key with: cred-share receive MESSAGE")
	}
	id, err := newOnceKey(a.home, pq)
	if err != nil {
		return a.fail("making a one-time key: %v", err)
	}
	key := id.Public
	fmt.Fprintln(a.errOut, "Your one-time public key (send it to the sender; it opens one message):")
	if code := a.emitLine(key); code != 0 {
		return code
	}
	a.fingerprint(showFP, key)
	later := "The one-time key is kept until it opens a message (cred-share receive MESSAGE), for up to 7 days."
	if !a.tty {
		fmt.Fprintln(a.errOut, later)
		return 0
	}
	fmt.Fprintln(a.errOut)
	msg, err := a.readLine("Paste the message from the sender, or press Enter to quit: ")
	if err != nil && !errors.Is(err, io.EOF) {
		return a.fail("reading message: %v", err)
	}
	if strings.TrimSpace(msg) == "" {
		fmt.Fprintln(a.errOut, later)
		return 0
	}
	return a.received(nil, msg, "", false)
}

// fingerprint shows key's fingerprint when asked for with --fingerprint.
// It's for people who want to compare keys on a call; by default it's
// left out, to keep the output short.
func (a *app) fingerprint(show bool, key string) {
	if show {
		fmt.Fprintf(a.errOut, "Fingerprint: %s  (compare it with the sender's on a call, if it matters)\n", keyring.Fingerprint(key))
	}
}

func (a *app) saveText(data []byte, dest string) int {
	if err := safefile.Write(dest, data); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return a.fail("%s already exists; not overwriting it. Choose another name with -o.", dest)
		}
		return a.fail("saving the secret: %v", err)
	}
	fmt.Fprintf(a.errOut, "Secret saved to %s (%d bytes, readable only by you)\n", dest, len(data))
	return 0
}

func (a *app) saveFile(p message.Payload, dest string) int {
	if dest == "" {
		dest = safefile.Name(p.Name)
		if a.tty {
			answer, err := a.readLine(fmt.Sprintf("Save file as [%s]: ", dest))
			if err != nil && !errors.Is(err, io.EOF) {
				return a.fail("reading file name: %v", err)
			}
			if answer = strings.TrimSpace(answer); answer != "" {
				dest = answer
			}
		}
	}

	if err := safefile.Write(dest, p.Data); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return a.fail("%s already exists; not overwriting it. Choose another name with -o.", dest)
		}
		return a.fail("saving file: %v", err)
	}
	fmt.Fprintf(a.errOut, "File saved to %s (%d bytes, readable only by you)\n", dest, len(p.Data))
	return 0
}

func (a *app) send(args []string) int {
	fs := a.flags("send")
	f := sendFlags(fs)
	kind, file, to, save, acceptNew, showFP, tmplName := f.kind, f.file, f.to, f.save, f.acceptNew, f.showFP, f.template
	if code, ok := a.parseFlags(fs, args); !ok {
		return code
	}
	switch rest := fs.Args(); {
	case len(rest) > 1:
		return a.usageError(fmt.Sprintf("send takes one receiver, not %d: %s", len(rest), strings.Join(rest, " ")))
	case len(rest) == 1 && *to != "":
		return a.usageError("give the receiver once: as an argument or with --to")
	case len(rest) == 1:
		*to = rest[0]
	}
	var tmpl template
	if *tmplName != "" {
		var ok bool
		if tmpl, ok = findTemplate(*tmplName); !ok {
			return a.fail("unknown template %q. There are: %s", *tmplName, templateNames())
		}
		if *file != "" || *kind == message.TypeFile {
			return a.fail("--template sends text fields; it can't be used with --file")
		}
	}
	if *save != "" {
		if err := contact.ValidName(*save); err != nil {
			return a.fail("%v", err)
		}
	}

	switch {
	case *kind == "" && *file != "":
		*kind = message.TypeFile
	case *kind == "":
		*kind = message.TypeText
	case *kind != message.TypeText && *kind != message.TypeFile:
		return a.fail("--type must be text or file, not %q", *kind)
	}

	key := strings.TrimSpace(*to)
	if key == "" {
		line, err := a.readLine("Receiver's public key, or a saved name: ")
		if err != nil && !errors.Is(err, io.EOF) {
			return a.fail("reading public key: %v", err)
		}
		key = strings.TrimSpace(line)
		// A post-quantum key is long, and a chat may have wrapped it
		// across lines: read on until it's whole.
		for strings.HasPrefix(key, "age1pq1") && len(key) < keyring.PQKeyLen {
			more, err := a.readLine("")
			if strings.TrimSpace(more) == "" || (err != nil && !errors.Is(err, io.EOF)) {
				break
			}
			key += strings.TrimSpace(more)
		}
	}
	rcpt, err := a.resolveTo(key, *acceptNew)
	if err != nil {
		return a.fail("%v", err)
	}
	contacts, err := contact.Load(a.home)
	if err != nil {
		return a.fail("reading saved contacts: %v", err)
	}
	fp := contact.KeysFingerprint(rcpt.keys)
	if *save != "" {
		if c, ok := contact.Find(contacts, *save); ok && !contact.SameKeys(c.Keys, rcpt.keys) {
			return a.fail("%q is already saved with a different key (fingerprint %s; this key is %s). If their key really changed, remove it first: cred-share contacts rm %s", *save, c.Fingerprint(), fp, *save)
		}
	}
	if *showFP {
		switch {
		case rcpt.name != "":
			fmt.Fprintf(a.errOut, "Receiver key fingerprint: %s  (saved as %s)\n", fp, rcpt.name)
		case rcpt.source != "":
			fmt.Fprintf(a.errOut, "Receiver key fingerprint: %s  (the keys %s publishes)\n", fp, rcpt.source)
		default:
			fmt.Fprintf(a.errOut, "Receiver key fingerprint: %s  (it should match the one the receiver sees)\n", fp)
		}
	}

	p := message.Payload{Type: *kind}
	if *kind == message.TypeFile {
		path := *file
		if path == "" {
			line, err := a.readLine("File to send: ")
			if err != nil && !errors.Is(err, io.EOF) {
				return a.fail("reading file path: %v", err)
			}
			path = strings.TrimSpace(line)
		}
		if path == "" {
			return a.fail("a file path is required")
		}
		// The sender names a file of their own to send, so a path from the
		// user is the point here.
		data, err := os.ReadFile(path) // #nosec G304 -- the user's own file, by their choice
		if err != nil {
			return a.fail("reading file: %v", err)
		}
		p.Name, p.Data = filepath.Base(path), data
	} else if tmpl.Name != "" {
		var err error
		if p.Data, err = a.fillTemplate(tmpl); err != nil {
			return a.fail("%v", err)
		}
	} else {
		var err error
		if a.tty {
			fmt.Fprint(a.errOut, "Secret (input hidden): ")
			p.Data, err = a.readHidden()
		} else {
			p.Data, err = a.readAll()
		}
		if err != nil {
			return a.fail("reading secret: %v", err)
		}
		if len(bytes.TrimSpace(p.Data)) == 0 {
			return a.fail("the secret is empty")
		}
	}

	msg, err := message.SealTo(rcpt.keys, p)
	if err != nil {
		return a.fail("%v", err)
	}
	if rcpt.pin != nil {
		if err := rcpt.pin(); err != nil {
			fmt.Fprintf(a.errOut, "Couldn't remember %s's keys, to warn if they change: %v\n", rcpt.source, err)
		}
	}
	if *save != "" {
		if _, ok := contact.Find(contacts, *save); !ok {
			if err := contact.Save(a.home, append(contacts, contact.Contact{Name: *save, Keys: rcpt.keys})); err != nil {
				return a.fail("saving contact: %v", err)
			}
		}
		fmt.Fprintf(a.errOut, "Saved as %s. Next time: cred-share send %s\n", *save, *save)
	}
	fmt.Fprintln(a.errOut, "Send this message to the receiver:")
	return a.emitLine(msg)
}

// contacts lists saved contacts, adds one, or removes one.
func (a *app) contacts(args []string) int {
	fs := a.flags("contacts")
	force, acceptNew := contactsFlags(fs)
	if code, ok := a.parseFlags(fs, args); !ok {
		return code
	}
	args = fs.Args()
	cs, err := contact.Load(a.home)
	if err != nil {
		return a.fail("reading saved contacts: %v", err)
	}
	switch {
	case len(args) == 0 || len(args) == 1 && args[0] == "list":
		return a.listContacts(cs)
	case len(args) == 3 && args[0] == "add":
		return a.addContact(cs, args[1], args[2], *force, *acceptNew)
	case len(args) == 2 && args[0] == "rm":
		name := args[1]
		kept := make([]contact.Contact, 0, len(cs))
		for _, c := range cs {
			if c.Name != name {
				kept = append(kept, c)
			}
		}
		if len(kept) == len(cs) {
			return a.fail("no saved contact %q", name)
		}
		if err := contact.Save(a.home, kept); err != nil {
			return a.fail("saving contacts: %v", err)
		}
		fmt.Fprintf(a.errOut, "Removed %s\n", name)
		return 0
	default:
		return a.usageError("usage: " + commandDocs["contacts"].usage + ". See 'cred-share contacts --help'.")
	}
}

func (a *app) listContacts(cs []contact.Contact) int {
	if len(cs) == 0 {
		fmt.Fprintln(a.errOut, "No saved contacts. Add one: cred-share contacts add NAME KEY, or while sending: cred-share send KEY --save NAME")
		return 0
	}
	width := 0
	for _, c := range cs {
		width = max(width, len(c.Name))
	}
	var b strings.Builder
	for _, c := range cs {
		fmt.Fprintf(&b, "%-*s  %s  %s\n", width, c.Name, c.Fingerprint(), strings.Join(c.Keys, " "))
	}
	return a.emit([]byte(b.String()))
}

// addContact saves key, a public key or a store's published keys, as
// name. A name already saved keeps its key unless force is set.
func (a *app) addContact(cs []contact.Contact, name, key string, force, acceptNew bool) int {
	if err := contact.ValidName(name); err != nil {
		return a.fail("%v", err)
	}
	if contact.ValidName(key) == nil {
		// A bare name would be looked up as a saved contact or an alias:
		// not a key to save.
		return a.fail("invalid public key %q: give a public key (age1...), or gh:USER or gl:USER for the SSH keys they publish", key)
	}
	rcpt, err := a.resolveTo(key, acceptNew)
	if err != nil {
		return a.fail("%v", err)
	}
	fp := contact.KeysFingerprint(rcpt.keys)
	kept := make([]contact.Contact, 0, len(cs)+1)
	for _, c := range cs {
		if c.Name != name {
			kept = append(kept, c)
			continue
		}
		if contact.SameKeys(c.Keys, rcpt.keys) {
			fmt.Fprintf(a.errOut, "%s is already saved with this key (fingerprint %s)\n", name, fp)
			return 0
		}
		if !force {
			return a.fail("a contact named %s already exists: remove it first, or use --force to replace its key (fingerprint %s; this key is %s)", name, c.Fingerprint(), fp)
		}
	}
	if rcpt.pin != nil {
		if err := rcpt.pin(); err != nil {
			fmt.Fprintf(a.errOut, "Couldn't remember %s's keys, to warn if they change: %v\n", rcpt.source, err)
		}
	}
	if err := contact.Save(a.home, append(kept, contact.Contact{Name: name, Keys: rcpt.keys})); err != nil {
		return a.fail("saving contact: %v", err)
	}
	fmt.Fprintf(a.errOut, "Saved %s (fingerprint %s). Send to them with: cred-share send %s\n", name, fp, name)
	return 0
}
