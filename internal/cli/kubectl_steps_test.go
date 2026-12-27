package cli

import (
	"fmt"
	"strings"

	"github.com/cucumber/godog"
)

// commandWords splits a command from a feature file into arguments, with
// KEY, OTHER_KEY and MESSAGE standing for the receiver's public key,
// someone else's, and the message in the chat.
func (w *world) commandWords(command string) []string {
	args := strings.Fields(command)
	for i, a := range args {
		switch a {
		case "KEY":
			args[i] = w.key
		case "OTHER_KEY":
			args[i] = w.otherKey
		case "MESSAGE":
			args[i] = w.msg
		}
	}
	return args
}

func (w *world) senderRunsWithSecret(command, secret string) error {
	w.msg = ""
	r := w.run(w.sender, secret, w.commandWords(command)...)
	if r.code == 0 {
		w.msg = strings.TrimSpace(r.stdout)
	}
	return nil // a failure is checked by a later step
}

func (w *world) makkuSendsArg(target, secret string) error {
	if err := w.people(); err != nil {
		return err
	}
	w.sendAs(secret, strings.Fields(target)...)
	return nil
}

// someoneElseOpensTheirs is someone else, with the key they already
// have, opening the message.
func (w *world) someoneElseOpensTheirs() error {
	w.run(w.someone, w.msg, "receive")
	return nil
}

func (w *world) outputShows(s string) error {
	if out := w.last.stdout + w.last.stderr; !strings.Contains(out, s) {
		return fmt.Errorf("the output doesn't show %q:\n%s", s, out)
	}
	return nil
}

func (w *world) outputLacks(s string) error {
	if out := w.last.stdout + w.last.stderr; strings.Contains(out, s) {
		return fmt.Errorf("the output shows %q:\n%s", s, out)
	}
	return nil
}

func (w *world) receiverSecretContains(s string) error {
	if err := w.ok(); err != nil {
		return err
	}
	if !strings.Contains(w.last.stdout, s) {
		return fmt.Errorf("the receiver's secret doesn't contain %q: %q", s, w.last.stdout)
	}
	return nil
}

func initKubectlSteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the sender runs "([^"]*)" with the secret "([^"]*)"$`, w.senderRunsWithSecret)
	sc.Step(`^Makku runs "cred-share send ([^-"][^"]*)" with the secret "([^"]*)"$`, w.makkuSendsArg)
	sc.Step(`^the output shows "((?:[^"\\]|\\.)*)"$`, func(s string) error { return w.outputShows(strings.ReplaceAll(s, `\"`, `"`)) })
	sc.Step(`^someone else opens the message$`, w.someoneElseOpensTheirs)
	sc.Step(`^the output does not show "([^"]*)"$`, w.outputLacks)
	sc.Step(`^the receiver's secret contains "([^"]*)"$`, w.receiverSecretContains)
}
