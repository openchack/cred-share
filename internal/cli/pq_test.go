package cli

import (
	"strings"
	"testing"
)

func TestReceivePQNeedsOnce(t *testing.T) {
	for _, flag := range []string{"--pq", "--classic"} {
		r := runCLI(t, t.TempDir(), "", "receive", flag)
		if r.code == 0 || !strings.Contains(r.stderr, "--once") || !strings.Contains(r.stderr, "keygen") {
			t.Errorf("receive %s: %d %s", flag, r.code, r.stderr)
		}
	}
}

func TestReceiveOncePQAndClassic(t *testing.T) {
	r := runCLI(t, t.TempDir(), "", "receive", "--once", "--pq", "--classic")
	if r.code == 0 || !strings.Contains(r.stderr, "choose one") {
		t.Errorf("%d %s", r.code, r.stderr)
	}
}

func TestMCPPostQuantumKey(t *testing.T) {
	out := mcpLines(t, t.TempDir(),
		call(1, "public_key", `{"one_time":true,"post_quantum":true}`),
		call(2, "public_key", `{"post_quantum":true}`),
		call(3, "public_key", `{"one_time":true}`),
		call(4, "public_key", `{"post_quantum":false}`),
		call(5, "public_key", `{}`),
	)
	if text, isErr := toolText(out[0]); isErr || !strings.Contains(text, "age1pq1") {
		t.Errorf("one-time post-quantum key: %.80q", text)
	}
	for _, i := range []int{1, 3} {
		if text, isErr := toolText(out[i]); !isErr || !strings.Contains(text, "one_time") {
			t.Errorf("post_quantum without one_time: %q", text)
		}
	}
	if text, isErr := toolText(out[2]); isErr || !strings.Contains(text, "age1pq1") {
		t.Errorf("one-time key, post-quantum by default: %.80q", text)
	}
	if text, isErr := toolText(out[4]); isErr || !strings.Contains(text, "age1pq1") {
		t.Errorf("everyday key made on first use, post-quantum by default: %.80q", text)
	}
}
