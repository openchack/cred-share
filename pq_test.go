package main

import (
	"strings"
	"testing"
)

func TestPQKeyLen(t *testing.T) {
	id, _, err := newKey(true)
	if err != nil {
		t.Fatal(err)
	}
	if len(id.Public) != pqKeyLen || !strings.HasPrefix(id.Public, "age1pq1") {
		t.Errorf("a post-quantum key is %d characters, %.10q; pqKeyLen is %d", len(id.Public), id.Public, pqKeyLen)
	}
}

func TestParseRecipientIgnoresWhitespace(t *testing.T) {
	for _, pq := range []bool{false, true} {
		id, _, err := newKey(pq)
		if err != nil {
			t.Fatal(err)
		}
		wrapped := " " + id.Public[:30] + "\n" + id.Public[30:50] + "\t\r\n" + id.Public[50:] + "\n"
		if _, got, err := parseRecipient(wrapped); err != nil || got != id.Public {
			t.Errorf("pq=%v: %v, %q", pq, err, got)
		}
	}
	if _, _, err := parseRecipient("age1pq1nonsense"); err == nil {
		t.Error("a broken post-quantum key parsed")
	}
}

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

func TestBrokenKeyFile(t *testing.T) {
	if _, err := parseKeyFile(strings.NewReader("# only a comment\n"), "x"); err == nil {
		t.Error("an empty key file parsed")
	}
}
