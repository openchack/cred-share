package main

import (
	"strings"
	"testing"
)

// At a terminal, a template's secret fields are read hidden, and never shown.
func TestTemplateHidesSecretFields(t *testing.T) {
	receiver, sender := t.TempDir(), t.TempDir()
	key := publicKey(t, receiver)
	// db: DB URL, Host, Port, Database, Username typed; Password hidden.
	s := runTTY(t, sender, "postgres://db/orders\n\n\n\napp\n", "hunter2", nil, "send", "-to", key, "-template", "db")
	if s.code != 0 {
		t.Fatalf("send: %s", s.stderr)
	}
	if !strings.Contains(s.stderr, "Password (input hidden): ") || !strings.Contains(s.stderr, "press Enter to skip") {
		t.Errorf("prompts: %s", s.stderr)
	}
	if strings.Contains(s.stdout+s.stderr, "hunter2") {
		t.Fatal("the password was shown")
	}
	r := runCLI(t, receiver, "", "receive", strings.TrimSpace(s.stdout))
	if want := "DB URL: postgres://db/orders\nUsername: app\nPassword: hunter2\n"; r.stdout != want {
		t.Errorf("received %q, want %q", r.stdout, want)
	}
}

func TestTemplateRefusesFiles(t *testing.T) {
	for _, args := range [][]string{{"-file", "x"}, {"-type", "file"}} {
		r := runCLI(t, t.TempDir(), "", append([]string{"send", "-template", "db"}, args...)...)
		if r.code == 0 || !strings.Contains(r.stderr, "can't be used with -file") {
			t.Errorf("%v: %d %s", args, r.code, r.stderr)
		}
	}
}

func TestTemplateMissingKeyFile(t *testing.T) {
	key := publicKey(t, t.TempDir())
	r := runCLI(t, t.TempDir(), "h\n\nno-such-file\n", "send", "-to", key, "-template", "ssh")
	if r.code == 0 || !strings.Contains(r.stderr, "reading Private key file") {
		t.Errorf("%d %s", r.code, r.stderr)
	}
}

func TestEveryTemplateFieldIsLabelled(t *testing.T) {
	seen := map[string]bool{}
	for _, tm := range templates {
		if seen[tm.Name] || len(tm.Fields) == 0 {
			t.Errorf("template %q is repeated or empty", tm.Name)
		}
		seen[tm.Name] = true
		for _, f := range tm.Fields {
			if f.Label == "" || strings.Contains(f.Label, ":") {
				t.Errorf("%s has a bad label %q", tm.Name, f.Label)
			}
		}
	}
}
