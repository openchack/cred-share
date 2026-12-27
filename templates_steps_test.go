package main

import (
	"fmt"
	"strings"

	"github.com/cucumber/godog"
)

// sendWithTemplate pipes the filled-in fields to send -template, one line
// per field in the template's order, an empty line skipping one.
func (w *world) sendWithTemplate(name string, filled map[string]string) error {
	var lines []string
	if t, ok := findTemplate(name); ok {
		for _, f := range t.Fields {
			lines = append(lines, filled[f.Label])
		}
	}
	w.msg = ""
	w.sendAs(strings.Join(lines, "\n")+"\n", "-to", w.key, "-template", name)
	return nil
}

func (w *world) sendWithTemplateTable(name string, table *godog.Table) error {
	filled := map[string]string{}
	for _, row := range table.Rows {
		if len(row.Cells) != 2 {
			return fmt.Errorf("a row needs a field and its value")
		}
		filled[row.Cells[0].Value] = row.Cells[1].Value
	}
	return w.sendWithTemplate(name, filled)
}

func (w *world) sendWithTemplateEmpty(name string) error { return w.sendWithTemplate(name, nil) }

func (w *world) askedInTurn(list string) error {
	at := 0
	for _, label := range strings.Split(list, ", ") {
		i := strings.Index(w.last.stderr[at:], label+": ")
		if i < 0 {
			return fmt.Errorf("not asked for %q (after the earlier fields): %s", label, w.last.stderr)
		}
		at += i + len(label)
	}
	return nil
}

func (w *world) noMessage() error {
	if w.msg != "" || strings.Contains(w.last.stdout, "cs1.") {
		return fmt.Errorf("a message was printed: %q", w.last.stdout)
	}
	return nil
}

func (w *world) senderSeesTemplate(name, fields string) error {
	for _, line := range strings.Split(w.last.stdout, "\n") {
		if f := strings.Fields(line); len(f) > 0 && f[0] == name {
			if !strings.Contains(line, fields) {
				return fmt.Errorf("%s is listed as %q, want its fields %q", name, line, fields)
			}
			return nil
		}
	}
	return fmt.Errorf("%s isn't listed: %s", name, w.last.stdout)
}

func initTemplateSteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the sender (?:sends|sent) with the "([^"]*)" template, filling in:$`, w.sendWithTemplateTable)
	sc.Step(`^the sender (?:sends|sent) with the "([^"]*)" template, filling in nothing$`, w.sendWithTemplateEmpty)
	sc.Step(`^the sender was asked in turn for "([^"]*)"$`, w.askedInTurn)
	sc.Step(`^the sender gets no message$`, w.noMessage)
	sc.Step(`^the sender sees "([^"]*)" with "([^"]*)"$`, w.senderSeesTemplate)
}
