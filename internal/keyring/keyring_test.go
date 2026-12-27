package keyring

import (
	"strings"
	"testing"
)

func TestPQKeyLen(t *testing.T) {
	id, _, err := NewKey(true)
	if err != nil {
		t.Fatal(err)
	}
	if len(id.Public) != PQKeyLen || !strings.HasPrefix(id.Public, "age1pq1") {
		t.Errorf("a post-quantum key is %d characters, %.10q; PQKeyLen is %d", len(id.Public), id.Public, PQKeyLen)
	}
}

func TestParseRecipientIgnoresWhitespace(t *testing.T) {
	for _, pq := range []bool{false, true} {
		id, _, err := NewKey(pq)
		if err != nil {
			t.Fatal(err)
		}
		wrapped := " " + id.Public[:30] + "\n" + id.Public[30:50] + "\t\r\n" + id.Public[50:] + "\n"
		if _, got, err := ParseRecipient(wrapped); err != nil || got != id.Public {
			t.Errorf("pq=%v: %v, %q", pq, err, got)
		}
	}
	if _, _, err := ParseRecipient("age1pq1nonsense"); err == nil {
		t.Error("a broken post-quantum key parsed")
	}
}

func TestBrokenKeyFile(t *testing.T) {
	if _, err := ParseIdentity(strings.NewReader("# only a comment\n"), "x"); err == nil {
		t.Error("an empty key file parsed")
	}
}
