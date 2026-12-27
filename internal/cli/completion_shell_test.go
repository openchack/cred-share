package cli

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/openchack/cred-share/v2/internal/contact"
)

// The shell tests run the completion scripts in real shells, with
// "cred-share" on PATH being this test binary: TestMain runs the CLI
// instead of the tests when asCLIEnv is set.
const asCLIEnv = "CRED_SHARE_TEST_RUN_AS_CLI"

// requireShellsEnv, set in CI, turns a missing zsh or fish from a skip
// into a failure, so their tests can't quietly stop running.
const requireShellsEnv = "CRED_SHARE_TEST_REQUIRE_SHELLS"

func lookShell(t *testing.T, name string) string {
	t.Helper()
	p, err := exec.LookPath(name)
	if err != nil {
		if os.Getenv(requireShellsEnv) == "1" {
			t.Fatalf("no %s on this machine, and %s=1", name, requireShellsEnv)
		}
		t.Skipf("no %s on this machine", name)
	}
	return p
}

func TestMain(m *testing.M) {
	if os.Getenv(asCLIEnv) == "1" {
		os.Exit(Main(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
	}
	os.Exit(m.Run())
}

// shellEnv is a PATH whose "cred-share" runs this test binary as the CLI,
// and a HOME with one saved contact, thakku.
func shellEnv(t *testing.T) []string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the scripts are for Unix shells")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	wrapper := "#!/bin/sh\n" + asCLIEnv + "=1 exec '" + self + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(bin, "cred-share"), []byte(wrapper), 0o755); err != nil { // #nosec G306 -- the wrapper must be executable
		t.Fatal(err)
	}
	home := t.TempDir()
	if err := contact.Save(home, []contact.Contact{{Name: "thakku", Keys: []string{"age1-fake-key-for-tests"}}}); err != nil {
		t.Fatal(err)
	}
	return append(os.Environ(),
		"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		"HOME="+home,
		noUpdateCheckEnv+"=1",
	)
}

func runShell(t *testing.T, shell string, env []string, script string) []string {
	t.Helper()
	cmd := exec.Command(shell, "-c", script) // #nosec G204 -- a fixed test script in a shell found on this machine
	cmd.Env = env
	// Only stdout is the completions. Under go test -cover, the parallel
	// runs of this binary can race writing coverage data and say so on
	// stderr, which isn't what a shell would show either.
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s: %v\n%s%s", shell, err, out, stderr.String())
	}
	var lines []string
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if l != "" {
			lines = append(lines, l)
		}
	}
	return lines
}

// bashes are the bash binaries to test with: macOS's 3.2 in /bin and
// whatever bash is first on PATH, which are often different.
func bashes(t *testing.T) []string {
	var found []string
	for _, b := range []string{"/bin/bash", "bash"} {
		if p, err := exec.LookPath(b); err == nil && !slices.Contains(found, p) {
			found = append(found, p)
		}
	}
	if len(found) == 0 {
		t.Skip("no bash on this machine")
	}
	return found
}

func TestBashCompletionScript(t *testing.T) {
	env := shellEnv(t)
	cases := []struct {
		name  string
		words string // after "cred-share"; the last is completed
		want  []string
	}{
		{"command", `rec`, []string{"receive"}},
		{"flag", `send --tem`, []string{"--template"}},
		{"saved contact", `send -to th`, []string{"thakku"}},
		// bash splits "-to=th" into "-to", "=", "th".
		{"saved contact after =", `send -to = th`, []string{"thakku"}},
		{"key store", `send -to g`, []string{"gh:", "gl:"}},
		{"template", `send -template aw`, []string{"aws"}},
		{"contacts rm", `contacts rm ''`, []string{"thakku"}},
		{"file names are left to bash", `send -file ''`, nil},
	}
	for _, bash := range bashes(t) {
		for _, tc := range cases {
			t.Run(filepath.Base(bash)+"/"+tc.name, func(t *testing.T) {
				t.Parallel()
				script := `eval "$(cred-share completion bash)"
COMP_WORDS=(cred-share ` + tc.words + `)
COMP_CWORD=$(( ${#COMP_WORDS[@]} - 1 ))
_cred_share
for c in "${COMPREPLY[@]}"; do echo "$c"; done
complete -p cred-share`
				got := runShell(t, bash, env, script)
				if len(got) == 0 || got[len(got)-1] != "complete -o default -F _cred_share cred-share" {
					t.Fatalf("completion not registered: %q", got)
				}
				if got = got[:len(got)-1]; !slices.Equal(got, tc.want) {
					t.Errorf("COMPREPLY = %q, want %q", got, tc.want)
				}
			})
		}
	}
}

// TestZshCompletionScript runs _cred-share with zsh's completion builtins
// (compdef, _describe, _files) stubbed to print what they're given.
func TestZshCompletionScript(t *testing.T) {
	zsh := lookShell(t, "zsh")
	env := shellEnv(t)
	cases := []struct {
		name  string
		words string
		want  []string
	}{
		{"command", `rec`, []string{"receive:show your public key, then decrypt a message"}},
		{"saved contact", `send -to th`, []string{"thakku:saved contact"}},
		{"key store, its colon escaped", `send -to gh`, []string{`gh\::SSH keys from https://github.com/{user}.keys`}},
		{"file names", `send -file ''`, []string{"FILES"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			script := `compdef() { print -r -- "compdef $*"; }
_describe() { print -rl -- "${(@P)${@[-1]}}"; }
_files() { print -r -- "FILES $*"; }
source <(cred-share completion zsh)
words=(cred-share ` + tc.words + `)
CURRENT=${#words}
_cred-share`
			got := runShell(t, zsh, env, "emulate zsh; "+script)
			if len(got) == 0 || got[0] != "compdef _cred-share cred-share" {
				t.Fatalf("completion not registered: %q", got)
			}
			got = got[1:]
			for i := range got {
				got[i] = strings.TrimSpace(got[i])
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestFishCompletionScriptParses(t *testing.T) {
	fish := lookShell(t, "fish")
	cmd := exec.Command(fish, "--no-execute") // #nosec G204 -- fish found on this machine
	cmd.Stdin = strings.NewReader(fishCompletion)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fish rejects the script: %v\n%s", err, out)
	}
}

// TestFishCompletionScript completes in fish itself, with complete -C,
// which prints what Tab would offer.
func TestFishCompletionScript(t *testing.T) {
	fish := lookShell(t, "fish")
	env := shellEnv(t)
	cases := []struct {
		name string
		line string
		want []string
	}{
		{"command", `cred-share rec`, []string{"receive\tshow your public key, then decrypt a message"}},
		{"saved contact", `cred-share send -to th`, []string{"thakku\tsaved contact"}},
		{"template", `cred-share send -template aw`, []string{"aws\t" + templateDescription(t, "aws")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := runShell(t, fish, env, "cred-share completion fish | source\ncomplete -C '"+tc.line+"'")
			if !slices.Equal(got, tc.want) {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func templateDescription(t *testing.T, name string) string {
	t.Helper()
	a := &app{home: t.TempDir()}
	candidates, _ := a.completions([]string{"send", "-template", name})
	for _, c := range candidates {
		if c.value == name {
			return c.description
		}
	}
	t.Fatalf("no template %q", name)
	return ""
}

// TestEveryCommandIsCompleted reads dispatch's switch from cli.go, so a
// command added there and not to completionCommands fails here, and so
// does a completion entry that isn't a command.
func TestEveryCommandIsCompleted(t *testing.T) {
	commands := dispatchCommands(t)
	var offered []string
	for _, c := range completionCommands {
		offered = append(offered, c.name)
	}
	for _, name := range commands {
		if !slices.Contains(offered, name) {
			t.Errorf("%q is a command, but completion doesn't offer it: add it to completionCommands", name)
		}
	}
	for _, name := range offered {
		if !slices.Contains(commands, name) {
			t.Errorf("completion offers %q, which isn't a command", name)
		}
	}
}

// dispatchCommands are the case labels of dispatch's switch, leaving out
// flag spellings like --help and the hidden __complete.
func dispatchCommands(t *testing.T) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "cli.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	ast.Inspect(file, func(n ast.Node) bool {
		fn, ok := n.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "dispatch" {
			return true
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			cc, ok := n.(*ast.CaseClause)
			if !ok {
				return true
			}
			for _, e := range cc.List {
				lit, ok := e.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					continue // completeCommand, the hidden one
				}
				name, err := strconv.Unquote(lit.Value)
				if err != nil {
					t.Fatal(err)
				}
				if !strings.HasPrefix(name, "-") {
					names = append(names, name)
				}
			}
			return true
		})
		return false
	})
	if len(names) == 0 {
		t.Fatal("found no commands in dispatch: has it moved out of cli.go?")
	}
	return names
}

// TestZshCompletionAutoloaded is how Homebrew and the .deb/.rpm packages
// install it: the script as the file _cred-share on fpath, autoloaded by
// compinit. The very first Tab must complete, not just register.
func TestZshCompletionAutoloaded(t *testing.T) {
	zsh := lookShell(t, "zsh")
	env := shellEnv(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "_cred-share"), []byte(zshCompletion), 0o600); err != nil {
		t.Fatal(err)
	}
	script := `fpath=(` + dir + ` $fpath)
autoload -Uz _cred-share
compdef() { print -r -- "compdef $*"; }
_describe() { print -rl -- "${(@P)${@[-1]}}"; }
words=(cred-share se)
CURRENT=2
_cred-share`
	got := runShell(t, zsh, env, "emulate zsh; "+script)
	if want := []string{"send:encrypt a secret or a file to someone's public key"}; !slices.Equal(got, want) {
		t.Errorf("first Tab: got %q, want %q", got, want)
	}
}
