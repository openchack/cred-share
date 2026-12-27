package main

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

func initPQSteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the receiver has an everyday post-quantum key$`, w.hasPQKey)
	sc.Step(`^the receiver shares a one-time post-quantum key with the sender$`, w.sharesOncePQKey)
	sc.Step(`^the chat wrapped the key every (\d+) characters$`, w.keyWrapped)
}
