package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

// The agent instructions snippet is in the README as it is in its file,
// and tells an agent the safe, non-interactive commands.
func TestAgentInstructionsSnippet(t *testing.T) {
	snippet, err := os.ReadFile("docs/agent-instructions.md")
	if err != nil {
		t.Fatal(err)
	}
	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	// A Windows checkout may have CRLF line endings.
	snippet = bytes.ReplaceAll(snippet, []byte("\r\n"), []byte("\n"))
	readme = bytes.ReplaceAll(readme, []byte("\r\n"), []byte("\n"))
	if !strings.Contains(string(readme), "```markdown\n"+string(snippet)+"```") {
		t.Error("README.md doesn't hold docs/agent-instructions.md as it is")
	}
	for _, want := range []string{"Never print a secret", "`cat`", "receive --once", "receive -o PATH MESSAGE", "run --env NAME MESSAGE -- COMMAND", "send -to NAME -file PATH", "non-interactive", "fingerprint"} {
		if !strings.Contains(string(snippet), want) {
			t.Errorf("the snippet doesn't say %q", want)
		}
	}
	for _, want := range []string{"## With AI agents", "What it protects, and what it doesn't", "~/.cred-share"} {
		if !strings.Contains(string(readme), want) {
			t.Errorf("README.md doesn't say %q", want)
		}
	}
}
