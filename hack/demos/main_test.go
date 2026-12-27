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
		sendSaved:  []string{"Saved as thakku. Next time: cred-share send -to thakku"},
		sendByName: "Receiver key fingerprint: " + fp + "  (saved as thakku)",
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
	for _, want := range []string{"cred-share send -save thakku", "cred-share send -to thakku", "Next day", "(saved as thakku)", "prefers-reduced-motion"} {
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
		"cred-share send -save thakku":     {"cred", "-share", " send", " -save", " thakku"},
		"Hey Makku, could you send me":     {"Hey", " Makku,", " could", " you", " send", " me"},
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

// Each person types in their own message box, on their own screen: Thakku
// never types Makku's words, nor Makku Thakku's (issue #15).
func TestEachPersonTypesInTheirOwnBox(t *testing.T) {
	svg := render(fakeRecording())
	box := func(who string) string {
		i := strings.Index(svg, `class="composer" data-who="`+who+`"`)
		if i < 0 {
			t.Fatalf("no message box for %s", who)
		}
		b := svg[i:]
		return b[:strings.Index(b, "<!-- end composer -->")]
	}
	thakku, makku := box("Thakku"), box("Makku")
	for _, w := range []string{">Hey<", "> password?<", ">Got<"} {
		if !strings.Contains(thakku, w) {
			t.Errorf("Thakku's box doesn't type %q", w)
		}
		if strings.Contains(makku, w) {
			t.Errorf("Makku's box types Thakku's %q", w)
		}
	}
	for _, w := range []string{">Sure,<", "> ciphertext.<"} {
		if !strings.Contains(makku, w) {
			t.Errorf("Makku's box doesn't type %q", w)
		}
		if strings.Contains(thakku, w) {
			t.Errorf("Thakku's box types Makku's %q", w)
		}
	}
}

// A message sent shows in both chats, and the chat is between two people,
// not a channel.
func TestBothChatsShowEveryMessage(t *testing.T) {
	svg := render(fakeRecording())
	if n := strings.Count(svg, ">Got it, thanks!<"); n != 2 {
		t.Errorf("Got it, thanks! shows %d times, want once in each chat", n)
	}
	if strings.Contains(svg, "team-platform") || strings.Contains(svg, "># ") {
		t.Error("the chat is shown as a channel")
	}
}

// The demo plays about 3 times as long as it did: 42 seconds (issue #15).
func TestDemoPlaysThreeTimesSlower(t *testing.T) {
	svg := render(fakeRecording())
	m := regexp.MustCompile(`animation:k\d+ ([0-9.]+)s`).FindStringSubmatch(svg)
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

// While one person types, the other's screen says so, by their name at
// the top of the chat.
func TestTheOtherScreenShowsTyping(t *testing.T) {
	svg := render(fakeRecording())
	for who, n := range map[string]int{"thakku": 5, "makku": 3} {
		// Thakku types five messages, Makku three; each shows on the other's screen.
		got := strings.Count(svg, `class="typing-`+who+` `)
		if got != n {
			t.Errorf("%s typing shows %d times on the other screen, want %d", who, got, n)
		}
	}
}

// While one person types, the other's chat already holds an empty bubble
// for the message to come, with dots, where it will appear.
func TestTheOtherChatHoldsATypingBubble(t *testing.T) {
	svg := render(fakeRecording())
	// Thakku sends five messages and a key; Makku three and two encrypted ones.
	for view, n := range map[string]int{"makku": 6, "thakku": 5} {
		if got := strings.Count(svg, `class="typing-bubble-`+view+` `); got != n {
			t.Errorf("%s's chat holds %d typing bubbles, want %d", view, got, n)
		}
	}
}
