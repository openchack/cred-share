package cli

import (
	"bufio"
	"bytes"
	"errors"
	"flag"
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
	if len(args) > 0 && args[0] != "update" && a.upd.due(a.home) {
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
	default:
		fmt.Fprintf(a.errOut, "Unknown command: %s\n\n", args[0])
		a.helpTo(a.errOut)
		return 2
	}
}

func (a *app) flags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(a.errOut)
	return fs
}

func parseFlags(fs *flag.FlagSet, args []string) (code int, ok bool) {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0, false
		}
		return 2, false
	}
	return 0, true
}

func (a *app) keygen(args []string) int {
	fs := a.flags("keygen")
	var force bool
	fs.BoolVar(&force, "f", false, "replace the existing key pair")
	fs.BoolVar(&force, "force", false, "replace the existing key pair")
	pq := fs.Bool("pq", false, "make a post-quantum key (age1pq1..., 1,959 characters to share)")
	showFP := fs.Bool("fingerprint", false, "also show the key's fingerprint, to compare with the other person on a call")
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}

	id, err := keyring.Generate(a.home, force, *pq)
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
	output := fs.String("o", "", "where to save what's received, a text secret or a file (default for a file: the sender's file name, in the current directory)")
	printIt := fs.Bool("print", false, "print a text secret even when output goes to a program, such as an AI agent")
	once := fs.Bool("once", false, "make a one-time key: it opens one message, then is deleted")
	pq := fs.Bool("pq", false, "with --once, make the one-time key post-quantum (age1pq1..., 1,959 characters to share)")
	showFP := fs.Bool("fingerprint", false, "also show the key's fingerprint, to compare with the other person on a call")
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	if *once {
		return a.receiveOnce(fs.Args(), *pq, *showFP)
	}
	if *pq {
		return a.fail("--pq is for a one-time key, with --once. For a post-quantum everyday key, run: cred-share keygen --pq --force")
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
	kind := fs.String("type", "", "what to send: text or file (default text, or file when -file is given)")
	file := fs.String("file", "", "path of the file to send (implies -type=file)")
	to := fs.String("to", "", "the receiver's public key (age1...), a saved contact's name, or gh:USER or gl:USER for the SSH keys they publish on GitHub or GitLab; prompted for when omitted")
	save := fs.String("save", "", "save the receiver's key under this name, to send with -to NAME next time")
	acceptNew := fs.Bool("accept-new-keys", false, "use the keys a store such as GitHub publishes even if they changed since last time")
	showFP := fs.Bool("fingerprint", false, "also show the key's fingerprint, to compare with the other person on a call")
	tmplName := fs.String("template", "", "ask for the fields of a common secret: "+templateNames()+" (see cred-share templates)")
	if code, ok := parseFlags(fs, args); !ok {
		return code
	}
	var tmpl template
	if *tmplName != "" {
		var ok bool
		if tmpl, ok = findTemplate(*tmplName); !ok {
			return a.fail("unknown template %q. There are: %s", *tmplName, templateNames())
		}
		if *file != "" || *kind == message.TypeFile {
			return a.fail("-template sends text fields; it can't be used with -file or -type file")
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
		return a.fail("-type must be text or file, not %q", *kind)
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
		fmt.Fprintf(a.errOut, "Saved as %s. Next time: cred-share send -to %s\n", *save, *save)
	}
	fmt.Fprintln(a.errOut, "Send this message to the receiver:")
	return a.emitLine(msg)
}

// contacts lists saved contacts, or with "rm NAME" removes one.
func (a *app) contacts(args []string) int {
	cs, err := contact.Load(a.home)
	if err != nil {
		return a.fail("reading saved contacts: %v", err)
	}
	switch {
	case len(args) == 0:
		if len(cs) == 0 {
			fmt.Fprintln(a.errOut, "No saved contacts. Save one while sending: cred-share send -to age1... -save NAME")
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
		return a.fail("usage: cred-share contacts [rm NAME]")
	}
}

func (a *app) help() { a.helpTo(a.out) }

func (a *app) helpTo(w io.Writer) {
	fmt.Fprint(w, `cred-share - share a secret over chat or email, encrypted to the receiver

USAGE:
    cred-share <command> [options]

COMMANDS:
    receive [-o PATH] [--print] [--once [--pq]] [MESSAGE]
              Without MESSAGE: print your public key, then wait for the
              sender's message. With MESSAGE: decrypt it. Text is printed,
              or saved with -o; a file is saved (never over an existing
              file). When output goes to a program (an AI agent reading
              it), text is only printed with --print. --once makes a
              one-time key, deleted once it has opened a message; --pq
              makes it post-quantum.
    send [-to KEY|NAME|gh:USER|gl:USER] [-save NAME] [-type text|file]
         [-file PATH] [-template NAME] [--accept-new-keys]
              Encrypt a secret, or a file, to the receiver's public key and
              print a one-line message to send back to them. -save NAME
              keeps their key, so next time -to NAME is enough. -template
              asks for the fields of a common secret, such as db. -to
              gh:USER or gl:USER encrypts to the SSH keys they publish on
              GitHub or GitLab; if those change, it asks first.
    templates List the templates for send -template, with their fields.
    run (--env NAME | --file-env NAME) [MESSAGE] -- COMMAND [ARGS...]
              Decrypt MESSAGE and run COMMAND with the secret in the
              variable NAME (--env), or a file's in a temporary file whose
              path is in NAME (--file-env), removed when COMMAND ends. The
              secret is never printed: for AI agents and scripts.
    contacts [rm NAME]
              List saved contacts with their fingerprints, or remove one.
    config [init]
              Print the key stores (gh, gl), the default store and aliases
              in use. init writes the defaults to ~/.cred-share/config, to
              edit.
    keygen [-f|--force] [--pq]
              Generate your key pair (done for you on first receive).
              --force replaces it. --pq makes it post-quantum (age1pq1...,
              1,959 characters to share, against 62).
    mcp       Run as an MCP server, for AI agents: tools that get a public
              key, save a received secret to a file, or send a file, and
              never return a secret.
    update    Update to the latest release: downloaded builds are replaced,
              after checking them; other installs are told the command.
    version   Print the version.
    help      Show this help.

EXAMPLES:
    cred-share receive                      # receiver: share the key it prints
    cred-share send                         # sender: paste the key, type the secret
    cred-share send -to age1... -save thakku # and save their key as thakku
    cred-share send -to thakku               # next time: no key needed
    cred-share send -to gh:thakku            # to thakku's SSH keys on GitHub
    cred-share send -to age1... -file .env
    cred-share send -to thakku -template db  # asks for DB URL, host, ...
    pbpaste | cred-share send -to age1...
    cred-share receive cs1.YWdlLWVuY3J5...  # receiver: decrypt

Keys live in ~/.cred-share. To check no one in the chat swapped the key,
add --fingerprint to receive and send, and compare the two on a call.
Where gh:, gl: and a bare name look for keys is set in ~/.cred-share/config:
see cred-share config.

Once a week, a command run in a terminal also checks for a newer release.
Set CRED_SHARE_NO_UPDATE_CHECK=1 to turn that off.
`)
}
