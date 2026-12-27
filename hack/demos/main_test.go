package main

import (
	"encoding/xml"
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
