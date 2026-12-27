package cli

import (
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/openchack/cred-share/v2/internal/contact"
)

// Shell completion, the same way xscan does it. "cred-share completion
// SHELL" prints a script that, on Tab, runs the hidden "cred-share
// __complete WORDS..." with the words typed after "cred-share", the last
// being the one under the cursor. It prints a candidate per line,
// "value<TAB>description", then a directive line: ":words" to offer just
// those candidates, ":files" to let the shell complete paths instead.
// Working it out in Go keeps every shell in step with the real flags,
// saved contacts, aliases, stores and templates.

const completeCommand = "__complete"

const (
	directiveWords = ":words"
	directiveFiles = ":files"
)

var completionShells = []string{"bash", "zsh", "fish"}

type candidate struct{ value, description string }

// completionCommand is what completion knows about one command.
type completionCommand struct {
	name, description string
	flags             func(*flag.FlagSet) // nil: no flags
	// positional completes the first argument that isn't a flag, given
	// the arguments before it; nil offers nothing.
	positional func(a *app, before []string, current string) ([]candidate, string)
}

func noFlags(*flag.FlagSet) {}

// completionCommands are offered in the order "cred-share help" lists them.
var completionCommands = []completionCommand{
	{name: "receive", description: "show your public key, then decrypt a message", flags: func(fs *flag.FlagSet) { receiveFlags(fs) }},
	{name: "send", description: "encrypt a secret or a file to someone's public key", flags: func(fs *flag.FlagSet) { sendFlags(fs) }},
	{name: "contacts", description: "list saved contacts, or remove one", flags: noFlags, positional: completeContactsArgs},
	{name: "config", description: "show the key stores, default store and aliases", flags: noFlags, positional: words("init")},
	{name: "templates", description: "list the templates for send -template", flags: noFlags},
	{name: "run", description: "run a command with a secret in its environment", flags: func(fs *flag.FlagSet) { runFlags(fs) }},
	{name: "keygen", description: "make your key pair", flags: func(fs *flag.FlagSet) { keygenFlags(fs) }},
	{name: "mcp", description: "serve cred-share to AI agents over MCP", flags: noFlags},
	{name: "update", description: "update to the latest release", flags: noFlags},
	{name: "completion", description: "print a shell completion script", flags: noFlags, positional: words(completionShells...)},
	{name: "version", description: "print the version", flags: noFlags},
	{name: "help", description: "show the help", flags: noFlags},
}

// complete answers one completion request; it never fails, since a shell
// can't show an error mid-completion.
func (a *app) complete(args []string) int {
	if len(args) == 0 {
		args = []string{""}
	}
	candidates, directive := a.completions(args)
	var b strings.Builder
	for _, c := range candidates {
		fmt.Fprintf(&b, "%s\t%s\n", c.value, c.description)
	}
	b.WriteString(directive + "\n")
	_, _ = io.WriteString(a.out, b.String()) // a shell mid-completion can't show an error
	return 0
}

func (a *app) completions(words []string) ([]candidate, string) {
	current := words[len(words)-1]
	if len(words) == 1 {
		var out []candidate
		for _, c := range completionCommands {
			out = append(out, candidate{c.name, c.description})
		}
		return withPrefix(out, current), directiveWords
	}
	i := slices.IndexFunc(completionCommands, func(c completionCommand) bool { return c.name == words[0] })
	if i < 0 {
		return nil, directiveWords
	}
	cmd := completionCommands[i]
	before := words[1 : len(words)-1]
	if slices.Contains(before, "--") {
		return nil, directiveFiles // run's COMMAND and its arguments
	}
	fs := flag.NewFlagSet(cmd.name, flag.ContinueOnError)
	cmd.flags(fs)

	// The value of the flag just before the cursor: "-to <Tab>", or
	// "-to=<Tab>" as bash splits it, into "-to", "=" and the value.
	if n := len(before); n > 0 {
		flagWord := before[n-1]
		if flagWord == "=" && n > 1 {
			flagWord = before[n-2]
		}
		if f := flagNamed(fs, flagWord); f != nil && !isBoolFlag(f) {
			return a.completeValue(f.Name, current, "")
		}
	}
	if strings.HasPrefix(current, "-") {
		if name, value, ok := strings.Cut(current, "="); ok {
			if f := flagNamed(fs, name); f != nil && !isBoolFlag(f) {
				return a.completeValue(f.Name, value, name+"=")
			}
			return nil, directiveWords
		}
		return completeFlags(fs, current), directiveWords
	}
	if cmd.positional == nil {
		return nil, directiveWords
	}
	return cmd.positional(a, positionals(fs, before), current)
}

// positionals drops the flags (and their values) from words.
func positionals(fs *flag.FlagSet, words []string) []string {
	var out []string
	for i := 0; i < len(words); i++ {
		f := flagNamed(fs, words[i])
		switch {
		case f == nil:
			out = append(out, words[i])
		case !isBoolFlag(f) && !strings.Contains(words[i], "=") && i+1 < len(words):
			i++
		}
	}
	return out
}

// flagNamed is the flag word names, as -name, --name or --name=value, or
// nil.
func flagNamed(fs *flag.FlagSet, word string) *flag.Flag {
	if !strings.HasPrefix(word, "-") {
		return nil
	}
	name := strings.TrimPrefix(strings.TrimPrefix(word, "-"), "-")
	name, _, _ = strings.Cut(name, "=")
	return fs.Lookup(name)
}

func isBoolFlag(f *flag.Flag) bool {
	b, ok := f.Value.(interface{ IsBoolFlag() bool })
	return ok && b.IsBoolFlag()
}

// completeFlags offers the flags current starts, with one dash or two as
// typed: cred-share's help writes send's with one and receive's with two.
func completeFlags(fs *flag.FlagSet, current string) []candidate {
	dashes := "-"
	if strings.HasPrefix(current, "--") {
		dashes = "--"
	}
	var out []candidate
	fs.VisitAll(func(f *flag.Flag) {
		_, usage := flag.UnquoteUsage(f)
		out = append(out, candidate{dashes + f.Name, firstClause(usage)})
	})
	return withPrefix(out, current)
}

func (a *app) completeValue(name, current, prefix string) ([]candidate, string) {
	var out []candidate
	switch name {
	case "to":
		out = a.recipients()
	case "type":
		out = []candidate{{"text", ""}, {"file", ""}}
	case "template":
		for _, t := range templates {
			out = append(out, candidate{t.Name, t.labels()})
		}
	case "file", "o":
		return nil, directiveFiles
	default: // -save NAME, --env NAME: something new, nothing to offer
		return nil, directiveWords
	}
	out = withPrefix(out, current)
	for i := range out {
		out[i].value = prefix + out[i].value
	}
	return out, directiveWords
}

// recipients are what -to takes: saved contacts, aliases, then each key
// store as "store:" to type the user after. Whatever doesn't load is left
// out quietly.
func (a *app) recipients() []candidate {
	var out []candidate
	cs, _ := contact.Load(a.home)
	for _, c := range cs {
		out = append(out, candidate{c.Name, "saved contact"})
	}
	cfg, _, err := loadConfig(a.home)
	if err != nil {
		cfg = defaults()
	}
	for _, name := range sortedKeys(cfg.aliases) {
		out = append(out, candidate{name, "alias for " + cfg.aliases[name]})
	}
	for _, name := range cfg.storeNames() {
		if name == localStore {
			continue // saved contacts, already offered by name
		}
		out = append(out, candidate{name + ":", "SSH keys from " + cfg.stores[name]})
	}
	return out
}

func completeContactsArgs(a *app, before []string, current string) ([]candidate, string) {
	switch len(before) {
	case 0:
		return withPrefix([]candidate{{"rm", "remove a saved contact"}}, current), directiveWords
	case 1:
		if before[0] != "rm" {
			return nil, directiveWords
		}
		var out []candidate
		cs, _ := contact.Load(a.home)
		for _, c := range cs {
			out = append(out, candidate{c.Name, ""})
		}
		return withPrefix(out, current), directiveWords
	}
	return nil, directiveWords
}

// words offers values as the first positional argument, and nothing after.
func words(values ...string) func(*app, []string, string) ([]candidate, string) {
	return func(_ *app, before []string, current string) ([]candidate, string) {
		if len(before) > 0 {
			return nil, directiveWords
		}
		var out []candidate
		for _, v := range values {
			out = append(out, candidate{v, ""})
		}
		return withPrefix(out, current), directiveWords
	}
}

func withPrefix(candidates []candidate, prefix string) []candidate {
	var out []candidate
	for _, c := range candidates {
		if strings.HasPrefix(c.value, prefix) {
			out = append(out, c)
		}
	}
	return out
}

// firstClause is usage up to its first ";" or " (", to fit a menu line.
func firstClause(usage string) string {
	if i := strings.Index(usage, ";"); i > 0 {
		usage = usage[:i]
	}
	if i := strings.Index(usage, " ("); i > 0 {
		usage = usage[:i]
	}
	return strings.TrimSpace(usage)
}

func (a *app) completion(args []string) int {
	if len(args) != 1 {
		return a.usageError("usage: cred-share completion bash|zsh|fish")
	}
	switch args[0] {
	case "bash":
		return a.emit([]byte(bashCompletion))
	case "zsh":
		return a.emit([]byte(zshCompletion))
	case "fish":
		return a.emit([]byte(fishCompletion))
	case "-h", "-help", "--help":
		return a.emit([]byte(completionHelp))
	default:
		return a.usageError(fmt.Sprintf("unknown shell %q: cred-share completion knows bash, zsh and fish", args[0]))
	}
}

func (a *app) usageError(msg string) int {
	fmt.Fprintf(a.errOut, "Error: %s\n", msg)
	return 2
}

const completionHelp = `usage: cred-share completion bash|zsh|fish

Prints a script that completes cred-share's commands, flags, saved contacts,
aliases, key stores and templates when you press Tab. Homebrew and the
.deb/.rpm packages install it for you. Otherwise, to load it in every shell:

  bash   add to ~/.bashrc:                eval "$(cred-share completion bash)"
  zsh    add to ~/.zshrc, after compinit: source <(cred-share completion zsh)
  fish   run once: cred-share completion fish > ~/.config/fish/completions/cred-share.fish
`

// bashCompletion works in bash 3.2 (macOS's /bin/bash) and later. With no
// candidates, -o default falls back to bash's own file name completion.
const bashCompletion = `# bash completion for cred-share. Load it with: eval "$(cred-share completion bash)"
_cred_share() {
    local out directive line
    # IFS stays the default here: bash 3.2 joins an array slice into one
    # word under any other.
    out=$(cred-share __complete "${COMP_WORDS[@]:1:COMP_CWORD}" 2>/dev/null) || return
    directive=${out##*$'\n'}
    COMPREPLY=()
    [[ $directive == :files ]] && return
    while IFS= read -r line; do
        [[ $line == :* ]] && continue
        COMPREPLY+=("${line%%$'\t'*}")
    done <<<"$out"
    # "gh:" and "-to=" are done when there's more to type after them.
    if [[ ${#COMPREPLY[@]} -eq 1 && ( ${COMPREPLY[0]} == *: || ${COMPREPLY[0]} == *= ) ]]; then
        compopt -o nospace 2>/dev/null
    fi
}
complete -o default -F _cred_share cred-share
`

// zshCompletion's function is named after the file packages install it as,
// _cred-share: autoloaded from fpath, the file's body runs as that
// function, so the first Tab completes rather than only registering.
const zshCompletion = `#compdef cred-share
# zsh completion for cred-share. Load it with: source <(cred-share completion zsh)
_cred-share() {
    local -a lines candidates
    local directive line
    lines=("${(@f)$(cred-share __complete "${(@)words[2,CURRENT]}" 2>/dev/null)}")
    directive=${lines[-1]}
    case $directive in
    :files) _files ;;
    *)
        for line in "${(@)lines[1,-2]}"; do
            candidates+=("${${line%%$'\t'*}//:/\\:}:${line#*$'\t'}")
        done
        _describe -t values cred-share candidates
        ;;
    esac
}
if [[ $funcstack[1] == _cred-share ]]; then
    _cred-share "$@"
else
    compdef _cred-share cred-share
fi
`

const fishCompletion = `# fish completion for cred-share. Install it with:
#   cred-share completion fish > ~/.config/fish/completions/cred-share.fish
function __cred_share_complete
    set -l words (commandline -opc)
    set -e words[1]
    set -l current (commandline -ct)
    set -l out (cred-share __complete $words $current 2>/dev/null)
    set -l directive $out[-1]
    set -e out[-1]
    switch $directive
        case :files
            __fish_complete_path $current
        case '*'
            printf '%s\n' $out
    end
end
complete -c cred-share -f -a '(__cred_share_complete)'
`
