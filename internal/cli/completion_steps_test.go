package cli

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/cucumber/godog"
	"github.com/openchack/cred-share/v2/internal/contact"
)

// completionCheck is an update check that is due, with a client that
// counts its requests and never reaches the network.
type completionCheck struct{ requests atomic.Int32 }

func (c *completionCheck) RoundTrip(*http.Request) (*http.Response, error) {
	c.requests.Add(1)
	return nil, errors.New("no network in tests")
}

func (w *world) scriptPrintedFor(shell string) error {
	if err := w.ok(); err != nil {
		return err
	}
	out := w.last.stdout
	if !strings.Contains(out, "cred-share __complete") {
		return fmt.Errorf("the %s script doesn't call cred-share __complete:\n%s", shell, out)
	}
	marker := map[string]string{"bash": "complete -o default -F", "zsh": "#compdef cred-share", "fish": "complete -c cred-share"}[shell]
	if !strings.Contains(out, marker) {
		return fmt.Errorf("the %s script lacks %q:\n%s", shell, marker, out)
	}
	return nil
}

func (w *world) toldKnownShells() error {
	if w.last.code == 0 {
		return errors.New("an unknown shell should fail")
	}
	for _, s := range []string{"bash", "zsh", "fish"} {
		if !strings.Contains(w.last.stderr, s) {
			return fmt.Errorf("not told about %s: %s", s, w.last.stderr)
		}
	}
	return nil
}

// senderCompletes asks for the candidates for line, as the shell would on
// Tab: the words after "cred-share", the last one being under the cursor
// (empty after a trailing space).
func (w *world) senderCompletes(line string) error {
	if err := w.people(); err != nil {
		return err
	}
	words := strings.Fields(strings.TrimPrefix(line, "cred-share"))
	if strings.HasSuffix(line, " ") {
		words = append(words, "")
	}
	w.run(w.sender, "", append([]string{completeCommand}, words...)...)
	return w.ok()
}

// completion is the last __complete answer: its candidates and directive.
func (w *world) completion() (values []string, descriptions map[string]string, directive string) {
	lines := strings.Split(strings.TrimRight(w.last.stdout, "\n"), "\n")
	directive = lines[len(lines)-1]
	descriptions = map[string]string{}
	for _, l := range lines[:len(lines)-1] {
		v, d, _ := strings.Cut(l, "\t")
		values = append(values, v)
		descriptions[v] = d
	}
	return values, descriptions, directive
}

func list(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ", ")
}

func (w *world) candidatesAre(want string) error {
	got, _, _ := w.completion()
	if !slices.Equal(got, list(want)) {
		return fmt.Errorf("candidates %q, want %q", got, list(want))
	}
	return nil
}

func (w *world) candidatesInclude(want string) error {
	got, _, _ := w.completion()
	for _, v := range list(want) {
		if !slices.Contains(got, v) {
			return fmt.Errorf("candidates %q lack %q", got, v)
		}
	}
	return nil
}

func (w *world) candidateDescribed(value, description string) error {
	_, d, _ := w.completion()
	if got, ok := d[value]; !ok || got != description {
		return fmt.Errorf("%s is described as %q, want %q", value, got, description)
	}
	return nil
}

func (w *world) shellCompletesFiles() error {
	if _, _, directive := w.completion(); directive != directiveFiles {
		return fmt.Errorf("directive %q, want %q", directive, directiveFiles)
	}
	return nil
}

func (w *world) updateCheckIsDue() error {
	w.check = &completionCheck{}
	w.upd = &updater{current: "2.0.0", errTTY: true, now: time.Now, apiURL: "https://example.invalid/latest", client: &http.Client{Transport: w.check}}
	return nil
}

func (w *world) noUpdateCheckRan() error {
	// app.run waits for a check it started before returning, so any
	// request would already be counted.
	if n := w.check.requests.Load(); n != 0 {
		return fmt.Errorf("completing made %d update request(s)", n)
	}
	return nil
}

func (w *world) contactsDamaged() error {
	if err := w.people(); err != nil {
		return err
	}
	if err := os.MkdirAll(contact.Path(w.sender.home), 0o700); err != nil { // a directory where the file should be
		return err
	}
	return nil
}

func (w *world) nothingOnStderr() error {
	if w.last.stderr != "" {
		return fmt.Errorf("stderr: %q", w.last.stderr)
	}
	return nil
}

func initCompletionSteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the script is printed for (\w+), calling "cred-share __complete"$`, w.scriptPrintedFor)
	sc.Step(`^the sender is told the shells it knows: bash, zsh and fish$`, w.toldKnownShells)
	sc.Step(`^the sender completes "([^"]*)"$`, w.senderCompletes)
	sc.Step(`^the candidates are "([^"]*)"$`, w.candidatesAre)
	sc.Step(`^the candidates include "([^"]*)"$`, w.candidatesInclude)
	sc.Step(`^the candidate "([^"]*)" is described as "([^"]*)"$`, w.candidateDescribed)
	sc.Step(`^the shell is told to complete file names$`, w.shellCompletesFiles)
	sc.Step(`^an update check is due$`, w.updateCheckIsDue)
	sc.Step(`^no update check ran$`, w.noUpdateCheckRan)
	sc.Step(`^the sender's contacts file is damaged$`, w.contactsDamaged)
	sc.Step(`^nothing is written to stderr$`, w.nothingOnStderr)
}
