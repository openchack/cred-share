package cli

import (
	"errors"
	"io"
	"strings"
	"testing"
)

func TestTermLinesEditing(t *testing.T) {
	tests := []struct {
		name, typed string
		want        []string // the lines read, then io.EOF
		shown       string
	}{
		{"a line", "abc\r", []string{"abc"}, "abc\r\n"},
		{"backspace", "abx\x7fc\r", []string{"abc"}, "abx\b \bc\r\n"},
		{"Ctrl-H", "abx\x08c\n", []string{"abc"}, "abx\b \bc\r\n"},
		{"backspace past the start", "\x7f\x7fa\r", []string{"a"}, "a\r\n"},
		{"backspace erases a whole character", "aé\x7f\r", []string{"a"}, "aé\b \b\r\n"},
		{"Ctrl-U", "xy\x15ab\r", []string{"ab"}, "xy\b \b\b \bab\r\n"},
		{"CR LF is one line end", "a\r\nb\r", []string{"a", "b"}, "a\r\nb\r\n"},
		{"a paste of two lines", "one\ntwo\n", []string{"one", "two"}, "one\r\ntwo\r\n"},
		{"Ctrl-D on an empty line", "\x04", nil, ""},
		{"Ctrl-D mid-line is ignored", "a\x04b\r", []string{"ab"}, "ab\r\n"},
		{"the end of input ends a line", "abc", []string{"abc"}, "abc"},
		{"a 3,000-character line", strings.Repeat("k", 3000) + "\r", []string{strings.Repeat("k", 3000)}, strings.Repeat("k", 3000) + "\r\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var shown strings.Builder
			l := &termLines{in: strings.NewReader(tt.typed), echo: &shown}
			for _, want := range tt.want {
				got, err := l.readLine(true)
				if err != nil || got != want {
					t.Fatalf("readLine = %.40q, %v; want %.40q", got, err, want)
				}
			}
			if got, err := l.readLine(true); !errors.Is(err, io.EOF) {
				t.Errorf("after the lines: %q, %v; want io.EOF", got, err)
			}
			if shown.String() != tt.shown {
				t.Errorf("shown %.80q, want %.80q", shown.String(), tt.shown)
			}
		})
	}
}

func TestTermLinesHidden(t *testing.T) {
	var shown strings.Builder
	l := &termLines{in: strings.NewReader("hunter2\x7f2\r"), echo: &shown}
	if got, err := l.readLine(false); err != nil || got != "hunter2" {
		t.Errorf("readLine = %q, %v", got, err)
	}
	if shown.Len() != 0 {
		t.Errorf("a hidden line was shown: %q", shown.String())
	}
}
