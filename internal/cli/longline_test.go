package cli

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/openchack/cred-share/v2/internal/keyring"
)

// termSession is cred-share run in a real terminal, through script(1): what
// it prints, and a way to type into it.
type termSession struct {
	t    *testing.T
	cmd  *exec.Cmd
	in   io.WriteCloser
	mu   sync.Mutex
	out  bytes.Buffer
	done chan struct{}
}

func startTerm(t *testing.T, home string, args ...string) *termSession {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("script(1) is for Unix")
	}
	script, err := exec.LookPath("script")
	if err != nil {
		t.Skip("no script(1) on this machine")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	argv := append([]string{"-q", "/dev/null", self}, args...)
	if runtime.GOOS == "linux" { // util-linux script takes one shell command
		quoted := []string{shellQuote(self)}
		for _, a := range args {
			quoted = append(quoted, shellQuote(a))
		}
		argv = []string{"-qec", strings.Join(quoted, " "), "/dev/null"}
	}
	cmd := exec.Command(script, argv...) // #nosec G204 -- this test binary, our arguments
	cmd.Env = append(os.Environ(), asCLIEnv+"=1", "HOME="+home, noUpdateCheckEnv+"=1")
	cmd.Dir = home
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	s := &termSession{t: t, cmd: cmd, in: in, done: make(chan struct{})}
	go func() {
		b := make([]byte, 4096)
		for {
			n, err := out.Read(b)
			s.mu.Lock()
			s.out.Write(b[:n])
			s.mu.Unlock()
			if err != nil {
				close(s.done)
				return
			}
		}
	}()
	t.Cleanup(func() {
		_ = in.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	return s
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func (s *termSession) output() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.out.String()
}

// waitFor waits until the terminal shows want, failing the test after a
// while: a line the terminal cut short never ends, so the prompt after it
// never comes.
func (s *termSession) waitFor(want string) {
	s.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !strings.Contains(s.output(), want) {
		if time.Now().After(deadline) {
			s.t.Fatalf("waited for %q; the terminal shows (%d bytes): %.300q", want, len(s.output()), s.output())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// typeLine types line, then Enter, as one write: a paste.
func (s *termSession) typeLine(line string) {
	s.t.Helper()
	if _, err := io.WriteString(s.in, line+"\r"); err != nil {
		s.t.Fatal(err)
	}
}

func (s *termSession) wait() string {
	s.t.Helper()
	select {
	case <-s.done:
	case <-time.After(10 * time.Second):
		s.t.Fatalf("still running; the terminal shows: %.300q", s.output())
	}
	_ = s.cmd.Wait()
	return s.output()
}

var cs1RE = regexp.MustCompile(`cs1\.[A-Za-z0-9_-]+`)

// A post-quantum key is 1,959 characters and a message to one is longer.
// In canonical mode macOS takes at most 1,024 characters a line, so pasting
// either at a prompt must still work, and so must a long hidden secret.
func TestTerminalTakesLongLines(t *testing.T) {
	receiver, sender := t.TempDir(), t.TempDir()
	id, err := keyring.Generate(receiver, false, true)
	if err != nil {
		t.Fatal(err)
	}
	secret := strings.Repeat("s3cr3t-", 215) // 1,505 characters

	send := startTerm(t, sender, "send")
	send.waitFor("Receiver's public key, or a saved name: ")
	send.typeLine(id.Public)
	send.waitFor("Secret (input hidden): ")
	send.typeLine(secret)
	out := send.wait()
	if strings.Contains(out, secret) {
		t.Fatal("the hidden secret was echoed")
	}
	msg := cs1RE.FindString(out)
	if len(msg) < 1500 {
		t.Fatalf("no message to a post-quantum key in: %.300q", out)
	}

	recv := startTerm(t, receiver, "receive")
	recv.waitFor("Paste the message from the sender, or press Enter to quit: ")
	recv.typeLine(msg)
	if got := recv.wait(); !strings.Contains(got, secret) {
		t.Errorf("the receiver doesn't see the secret: %.300q", got)
	}
}
