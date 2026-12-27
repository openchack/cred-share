package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// field is one value a template asks for.
type field struct {
	Label  string
	Hidden bool // a secret: not echoed as it's typed
	File   bool // asks for a path; the file's contents are sent
}

// template is a common kind of secret, sent as its fields, labelled.
type template struct {
	Name   string
	Fields []field
}

// sentLabel is how a field is labelled in the message: a file field sends
// the file, so "Private key file" arrives as "Private key".
func (f field) sentLabel() string { return strings.TrimSuffix(f.Label, " file") }

var templates = []template{
	{"db", []field{{Label: "DB URL"}, {Label: "Host"}, {Label: "Port"}, {Label: "Database"}, {Label: "Username"}, {Label: "Password", Hidden: true}}},
	{"userpass", []field{{Label: "URL"}, {Label: "Username"}, {Label: "Password", Hidden: true}}},
	{"api", []field{{Label: "URL"}, {Label: "API key", Hidden: true}, {Label: "API secret", Hidden: true}}},
	{"aws", []field{{Label: "Access key ID"}, {Label: "Secret access key", Hidden: true}, {Label: "Region"}}},
	{"oauth", []field{{Label: "Client ID"}, {Label: "Client secret", Hidden: true}, {Label: "Token URL"}, {Label: "Scopes"}}},
	{"ssh", []field{{Label: "Host"}, {Label: "Username"}, {Label: "Private key file", File: true}, {Label: "Passphrase", Hidden: true}}},
}

func findTemplate(name string) (template, bool) {
	for _, t := range templates {
		if t.Name == name {
			return t, true
		}
	}
	return template{}, false
}

func templateNames() string {
	names := make([]string, len(templates))
	for i, t := range templates {
		names[i] = t.Name
	}
	return strings.Join(names, ", ")
}

func (t template) labels() string {
	labels := make([]string, len(t.Fields))
	for i, f := range t.Fields {
		labels[i] = f.Label
	}
	return strings.Join(labels, ", ")
}

// templates lists the templates with their fields.
func (a *app) templates(args []string) int {
	fs := a.flags("templates")
	if code, ok := a.parseFlags(fs, args); !ok {
		return code
	}
	var b strings.Builder
	for _, t := range templates {
		fmt.Fprintf(&b, "%-9s %s\n", t.Name, t.labels())
	}
	b.WriteString("\nSend one with: cred-share send RECEIVER -t NAME. Every field is optional.\n")
	return a.emit([]byte(b.String()))
}

// fillTemplate asks for each of t's fields in turn and returns the filled
// ones as labelled lines. At a terminal, secret fields are hidden; piped,
// the fields are read one per line, an empty line skipping one.
func (a *app) fillTemplate(t template) ([]byte, error) {
	if a.tty {
		fmt.Fprintf(a.errOut, "Fill in the %s fields; press Enter to skip one.\n", t.Name)
	}
	var b bytes.Buffer
	for _, f := range t.Fields {
		value, err := a.readField(f)
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", f.Label, err)
		}
		if strings.TrimSpace(value) == "" {
			continue
		}
		if f.File {
			// #nosec G304 -- the sender names a file of their own to send
			data, err := os.ReadFile(strings.TrimSpace(value))
			if err != nil {
				return nil, fmt.Errorf("reading %s: %w", f.Label, err)
			}
			value = string(data)
		}
		value = strings.TrimRight(value, "\r\n")
		if strings.Contains(value, "\n") {
			fmt.Fprintf(&b, "%s:\n%s\n", f.sentLabel(), value)
		} else {
			fmt.Fprintf(&b, "%s: %s\n", f.sentLabel(), value)
		}
	}
	if b.Len() == 0 {
		return nil, errors.New("no fields were filled in, so there's nothing to send")
	}
	return b.Bytes(), nil
}

func (a *app) readField(f field) (string, error) {
	if f.Hidden && a.tty {
		fmt.Fprintf(a.errOut, "%s (input hidden): ", f.Label)
		v, err := a.readHidden()
		return string(v), err
	}
	line, err := a.readLine(f.Label + ": ")
	if errors.Is(err, io.EOF) {
		return "", nil // fewer lines piped than fields: the rest are skipped
	}
	return line, err
}
