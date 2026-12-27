package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/openchack/cred-share/v2/internal/contact"
)

// The shell tests run the completion scripts in real shells, with
// "cred-share" on PATH being this test binary: TestMain runs the CLI
// instead of the tests when asCLIEnv is set.
const asCLIEnv = "CRED_SHARE_TEST_RUN_AS_CLI"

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
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v\n%s", shell, err, out)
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
		{"flag", `send -tem`, []string{"-template"}},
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
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("no zsh on this machine")
	}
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
	fish, err := exec.LookPath("fish")
	if err != nil {
		t.Skip("no fish on this machine")
	}
	cmd := exec.Command(fish, "--no-execute") // #nosec G204 -- fish found on this machine
	cmd.Stdin = strings.NewReader(fishCompletion)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fish rejects the script: %v\n%s", err, out)
	}
}

// Every command dispatch knows is offered, so a new one isn't forgotten.
func TestEveryCommandIsCompleted(t *testing.T) {
	a := &app{home: t.TempDir(), out: new(strings.Builder), errOut: new(strings.Builder)}
	for _, c := range completionCommands {
		if c.name == "help" || c.name == "version" {
			continue
		}
		out, errOut := new(strings.Builder), new(strings.Builder)
		a.out, a.errOut = out, errOut
		a.in = strings.NewReader("")
		if code := a.dispatch([]string{c.name, "-h"}); code == 2 && strings.Contains(errOut.String(), "Unknown command") {
			t.Errorf("completion offers %q, which isn't a command", c.name)
		}
	}
}

// TestZshCompletionAutoloaded is how Homebrew and the .deb/.rpm packages
// install it: the script as the file _cred-share on fpath, autoloaded by
// compinit. The very first Tab must complete, not just register.
func TestZshCompletionAutoloaded(t *testing.T) {
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("no zsh on this machine")
	}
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
