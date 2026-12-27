package cli

import (
	"bytes"
	"crypto/rand"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/openchack/cred-share/v2/internal/keyring"
	"github.com/openchack/cred-share/v2/internal/message"
)

type result struct {
	code   int
	stdout string
	stderr string
}

// runCLI runs the app against an isolated home and working directory, with
// stdin piped (not a terminal).
func runCLI(t *testing.T, home string, stdin string, args ...string) result {
	t.Helper()
	var out, errOut bytes.Buffer
	a := &app{home: home, in: strings.NewReader(stdin), out: &out, errOut: &errOut, keysClient: (&keyHost{}).client()}
	code := a.run(args)
	return result{code: code, stdout: out.String(), stderr: errOut.String()}
}

func publicKey(t *testing.T, home string) string {
	t.Helper()
	r := runCLI(t, home, "", "receive")
	if r.code != 0 {
		t.Fatalf("receive (show key) failed: %d %s", r.code, r.stderr)
	}
	key := strings.TrimSpace(r.stdout)
	if !strings.HasPrefix(key, "age1") || strings.Contains(key, "\n") {
		t.Fatalf("receive should print just the public key on stdout, got %q", r.stdout)
	}
	return key
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

func chdir(t *testing.T, dir string) {
	t.Helper()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(old) })
}

// `keygen -f` used to be ignored: flag.Parse stopped at the word "keygen".
func TestKeygenForceReplacesKey(t *testing.T) {
	home := t.TempDir()
	if r := runCLI(t, home, "", "keygen"); r.code != 0 {
		t.Fatalf("keygen: %d %s", r.code, r.stderr)
	}
	first := publicKey(t, home)

	if r := runCLI(t, home, "", "keygen"); r.code == 0 {
		t.Fatal("keygen without --force should refuse to replace an existing key")
	}
	if publicKey(t, home) != first {
		t.Fatal("keygen without --force replaced the key")
	}

	for _, flag := range []string{"-f", "--force"} {
		if r := runCLI(t, home, "", "keygen", flag); r.code != 0 {
			t.Fatalf("keygen %s: %d %s", flag, r.code, r.stderr)
		}
		next := publicKey(t, home)
		if next == first {
			t.Fatalf("keygen %s did not replace the key", flag)
		}
		first = next
	}
}

func TestKeyFilesArePrivate(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX permissions")
	}
	home := t.TempDir()
	publicKey(t, home) // generates on first use
	dir := filepath.Join(home, keyring.DirName)
	for path, want := range map[string]os.FileMode{dir: 0o700, filepath.Join(dir, keyring.IdentityFile): 0o600} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if got := info.Mode().Perm(); got != want {
			t.Errorf("%s mode = %o, want %o", path, got, want)
		}
	}
}

// Text with spaces used to be cut at the first space, and `receive <msg>`
// could not read what `send` printed.
func TestSendReceiveTextWithSpaces(t *testing.T) {
	home := t.TempDir()
	key := publicKey(t, home)
	secret := "hunter2 secret with spaces"

	s := runCLI(t, t.TempDir(), key+"\n"+secret+"\n", "send")
	if s.code != 0 {
		t.Fatalf("send: %d %s", s.code, s.stderr)
	}
	msg := strings.TrimSpace(s.stdout)
	if !strings.HasPrefix(msg, message.Prefix) {
		t.Fatalf("send stdout should be only the message, got %q", s.stdout)
	}
	if strings.Contains(s.stderr, keyring.Fingerprint(key)) {
		t.Errorf("send showed the fingerprint without --fingerprint, stderr: %s", s.stderr)
	}

	// As an argument.
	r := runCLI(t, home, "", "receive", msg)
	if r.code != 0 {
		t.Fatalf("receive arg: %d %s", r.code, r.stderr)
	}
	if strings.TrimSuffix(r.stdout, "\n") != secret {
		t.Fatalf("receive arg got %q, want %q", r.stdout, secret)
	}

	// Pasted into the interactive prompt.
	r = runCLI(t, home, msg+"\n", "receive")
	if r.code != 0 {
		t.Fatalf("receive prompt: %d %s", r.code, r.stderr)
	}
	if lastLine(r.stdout) != secret {
		t.Fatalf("receive prompt got %q, want %q", r.stdout, secret)
	}
}

func TestSendToFlagAndMultilineStdin(t *testing.T) {
	home := t.TempDir()
	key := publicKey(t, home)
	secret := "-----BEGIN KEY-----\nabc def\n-----END KEY-----\n"

	s := runCLI(t, t.TempDir(), secret, "send", "-to", key)
	if s.code != 0 {
		t.Fatalf("send: %d %s", s.code, s.stderr)
	}
	r := runCLI(t, home, "", "receive", strings.TrimSpace(s.stdout))
	if r.code != 0 {
		t.Fatalf("receive: %d %s", r.code, r.stderr)
	}
	if r.stdout != secret {
		t.Fatalf("got %q, want %q", r.stdout, secret)
	}
}

func TestSendEmptySecretFails(t *testing.T) {
	key := publicKey(t, t.TempDir())
	if r := runCLI(t, t.TempDir(), key+"\n", "send"); r.code == 0 {
		t.Fatal("send with an empty secret succeeded")
	}
}

// Files over 190 bytes used to fail; received files were world-readable and
// silently overwrote whatever was there.
func TestSendReceiveLargeFile(t *testing.T) {
	home := t.TempDir()
	key := publicKey(t, home)

	src := filepath.Join(t.TempDir(), "service-account.json")
	data := make([]byte, 64<<10)
	if _, err := rand.Read(data); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, data, 0o600); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		stdin string
		args  []string
	}{
		{"", []string{"send", "-to", key, "-file", src}},
		{src + "\n", []string{"send", "-type=file", "-to", key}}, // older spelling; path from stdin
	} {
		args := tc.args
		s := runCLI(t, t.TempDir(), tc.stdin, args...)
		if s.code != 0 {
			t.Fatalf("%v: %d %s", args, s.code, s.stderr)
		}
		msg := strings.TrimSpace(s.stdout)

		dest := t.TempDir()
		chdir(t, dest)
		r := runCLI(t, home, "", "receive", msg)
		if r.code != 0 {
			t.Fatalf("receive: %d %s", r.code, r.stderr)
		}
		saved := filepath.Join(dest, "service-account.json")
		got, err := os.ReadFile(saved)
		if err != nil {
			t.Fatalf("file not saved under its own name: %v", err)
		}
		if !bytes.Equal(got, data) {
			t.Fatal("saved file differs from the original")
		}
		if runtime.GOOS != "windows" {
			info, _ := os.Stat(saved)
			if perm := info.Mode().Perm(); perm != 0o600 {
				t.Fatalf("saved file mode = %o, want 600", perm)
			}
		}

		// A second receive must not overwrite it.
		if r := runCLI(t, home, "", "receive", msg); r.code == 0 {
			t.Fatal("receive overwrote an existing file")
		}

		// -o chooses the destination.
		out := filepath.Join(dest, "elsewhere.json")
		if r := runCLI(t, home, "", "receive", "-o", out, msg); r.code != 0 {
			t.Fatalf("receive -o: %d %s", r.code, r.stderr)
		}
		if got, _ := os.ReadFile(out); !bytes.Equal(got, data) {
			t.Fatal("receive -o wrote the wrong content")
		}
	}
}

// The sender picks the file name; it must never steer the write outside the
// receiver's chosen directory.
func TestReceiveIgnoresPathsInSenderFileName(t *testing.T) {
	home := t.TempDir()
	key := publicKey(t, home)
	msg, err := message.Seal(key, message.Payload{Type: message.TypeFile, Name: "../../escape.txt", Data: []byte("x")})
	if err != nil {
		t.Fatal(err)
	}

	root := t.TempDir()
	dest := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(dest, 0o700); err != nil {
		t.Fatal(err)
	}
	chdir(t, dest)
	if r := runCLI(t, home, "", "receive", msg); r.code != 0 {
		t.Fatalf("receive: %d %s", r.code, r.stderr)
	}
	if _, err := os.Stat(filepath.Join(dest, "escape.txt")); err != nil {
		t.Fatalf("file should land in the current directory: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "escape.txt")); err == nil {
		t.Fatal("sender-controlled name escaped the current directory")
	}
}

func TestReceiveLegacyMessageExplains(t *testing.T) {
	home := t.TempDir()
	publicKey(t, home)
	r := runCLI(t, home, "", "receive", "t:t,d:QUJD")
	if r.code == 0 || !strings.Contains(r.stderr, "older version") {
		t.Fatalf("want a clear legacy-format error, got %d %q", r.code, r.stderr)
	}
}

func TestHelpAndUnknownCommand(t *testing.T) {
	home := t.TempDir()
	if r := runCLI(t, home, ""); r.code != 0 || !strings.Contains(r.stdout, "Usage:") {
		t.Fatalf("no args should print help: %d %q", r.code, r.stdout)
	}
	if r := runCLI(t, home, "", "bogus"); r.code == 0 {
		t.Fatal("unknown command should fail")
	}
	if r := runCLI(t, home, "", "send", "-type=bogus", "-to", "x"); r.code == 0 {
		t.Fatal("bad -type should fail")
	}
}

// brokenWriter fails every write, like stdout piped into a program that
// has already exited.
type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, os.ErrClosed }

// What goes to stdout is the whole point of each command (the key, the
// message, the secret), so failing to write it must fail the command rather
// than exit 0 with nothing printed.
func TestStdoutWriteFailureFails(t *testing.T) {
	home := t.TempDir()
	key := publicKey(t, home)
	s := runCLI(t, t.TempDir(), key+"\nhunter2\n", "send")
	if s.code != 0 {
		t.Fatalf("send: %d %s", s.code, s.stderr)
	}
	msg := strings.TrimSpace(s.stdout)

	cases := []struct {
		name  string
		stdin string
		args  []string
	}{
		{"receive shows key", "", []string{"receive"}},
		{"receive prints secret", "", []string{"receive", msg}},
		{"send prints message", key + "\nhunter2\n", []string{"send"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var errOut bytes.Buffer
			h := home
			if c.args[0] == "send" {
				h = t.TempDir()
			}
			a := &app{home: h, in: strings.NewReader(c.stdin), out: brokenWriter{}, errOut: &errOut}
			if code := a.run(c.args); code == 0 {
				t.Fatalf("exit 0 though nothing could be written; stderr: %s", errOut.String())
			}
			if !strings.Contains(errOut.String(), "writing output") {
				t.Errorf("stderr should say the output could not be written, got: %s", errOut.String())
			}
		})
	}
}

// --fingerprint shows the key's fingerprint; without it, none is shown.
func TestFingerprintFlag(t *testing.T) {
	for _, args := range [][]string{{"keygen"}, {"receive", "--once"}, {"receive"}} {
		for _, show := range []bool{false, true} {
			a := args
			if show {
				a = append(append([]string{}, args...), "--fingerprint")
			}
			r := runCLI(t, t.TempDir(), "", a...)
			if r.code != 0 {
				t.Fatalf("%v: %d %s", a, r.code, r.stderr)
			}
			key := strings.TrimSpace(strings.SplitN(r.stdout, "\n", 2)[0])
			if got := strings.Contains(r.stderr, keyring.Fingerprint(key)); got != show {
				t.Errorf("%v: fingerprint shown = %v, want %v: %s", a, got, show, r.stderr)
			}
		}
	}
}
