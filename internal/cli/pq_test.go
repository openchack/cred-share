package cli

import (
	"strings"
	"testing"
)

func TestReceivePQNeedsOnce(t *testing.T) {
	if r := runCLI(t, t.TempDir(), "", "receive", "--pq"); r.code == 0 || !strings.Contains(r.stderr, "keygen --pq") {
		t.Errorf("%d %s", r.code, r.stderr)
	}
}

func TestMCPPostQuantumKey(t *testing.T) {
	out := mcpLines(t, t.TempDir(),
		call(1, "public_key", `{"one_time":true,"post_quantum":true}`),
		call(2, "public_key", `{"post_quantum":true}`),
	)
	if text, isErr := toolText(out[0]); isErr || !strings.Contains(text, "age1pq1") {
		t.Errorf("one-time post-quantum key: %.80q", text)
	}
	if text, isErr := toolText(out[1]); !isErr || !strings.Contains(text, "one_time") {
		t.Errorf("post_quantum without one_time: %q", text)
	}
}
