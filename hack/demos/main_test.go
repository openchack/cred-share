package main

import (
	"encoding/xml"
	"io"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func fakeRecording() recording {
	return recording{
		key:  "age1pq1" + strings.Repeat("q", 1952), // post-quantum, 1,959 characters
		msg1: "cs1." + strings.Repeat("A", 400),
		msg2: "cs1." + strings.Repeat("B", 400),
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
	for _, m := range regexp.MustCompile(`class="(?:ui )?([ac]\d+)"`).FindAllStringSubmatch(svg, -1) {
		if !strings.Contains(style, "."+m[1]+"{") {
			t.Errorf("class %s has no CSS rule", m[1])
		}
	}
}

func TestDemoShowsBothExchanges(t *testing.T) {
	svg := render(fakeRecording())
	for _, want := range []string{
		"cred-share receive",
		"Your public key (send it to the sender):",
		"Paste the message from the sender, or press Enter to quit: ",
		"cred-share send --save thakku",
		"Receiver&#39;s public key, or a saved name: ",
		"Secret (input hidden):",
		"Saved as thakku. Next time: cred-share send thakku",
		"Decrypted secret:",
		"correct-horse-battery-staple",
		"Next day",
		"cred-share send thakku -f ~/code/orders-svc/.env.staging",
		"Save file as [.env.staging]: ",
		"File saved to .env.staging (87 bytes, readable only by you)",
		"prefers-reduced-motion",
	} {
		if !strings.Contains(svg, want) {
			t.Errorf("demo lacks %q", want)
		}
	}
	// Fingerprints are opt-in now, and a first run's key generation isn't
	// part of the story.
	for _, unwanted := range []string{"Fingerprint", "fingerprint", "No key pair found"} {
		if strings.Contains(svg, unwanted) {
			t.Errorf("demo shows %q", unwanted)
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
		"cred-share send --save thakku":    {"cred", "-share", " send", " --save", " thakku"},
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

// The chat is one window, seen as a third person watching it: no message
// box to type into, titled with both names.
func TestOneChatWithoutAMessageBox(t *testing.T) {
	svg := render(fakeRecording())
	if n := strings.Count(svg, `class="chat"`); n != 1 {
		t.Errorf("%d chat windows, want 1", n)
	}
	if !strings.Contains(svg, ">Thakku &amp; Makku<") {
		t.Error(`the chat isn't titled "Thakku & Makku"`)
	}
	for _, unwanted := range []string{"composer", ">Message ", "typing-"} {
		if strings.Contains(svg, unwanted) {
			t.Errorf("demo still has %q", unwanted)
		}
	}
}

// chatGroup is one message in the rendered chat.
type chatGroup struct {
	who, avatar string
	x, w        float64 // the bubble
	text        string  // its last, complete text
}

func chatGroups(t *testing.T, svg string) []chatGroup {
	t.Helper()
	var out []chatGroup
	re := regexp.MustCompile(`(?s)<g class="c\d+" data-who="([^"]*)">(.*?)</g><!-- end message -->`)
	rect := regexp.MustCompile(`<rect class="bubble" x="([0-9.]+)" y="[0-9.]+" width="([0-9.]+)"`)
	avatar := regexp.MustCompile(`<text class="ui avatar"[^>]*>([^<]*)</text>`)
	texts := regexp.MustCompile(`<text class="ui a\d+"[^>]*>([^<]*)</text>`)
	for _, m := range re.FindAllStringSubmatch(svg, -1) {
		g := chatGroup{who: m[1]}
		if r := rect.FindStringSubmatch(m[2]); r != nil {
			g.x, _ = strconv.ParseFloat(r[1], 64)
			g.w, _ = strconv.ParseFloat(r[2], 64)
		}
		if a := avatar.FindStringSubmatch(m[2]); a != nil {
			g.avatar = a[1]
		}
		if ts := texts.FindAllStringSubmatch(m[2], -1); ts != nil {
			g.text = ts[len(ts)-1][1]
		}
		out = append(out, g)
	}
	return out
}

// Thakku's messages are on the left with a T, Makku's on the right with
// an M, in the script's order, with a "Next day" divider between the days.
func TestChatSidesAndOrder(t *testing.T) {
	svg := render(fakeRecording())
	groups := chatGroups(t, svg)
	var order []string
	for _, g := range groups {
		order = append(order, g.who)
		switch g.who {
		case "Thakku":
			if g.avatar != "T" || g.x > width/4 {
				t.Errorf("Thakku's message at x=%.0f, avatar %q; want on the left, with T", g.x, g.avatar)
			}
		case "Makku":
			if g.avatar != "M" || g.x+g.w < width*3/4 {
				t.Errorf("Makku's message ends at x=%.0f, avatar %q; want on the right, with M", g.x+g.w, g.avatar)
			}
		}
	}
	want := []string{"Thakku", "Makku", "Thakku", "Makku", "Makku", "Thakku", "", "Thakku", "Makku", "Makku", "Thakku", "Makku", "Thakku"}
	if !slices.Equal(order, want) {
		t.Errorf("chat order %q, want %q", order, want)
	}
}

// A message is typed into its bubble a word at a time: each word adds to
// what the bubble shows.
func TestMessagesAreTypedWordByWord(t *testing.T) {
	svg := render(fakeRecording())
	for _, want := range []string{">Got<", ">Got it,<", ">Got it, thanks!<", ">On it, give me a sec<", ">On it, give me a sec 👍<"} {
		if !strings.Contains(svg, want) {
			t.Errorf("no step %s in typing a message", want)
		}
	}
}

// Emoji in the chat need a font that has them.
func TestEmojiHaveAFont(t *testing.T) {
	svg := render(fakeRecording())
	for _, want := range []string{"Apple Color Emoji", "Segoe UI Emoji", "Noto Color Emoji", "🚀", "😎", "🙌"} {
		if !strings.Contains(svg, want) {
			t.Errorf("demo lacks %q", want)
		}
	}
}

// The story's steps happen in order, chat and terminals taking turns.
func TestStepsHappenInOrder(t *testing.T) {
	r := fakeRecording()
	d := script(r, 1000)
	want := []string{
		"chat Thakku: Hey Makku, could you send me the staging DB password?",
		"chat Makku: Sure, let's cred-share it. Share your cred-share public key.",
		"Thakku$ cred-share receive",
		"chat Thakku: " + short(r.key, msgShort),
		"chat Makku: Got it! Encrypting the cred now, so only your private key can open it 🔐",
		"Makku$ cred-share send --save thakku",
		"chat Makku: " + short(r.msg1, msgShort),
		"Thakku pastes the message",
		"chat Thakku: Got it, thanks!",
		"next day",
		"chat Thakku: Morning! Could you send me the staging .env for the orders service?",
		"chat Makku: On it, give me a sec 👍",
		"Makku$ cred-share send thakku -f ~/code/orders-svc/.env.staging",
		"chat Makku: " + short(r.msg2, msgShort),
		"Thakku$ cred-share receive " + short(r.msg2, 24),
		"chat Thakku: 🚀 That was quick! No key this time?",
		"chat Makku: Saved your public key last time with your name as alias 😎",
		"chat Thakku: Love it. Two commands, and not a single password left in our chat history. cred-share all the way 🙌",
	}
	var got []string
	last := -1.0
	for _, s := range d.steps {
		got = append(got, s.what)
		if s.at < last {
			t.Errorf("%q at %.1fs, before the step before it (%.1fs)", s.what, s.at, last)
		}
		last = s.at
	}
	if !slices.Equal(got, want) {
		t.Errorf("steps:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// Both terminals clear for the next day: everything from day one is gone
// when the "Next day" divider shows.
func TestTerminalsClearForTheNextDay(t *testing.T) {
	d := script(fakeRecording(), 1000)
	for _, p := range []*pane{d.thakku, d.makku} {
		day1, day2 := 0, 0
		for _, l := range p.lines {
			if l.from < d.phase2 {
				day1++
				if l.to != d.phase2 {
					t.Errorf("%s: day one's %q shows until %.1fs, want %.1fs", p.title, l.text, l.to, d.phase2)
				}
			} else {
				day2++
			}
		}
		if day1 == 0 || day2 == 0 {
			t.Errorf("%s shows %d lines on day one, %d the next day", p.title, day1, day2)
		}
	}
}

// The pace stays 3 times slower than the first demo's (issue #15): a short
// message takes about 2 seconds to type.
func TestThePaceStaysSlow(t *testing.T) {
	if _, d := typingSchedule("Got it, thanks!"); d < 1.5 || d > 2.5 {
		t.Errorf("typing a short message takes %.1fs, want about 2s", d)
	}
}

// What a terminal showed, read from `script`'s transcript: carriage
// returns and the end-of-input marker dropped.
func TestTTYLines(t *testing.T) {
	raw := "^D\b\b\r\nYour public key (send it to the sender):\r\nage1x\r\n\r\nPaste: cs1.y\r\n"
	got := ttyLines(strings.ReplaceAll(raw, "^D", "\x04"))
	want := []string{"Your public key (send it to the sender):", "age1x", "", "Paste: cs1.y"}
	if !slices.Equal(got, want) {
		t.Errorf("ttyLines = %q, want %q", got, want)
	}
}

func TestExpectLines(t *testing.T) {
	if err := expectLines([]string{"a", "b"}, []string{"a", "b"}); err != nil {
		t.Errorf("same lines: %v", err)
	}
	if err := expectLines([]string{"a", "Fingerprint: x", "b"}, []string{"a", "b"}); err == nil {
		t.Error("an extra Fingerprint line went unnoticed")
	}
}

// The README describes the demo with the SVG's own description.
func TestReadmeAltTextIsTheDemos(t *testing.T) {
	readme, err := os.ReadFile("../../README.md")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(readme), `<img src="docs/demo.svg" width="880" alt="`+altText+`">`) {
		t.Error("README.md's alt text for the demo isn't altText")
	}
}
