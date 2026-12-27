package main

import (
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"strings"
	"testing"
)

func fakeRecording() recording {
	key := "age1" + strings.Repeat("q", 58)
	fp := "1a2b-3c4d-5e6f-7a8b"
	return recording{
		key: key, fingerprint: fp,
		msg1: "cs1." + strings.Repeat("A", 400), msg2: "cs1." + strings.Repeat("B", 400),
		sendSaved:  []string{"Saved as alice. Next time: cred-share send -to alice"},
		sendByName: "Receiver key fingerprint: " + fp + "  (saved as alice)",
	}
}

func TestDemoIsWellFormedSVG(t *testing.T) {
	d := xml.NewDecoder(strings.NewReader(render(fakeRecording())))
	for {
		_, err := d.Token()
		if err == io.EOF {
			return
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

// Every animated class needs its CSS rule, or it shows for the whole loop.
func TestEveryAnimatedClassHasARule(t *testing.T) {
	svg := render(fakeRecording())
	style := svg[strings.Index(svg, "<style>"):strings.Index(svg, "</style>")]
	for _, m := range regexp.MustCompile(`class="(?:ui )?([am]\d+)"`).FindAllStringSubmatch(svg, -1) {
		if !strings.Contains(style, "."+m[1]+"{") {
			t.Errorf("class %s has no CSS rule", m[1])
		}
	}
}

func TestDemoShowsTheSavedContactFlow(t *testing.T) {
	svg := render(fakeRecording())
	for _, want := range []string{"cred-share send -save alice", "cred-share send -to alice", "Next day", "(saved as alice)", "prefers-reduced-motion"} {
		if !strings.Contains(svg, want) {
			t.Errorf("demo lacks %q", want)
		}
	}
}

func TestWrapWordsFitsTheTerminal(t *testing.T) {
	for _, l := range wrapWords(strings.Repeat("word ", 40)) {
		if len(l) > cols {
			t.Errorf("line of %d > %d columns: %q", len(l), cols, l)
		}
	}
	if got := short("abcdef", 4); got != "abc…" {
		t.Errorf("short = %q", got)
	}
}

// Text is typed the way a person types it: a word at a time, a long word
// in pieces at its punctuation (issue #15).
func TestTypingChunks(t *testing.T) {
	cases := map[string][]string{
		"cred-share send -save alice":      {"cred", "-share", " send", " -save", " alice"},
		"Hey Bob, could you send me":       {"Hey", " Bob,", " could", " you", " send", " me"},
		"the staging DB password?":         {"the", " staging", " DB", " password?"},
		"cred-share receive cs1.YWdlLWVu…": {"cred", "-share", " receive", " cs1", ".YWdlLWVu…"},
	}
	for in, want := range cases {
		got := typingChunks(in)
		if strings.Join(got, "") != in {
			t.Errorf("typingChunks(%q) = %q, which doesn't join back to the input", in, got)
		}
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("typingChunks(%q) = %q, want %q", in, got, want)
		}
	}
}

// Chat messages are typed into the message box, a chunk at a time, before
// they post (issue #15).
func TestChatMessagesAreTypedInTheMessageBox(t *testing.T) {
	svg := render(fakeRecording())
	box := svg[strings.Index(svg, `class="composer"`):]
	box = box[:strings.Index(box, `transform="translate(0 `)] // the terminals, after it
	for _, word := range []string{">Hey<", "> Bob,<", "> password?<", "> ciphertext.<"} {
		if !strings.Contains(box, word) {
			t.Errorf("message box doesn't type %q", word)
		}
	}
}

// The demo plays about 3 times as long as it did: 42 seconds (issue #15).
func TestDemoPlaysThreeTimesSlower(t *testing.T) {
	svg := render(fakeRecording())
	m := regexp.MustCompile(`animation:\w+ ([0-9.]+)s`).FindStringSubmatch(svg)
	if m == nil {
		t.Fatal("no animation")
	}
	var total float64
	if _, err := fmt.Sscan(m[1], &total); err != nil {
		t.Fatal(err)
	}
	if r := total / 42; r < 2.7 || r > 3.8 {
		t.Errorf("loop %.1fs, %.1f times the old 42s; want about 3 times", total, r)
	}
}
