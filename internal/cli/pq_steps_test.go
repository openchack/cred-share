package cli

import (
	"fmt"
	"strings"

	"github.com/cucumber/godog"
)

func (w *world) sharesOncePQKey() error {
	r := w.run(w.receiver, "", "receive", "--once", "--pq")
	if err := w.ok(); err != nil {
		return err
	}
	w.key = strings.TrimSpace(r.stdout)
	if !strings.HasPrefix(w.key, "age1pq1") {
		return fmt.Errorf("not a post-quantum key: %.20q", w.key)
	}
	return nil
}

// keyWrapped splits the shared key into lines of n characters, as a chat
// client might, so the sender pastes it across several lines.
func (w *world) keyWrapped(n int) error {
	var b strings.Builder
	for i := 0; i < len(w.key); i += n {
		b.WriteString(w.key[i:min(i+n, len(w.key))])
		b.WriteString("\n")
	}
	w.key = strings.TrimSuffix(b.String(), "\n")
	return nil
}

func (w *world) hasPQKey() error {
	r := w.run(w.receiver, "", "keygen", "--pq")
	if err := w.ok(); err != nil {
		return err
	}
	if !strings.HasPrefix(r.stdout, "age1pq1") {
		return fmt.Errorf("not a post-quantum key: %.20q", r.stdout)
	}
	return nil
}

func (w *world) sharesOnceClassicKey() error {
	r := w.run(w.receiver, "", "receive", "--once", "--classic")
	if err := w.ok(); err != nil {
		return err
	}
	w.key = strings.TrimSpace(r.stdout)
	return nil
}

func (w *world) hasClassicKey() error {
	w.run(w.receiver, "", "keygen", "--classic")
	return w.ok()
}

// classicKey checks key is a classic X25519 public key: age1..., 62
// characters, not post-quantum.
func classicKey(key string) error {
	if !strings.HasPrefix(key, "age1") || strings.HasPrefix(key, "age1pq1") || len(key) != 62 {
		return fmt.Errorf("not a 62-character classic key: %.80q (%d characters)", key, len(key))
	}
	return nil
}

func startsWith(what, key, prefix string) error {
	if !strings.HasPrefix(key, prefix) {
		return fmt.Errorf("%s doesn't start with %q: %.80q", what, prefix, key)
	}
	return nil
}

// resultKey is the public key in the public_key tool's text: the line
// after "...public key...:".
func (w *world) resultKey() (string, error) {
	text, isErr, err := w.toolResult()
	if err != nil {
		return "", err
	}
	lines := strings.Split(text, "\n")
	if isErr || len(lines) < 2 {
		return "", fmt.Errorf("no key in the result: %q", text)
	}
	return lines[1], nil
}

func initPQSteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the receiver has an everyday classic key$`, w.hasClassicKey)
	sc.Step(`^the receiver shares a one-time classic key with the sender$`, w.sharesOnceClassicKey)
	sc.Step(`^the receiver's agent calls "public_key" for a one-time classic key$`, func() error {
		return w.callTool(w.receiver, "public_key", map[string]any{"one_time": true, "post_quantum": false})
	})
	sc.Step(`^the receiver's public key starts with "([^"]*)"$`, func(prefix string) error {
		if len(w.keys) == 0 {
			return fmt.Errorf("the receiver has shown no public key")
		}
		return startsWith("the receiver's public key", w.keys[len(w.keys)-1], prefix)
	})
	sc.Step(`^the shared key starts with "([^"]*)"$`, func(prefix string) error {
		return startsWith("the shared key", w.key, prefix)
	})
	sc.Step(`^the key in the result starts with "([^"]*)"$`, func(prefix string) error {
		key, err := w.resultKey()
		if err != nil {
			return err
		}
		return startsWith("the key in the result", key, prefix)
	})
	sc.Step(`^the printed key is a 62-character classic key$`, func() error { return classicKey(strings.TrimSpace(w.last.stdout)) })
	sc.Step(`^the shared key is a 62-character classic key$`, func() error { return classicKey(w.key) })
	sc.Step(`^the key in the result is a 62-character classic key$`, func() error {
		key, err := w.resultKey()
		if err != nil {
			return err
		}
		return classicKey(key)
	})
	sc.Step(`^the receiver has an everyday post-quantum key$`, w.hasPQKey)
	sc.Step(`^the receiver shares a one-time post-quantum key with the sender$`, w.sharesOncePQKey)
	sc.Step(`^the chat wrapped the key every (\d+) characters$`, w.keyWrapped)
}
