package cli

import (
	"errors"
	"fmt"
	"io"
	"strings"

	flag "github.com/spf13/pflag"
)

// commandDoc is what a command's --help shows, kubectl style: what it
// does, how to call it, examples, then its flags.
type commandDoc struct {
	usage, about, examples string
}

var commandDocs = map[string]commandDoc{
	"receive": {
		usage: "cred-share receive [MESSAGE] [flags]",
		about: `Without MESSAGE, print your public key, then wait for the sender's message.
With MESSAGE, or one piped in, decrypt it. Text is printed, or saved with -o;
a file is saved (never over an existing file). When output goes to a program
(an AI agent reading it), text is only printed with --print. --once makes a
one-time key, deleted once it has opened a message.`,
		examples: `cred-share receive                         # print your key, then paste the message
cred-share receive cs1.YWdlLWVuY3J5...     # decrypt a message
cred-share receive cs1.YWdlLWVuY3J5... -o .env
cred-share receive --once                  # a one-time key, for one message`,
	},
	"send": {
		usage: "cred-share send [RECEIVER] [flags]",
		about: `Encrypt a secret, or a file, to the receiver's public key and print a
one-line message to send back to them. RECEIVER is their public key (age1...),
a saved contact, an alias, or gh:USER or gl:USER for the SSH keys they publish
on GitHub or GitLab (if those change, it asks first). Left out, it's asked for.`,
		examples: `cred-share send                            # paste the key, type the secret
cred-share send age1... --save thakku      # and save their key as thakku
cred-share send thakku                     # next time: no key needed
cred-share send gh:thakku                  # to thakku's SSH keys on GitHub
cred-share send thakku -f .env             # a file
cred-share send thakku -t db               # asks for DB URL, host, ...
pbpaste | cred-share send thakku`,
	},
	"contacts": {
		usage: "cred-share contacts [list | add NAME KEY | rm NAME] [flags]",
		about: `List saved contacts with their fingerprints, save one, or remove one. KEY is
a public key (age1...), or gh:USER or gl:USER for the SSH keys they publish.`,
		examples: `cred-share contacts
cred-share contacts add thakku age1...
cred-share contacts add thakku gh:thakku
cred-share contacts add thakku age1... --force   # replace thakku's key
cred-share contacts rm thakku`,
	},
	"config": {
		usage: "cred-share config [view | init]",
		about: `Print the key stores (gh, gl), the default store and the aliases in use.
init writes the defaults to ~/.cred-share/config, to edit.`,
		examples: `cred-share config
cred-share config init`,
	},
	"templates": {
		usage:    "cred-share templates",
		about:    "List the templates for send -t, with their fields.",
		examples: "cred-share templates\ncred-share send thakku -t db",
	},
	"run": {
		usage: "cred-share run [MESSAGE] (-e NAME | --file-env NAME) -- COMMAND [ARGS...]",
		about: `Decrypt MESSAGE and run COMMAND with the secret in the variable NAME (-e),
or a file's in a temporary file whose path is in NAME (--file-env), removed
when COMMAND ends. The secret is never printed: for AI agents and scripts.`,
		examples: `cred-share run cs1.YWdlLWVuY3J5... -e DB_PASSWORD -- ./migrate
pbpaste | cred-share run --file-env KUBECONFIG -- kubectl get pods`,
	},
	"keygen": {
		usage: "cred-share keygen [flags]",
		about: `Generate your key pair (done for you on first receive). --force replaces it:
messages sent to the old key can then no longer be read. Keys are
post-quantum (age1pq1..., 1,959 characters to share); --classic makes a
short classic key (62 characters). A key made before 2.7 is classic:
keygen --force replaces it with a post-quantum one.`,
		examples: "cred-share keygen\ncred-share keygen --force    # replace a classic key with a post-quantum one",
	},
	"mcp": {
		usage: "cred-share mcp",
		about: `Run as an MCP server, for AI agents: tools that get a public key, save a
received secret to a file, or send a file, and never return a secret.`,
		examples: "cred-share mcp   # started by an AI agent's MCP client",
	},
	"update": {
		usage: "cred-share update",
		about: `Update to the latest release: downloaded builds are replaced, after
checking them; other installs are told the command.`,
		examples: "cred-share update",
	},
}

// flags is a command's flag set. Parse it with parseFlags.
func (a *app) flags(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SortFlags = false
	fs.SetOutput(io.Discard) // parseFlags says what went wrong
	fs.Usage = func() {}
	fs.BoolP("help", "h", false, "show this help")
	return fs
}

// parseFlags parses args, flags and arguments in any order. On --help it
// prints the command's help; on a bad flag it says what's wrong and where
// the help is. ok is false when the command should stop, with code.
func (a *app) parseFlags(fs *flag.FlagSet, args []string) (code int, ok bool) {
	if err := fs.Parse(longDashes(fs, args)); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return a.commandHelp(fs), false
		}
		fmt.Fprintf(a.errOut, "Error: %v\nSee 'cred-share %s --help'.\n", err, fs.Name())
		return 2, false
	}
	if help, _ := fs.GetBool("help"); help {
		return a.commandHelp(fs), false
	}
	return 0, true
}

// longDashes gives the long flags written with one dash, as cred-share's
// flags were before (-to, -file, -template), their second dash, so old
// scripts keep working: otherwise -to would read as -t -o. So does a word
// that can't be one-letter flags, so -bogus is reported as --bogus, not as
// a shorthand 'b'. Words after "--" are left alone.
func longDashes(fs *flag.FlagSet, args []string) []string {
	out := make([]string, len(args))
	copy(out, args)
	for i, arg := range out {
		if arg == "--" {
			break
		}
		if len(arg) < 3 || arg[0] != '-' || arg[1] == '-' {
			continue
		}
		name, _, _ := strings.Cut(arg[1:], "=")
		if fs.Lookup(name) != nil || fs.ShorthandLookup(arg[1:2]) == nil {
			out[i] = "-" + arg
		}
	}
	return out
}

func (a *app) commandHelp(fs *flag.FlagSet) int {
	d := commandDocs[fs.Name()]
	var b strings.Builder
	fmt.Fprintf(&b, "%s\n\nUsage:\n  %s\n\nExamples:\n%s\n\nFlags:\n%s", d.about, d.usage, indent(d.examples), flagUsages(fs))
	return a.emit([]byte(b.String()))
}

// flagUsages lists fs's flags as kubectl does: "-f, --file string", the
// flags kept for old scripts left out, and --help last. (pflag's own
// FlagUsages writes each bool flag as "--force[=true|false]".)
func flagUsages(fs *flag.FlagSet) string {
	type row struct{ left, usage string }
	var rows []row
	var help row
	width := 0
	fs.VisitAll(func(f *flag.Flag) {
		if f.Hidden {
			return
		}
		left := "      --" + f.Name
		if f.Shorthand != "" {
			left = "  -" + f.Shorthand + ", --" + f.Name
		}
		if varname, _ := flag.UnquoteUsage(f); varname != "" && f.Value.Type() != "bool" {
			left += " " + varname
		}
		width = max(width, len(left))
		if f.Name == "help" {
			help = row{left, f.Usage}
			return
		}
		rows = append(rows, row{left, f.Usage})
	})
	var b strings.Builder
	for _, r := range append(rows, help) {
		fmt.Fprintf(&b, "%-*s   %s\n", width, r.left, r.usage)
	}
	return b.String()
}

func indent(s string) string {
	return "  " + strings.ReplaceAll(s, "\n", "\n  ")
}

func (a *app) help() { a.helpTo(a.out) }

func (a *app) helpTo(w io.Writer) {
	var b strings.Builder
	b.WriteString(`cred-share shares a secret over chat or email, encrypted to the receiver.

Usage:
  cred-share <command> [flags]

Available Commands:
`)
	for _, c := range completionCommands {
		fmt.Fprintf(&b, "  %-11s %s\n", c.name, c.description)
	}
	b.WriteString(`
Examples:
  cred-share receive                       # receiver: share the key it prints
  cred-share send                          # sender: paste the key, type the secret
  cred-share send age1... --save thakku    # and save their key as thakku
  cred-share send thakku                   # next time: no key needed
  cred-share send gh:thakku                # to thakku's SSH keys on GitHub
  cred-share send thakku -f .env           # a file
  cred-share send thakku -t db             # asks for DB URL, host, ...
  pbpaste | cred-share send thakku
  cred-share receive cs1.YWdlLWVuY3J5...   # receiver: decrypt

Keys live in ~/.cred-share. To check no one in the chat swapped the key,
add --fingerprint to receive and send, and compare the two on a call.
Where gh:, gl: and a bare name look for keys is set in ~/.cred-share/config:
see cred-share config.

Once a week, a command run in a terminal also checks for a newer release.
Set CRED_SHARE_NO_UPDATE_CHECK=1 to turn that off.

Use "cred-share <command> --help" for more about a command.
`)
	_, _ = io.WriteString(w, b.String())
}
