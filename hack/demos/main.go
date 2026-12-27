// Command demos renders docs/demo.svg, an animated demo of two people
// sharing secrets with cred-share: Thakku (the receiver) and Makku (the
// sender), each at their own computer: a chat with the other person above
// their terminal.
//
// The key, fingerprints and messages are real: demos builds cred-share,
// runs the whole exchange with a separate home directory for each of
// them, and checks that Thakku gets both secrets back. The prompts the
// terminals show are the ones cred-share prints on a terminal (cli.go).
//
// Messages are typed into the chat's message box and commands into the
// terminals a word at a time, at a person's uneven pace, and every pause
// is stretched by tempo. The SVG is animated with CSS only, so it plays wherever an <img> does
// (GitHub's README view included); prefers-reduced-motion shows it still.
//
// Run from the repository root: go run ./hack/demos
package main

import (
	"bytes"
	"fmt"
	"html"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Brand neutrals (https://openchack.com/brand/), on the dark theme;
// cred-share has no accent of its own.
const (
	night = "#0B1A2E" // terminal background
	ink   = "#13263F" // title bars, chat background
	line  = "#1E3A5C" // chat bubbles' edge
	mist  = "#E6EEF6" // text
	haze  = "#9FB4CC" // secondary text
	slate = "#5A6B80" // window buttons, outline
	green = "#5FD4A0" // what worked: a saved contact, a decrypted secret
)

// Layout, in SVG user units. Every line gets textLength = its length ×
// charW, so columns line up whichever monospace font the reader has.
const (
	cols   = 64
	fontPx = 13.0
	charW  = 7.8
	lineH  = 20.0
	padX   = 18.0
	padTop = 16.0
	barH   = 32.0
	gap    = 24.0
	// tempo stretches every time in the demo: typing, pauses and how long
	// each screen stays up. At 1 it was too fast to follow the first time
	// (issue #15); 3 is a third of that speed.
	tempo = 3.0
	// typeCPS is the typing speed, in characters a second, before the
	// small, human unevenness typingSchedule adds.
	typeCPS = 30.0 / tempo

	paneW = padX*2 + cols*charW
	width = paneW*2 + gap
)

const (
	secret1 = "staging DB password: correct-horse-battery" // #nosec G101 -- a made-up secret for the demo
	secret2 = "deploy token for the demo app: 7f3a-91c2"
)

func main() {
	log.SetFlags(0)
	r := record()
	svg := render(r)
	if err := os.WriteFile(filepath.Join("docs", "demo.svg"), []byte(svg), 0o600); err != nil { // #nosec G306 -- a public docs image
		log.Fatal(err)
	}
	fmt.Println("wrote docs/demo.svg")
}

// recording is what the real exchange printed.
type recording struct {
	key, fingerprint string
	msg1, msg2       string
	sendSaved        []string // Makku's status lines, first send
	sendByName       string   // Makku's fingerprint line, sending to a saved name
}

var fpRE = regexp.MustCompile(`[0-9a-f]{4}(?:-[0-9a-f]{4}){3}`)

func record() recording {
	tmp, err := os.MkdirTemp("", "cred-share-demo-")
	if err != nil {
		log.Fatal(err)
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	bin := filepath.Join(tmp, "cred-share")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil { // #nosec G204 -- fixed arguments
		log.Fatalf("building cred-share: %v\n%s", err, out)
	}
	thakku, makku := filepath.Join(tmp, "thakku"), filepath.Join(tmp, "makku")
	for _, d := range []string{thakku, makku} {
		if err := os.Mkdir(d, 0o700); err != nil {
			log.Fatal(err)
		}
	}
	run := func(home, stdin string, args ...string) (stdout, stderr string) {
		cmd := exec.Command(bin, args...) // #nosec G204 -- our own binary, fixed arguments
		cmd.Env = append(os.Environ(), "HOME="+home, "USERPROFILE="+home)
		cmd.Dir = home
		cmd.Stdin = strings.NewReader(stdin)
		var o, e bytes.Buffer
		cmd.Stdout, cmd.Stderr = &o, &e
		if err := cmd.Run(); err != nil {
			log.Fatalf("cred-share %v: %v\n%s", args, err, e.String())
		}
		return strings.TrimSpace(o.String()), e.String()
	}

	var r recording
	var errOut string
	r.key, errOut = run(thakku, "", "receive")
	r.fingerprint = fpRE.FindString(errOut)

	r.msg1, errOut = run(makku, secret1, "send", "-to", r.key, "-save", "thakku")
	for _, l := range strings.Split(strings.TrimSpace(errOut), "\n") {
		if strings.HasPrefix(l, "Saved as") {
			r.sendSaved = append(r.sendSaved, l)
		}
	}
	if got, _ := run(thakku, r.msg1, "receive"); got != secret1 {
		log.Fatalf("Thakku got %q, want %q", got, secret1)
	}

	r.msg2, errOut = run(makku, secret2, "send", "-to", "thakku")
	for _, l := range strings.Split(errOut, "\n") {
		if strings.HasPrefix(l, "Receiver key fingerprint:") {
			r.sendByName = l
		}
	}
	if got, _ := run(thakku, "", "receive", r.msg2); got != secret2 {
		log.Fatalf("Thakku got %q, want %q", got, secret2)
	}
	if fpRE.FindString(r.sendByName) != r.fingerprint || len(r.sendSaved) != 1 {
		log.Fatalf("unexpected output: %q, %q", r.sendByName, r.sendSaved)
	}
	return r
}

// --- animation -----------------------------------------------------------

// timeline collects one CSS animation per element, all on one loop.
type timeline struct {
	total float64
	css   strings.Builder
	n     int
}

func pct(at, total float64) float64 { return at / total * 100 }

// window shows an element from from to to (seconds into the loop). With
// reduced motion, only elements still shown at the end are visible.
func (t *timeline) window(from, to float64) string {
	t.n++
	cls := fmt.Sprintf("a%d", t.n)
	end := ".%s{animation:k%d %.2fs linear infinite}@keyframes k%d{0%%,%.3f%%{opacity:0}%.3f%%,%.3f%%{opacity:1}%.3f%%,100%%{opacity:0}}\n"
	if to >= t.total {
		fmt.Fprintf(&t.css, end, cls, t.n, t.total, t.n, max(pct(from, t.total)-0.001, 0), pct(from, t.total), 96.0, 100.0)
		return cls
	}
	fmt.Fprintf(&t.css, ".%s{opacity:0}"+end, cls, cls, t.n, t.total, t.n, max(pct(from, t.total)-0.001, 0), pct(from, t.total), pct(to, t.total), pct(to, t.total)+0.001)
	return cls
}

// sec is a time in the demo's script, stretched by tempo.
func sec(x float64) float64 { return x * tempo }

// shown gives a class that makes a <tspan> visible from from to to, by its
// fill-opacity (a tspan has no opacity of its own). With reduced motion,
// it's hidden unless it's still shown at the end.
func (t *timeline) shown(from, to float64) string {
	t.n++
	cls := fmt.Sprintf("a%d", t.n)
	fmt.Fprintf(&t.css, ".%s{fill-opacity:0;animation:k%d %.2fs linear infinite}@keyframes k%d{0%%,%.3f%%{fill-opacity:0}%.3f%%,%.3f%%{fill-opacity:1}%.3f%%,100%%{fill-opacity:0}}\n",
		cls, t.n, t.total, t.n, max(pct(from, t.total)-0.001, 0), pct(from, t.total), pct(to, t.total), pct(to, t.total)+0.001)
	return cls
}

// typing slides a cover off a command as it's typed: from start, a chunk
// at a time, as typingSchedule says.
func (t *timeline) typing(start float64, text string) string {
	t.n++
	cls := fmt.Sprintf("a%d", t.n)
	at, _ := typingSchedule(text)
	fmt.Fprintf(&t.css, ".%s{animation:k%d %.2fs step-end infinite}@keyframes k%d{0%%{transform:translateX(0)}", cls, t.n, t.total, t.n)
	n := 0
	for i, c := range typingChunks(text) {
		n += len(c)
		fmt.Fprintf(&t.css, "%.3f%%{transform:translateX(%.1fpx)}", pct(start+at[i], t.total), float64(n)*charW)
	}
	t.css.WriteString("}\n")
	return cls
}

// typingChunks splits text the way a person types it, so the demo shows it
// in readable pieces rather than one even stream of letters: a word at a
// time, with a space going with the word after it, and a word longer than
// eight characters in pieces, breaking before its punctuation
// (cred|-share, cs1|.YWdl…). The chunks join back to text.
func typingChunks(text string) []string {
	var out []string
	for i, word := range strings.Split(text, " ") {
		lead := ""
		if i > 0 {
			lead = " "
		}
		pieces := []string{word}
		if len(word) > 8 {
			pieces = splitBefore(word, ".,/=:-")
		}
		pieces[0] = lead + pieces[0]
		out = append(out, pieces...)
	}
	return out
}

// splitBefore splits s before each byte in seps, except at the start and
// within a run of them (--flag stays whole), or for a last character
// (a full stop stays with its word).
func splitBefore(s, seps string) []string {
	var out []string
	start := 0
	for i := 1; i < len(s); i++ {
		if strings.IndexByte(seps, s[i]) >= 0 && strings.IndexByte(seps, s[i-1]) < 0 && i+1 < len(s) {
			out = append(out, s[start:i])
			start = i
		}
	}
	return append(out, s[start:])
}

// typingSchedule says when each of text's typingChunks appears, in seconds
// after typing starts, and when the typing is done. A chunk takes as long
// as its letters at typeCPS, a little more for some (people don't type
// evenly), and a short beat comes before each new word.
func typingSchedule(text string) (at []float64, end float64) {
	t := 0.0
	for i, c := range typingChunks(text) {
		if strings.HasPrefix(c, " ") {
			t += 0.04 * tempo
		}
		// A fixed pattern, so the demo renders the same every time.
		uneven := []float64{0, 0.18, 0.05, 0.25, 0.1}[i%5]
		t += float64(len(c)) / typeCPS * (1 + uneven)
		at = append(at, t)
	}
	return at, t
}

// pane is one terminal: what it shows, line by line, in two phases (the
// first exchange, then "next time"); each phase starts on a clear screen.
type pane struct {
	x     float64
	title string
	row   int
	rows  int
	body  strings.Builder
}

// style of an output line.
type style int

const (
	plain style = iota
	muted
	good
)

func (p *pane) y(row int) float64 { return barH + padTop + float64(row)*lineH + fontPx }

func text(x, y float64, s, fill, cls string, bold bool) string {
	weight := ""
	if bold {
		weight = ` font-weight="700"`
	}
	return fmt.Sprintf(`<text class="%s" x="%.1f" y="%.1f" fill="%s"%s textLength="%.1f" lengthAdjust="spacingAndGlyphs">%s</text>`+"\n",
		cls, x, y, fill, weight, float64(len(s))*charW, html.EscapeString(s))
}

// out shows lines from at until hide.
func (p *pane) out(t *timeline, at, hide float64, st style, lines ...string) {
	for _, l := range lines {
		fill, bold := mist, false
		switch st {
		case muted:
			fill = haze
		case good:
			fill, bold = green, true
		}
		p.body.WriteString(text(p.x+padX, p.y(p.row), l, fill, t.window(at, hide), bold))
		p.next()
	}
}

func (p *pane) next() {
	p.row++
	p.rows = max(p.rows, p.row)
}

// prompt shows "$ command", typed out from at; it returns when typing ends.
func (p *pane) prompt(t *timeline, at, hide float64, cmd string) float64 {
	x, y := p.x+padX, p.y(p.row)
	vis := t.window(at, hide)
	fmt.Fprintf(&p.body, `<g class="%s">`, vis)
	p.body.WriteString(text(x, y, "$", green, "", true))
	p.body.WriteString(text(x+2*charW, y, cmd, mist, "", false))
	fmt.Fprintf(&p.body, `<rect class="%s" x="%.1f" y="%.1f" width="%.1f" height="%.0f" fill="%s"/>`,
		t.typing(at+sec(0.4), cmd), x+2*charW, y-fontPx, float64(len(cmd)+1)*charW, lineH, night)
	p.body.WriteString("</g>\n")
	p.next()
	_, d := typingSchedule(cmd)
	return at + sec(0.4) + d
}

// pasted shows a prompt, then what's pasted after it, wrapped at the
// terminal's width, the way a terminal shows a long paste.
func (p *pane) pasted(t *timeline, promptAt, pasteAt, hide float64, prompt, value string) {
	full := prompt + value
	for i := 0; i < len(full); i += cols {
		chunk := full[i:min(i+cols, len(full))]
		y := p.y(p.row)
		if i == 0 {
			p.body.WriteString(text(p.x+padX, y, prompt, haze, t.window(promptAt, hide), false))
			if len(chunk) > len(prompt) {
				p.body.WriteString(text(p.x+padX+float64(len(prompt))*charW, y, chunk[len(prompt):], mist, t.window(pasteAt, hide), false))
			}
		} else {
			p.body.WriteString(text(p.x+padX, y, chunk, mist, t.window(pasteAt, hide), false))
		}
		p.next()
	}
}

// short is a message as the demo shows it: its start, then an ellipsis.
// The real one runs to several terminal lines.
func short(msg string, n int) string {
	if len(msg) <= n {
		return msg
	}
	return msg[:n-1] + "…"
}

// wrapWords breaks s at spaces to fit the terminal, continuation lines
// indented by two spaces.
func wrapWords(s string) []string {
	var out []string
	prefix := ""
	for len(prefix)+len(s) > cols {
		limit := cols - len(prefix)
		cut := strings.LastIndex(s[:limit], " ")
		if cut <= 0 {
			cut = limit
		}
		out = append(out, prefix+strings.TrimRight(s[:cut], " "))
		s = strings.TrimLeft(s[cut:], " ")
		prefix = "  "
	}
	return append(out, prefix+s)
}

// chatMsg is one message in the chat: who sent it (empty for a divider
// such as "Next day"), when it posts, when it went into the message box
// (typed, or pasted when it's a key or message, in monospace).
type chatMsg struct {
	at, typedAt float64
	who, body   string
	mono        bool
}

// Chat layout.
// Chat layout: each person's screen has a chat with the other person
// above their terminal, as wide as it.
const (
	msgsH       = 250.0 // the messages in view; older ones scroll off the top
	bubbleH     = 30.0  // a one-line message
	bubbleLineH = 18.0  // each line after the first
	bubbleGap   = 10.0
	typingH     = 30.0 // the empty bubble that shows the other person is typing
	bubbleMaxW  = 420.0
	chatHeadH   = 44.0
	chatPad     = 16.0
	avatarR     = 11.0
	sansCharW   = 7.3 // a rough, generous advance for the chat's sans-serif text
	scrollSecs  = 0.3 * tempo
	termTopGap  = 16.0
	appearAfter = 0.2 * tempo
	boxLines    = 2 // the message box grows to two lines, as chat apps do
	composerH   = 16 + 30 + (boxLines-1)*bubbleLineH + 12
)

// bubbleLines wraps a message to fit a bubble: by words for text, by
// characters for a key or message.
func bubbleLines(m chatMsg) []string {
	inner := bubbleMaxW - 28.0 // a variable, so the widths below round down
	if m.mono {
		n := int(inner / charW)
		var out []string
		for b := m.body; b != ""; {
			k := min(n, len(b))
			out = append(out, b[:k])
			b = b[k:]
		}
		return out
	}
	return wrapAt(m.body, int(inner/sansCharW))
}

// wrapAt breaks s at spaces into lines of at most n characters.
func wrapAt(s string, n int) []string {
	var out []string
	for len(s) > n {
		cut := strings.LastIndex(s[:n+1], " ")
		if cut <= 0 {
			cut = n
		}
		out = append(out, s[:cut])
		s = strings.TrimLeft(s[cut:], " ")
	}
	return append(out, s)
}

func bubbleHeight(m chatMsg) float64 {
	if m.who == "" {
		return 22
	}
	return bubbleH + float64(len(bubbleLines(m))-1)*bubbleLineH
}

// demo is the scripted exchange, timed: what each terminal shows, the
// chat's messages, and when things happen.
type demo struct {
	t               *timeline
	thakku, makku   *pane
	msgs            []chatMsg
	termsAt, phase2 float64
	end             float64 // the last message posts
}

// script plays the exchange on a loop of total seconds, with the first
// day's terminals cleared at phase2. Each step follows the one before it,
// so typing takes as long as it takes.
func script(r recording, total, phase2 float64) demo {
	d := demo{t: &timeline{total: total}, phase2: phase2}
	t := d.t
	thakku := &pane{x: 0, title: "Thakku · receiver"}
	makku := &pane{x: paneW + gap, title: "Makku · sender"}
	d.thakku, d.makku = thakku, makku
	// say types a message into the message box from at; it posts when
	// typed, and say returns then.
	say := func(at float64, who, body string) float64 {
		_, typed := typingSchedule(body)
		post := at + typed + sec(0.3)
		d.msgs = append(d.msgs, chatMsg{at: post, typedAt: at, who: who, body: body})
		return post
	}
	// paste puts a key or message in the box at once; it posts soon after.
	paste := func(at float64, who, body string) float64 {
		post := at + sec(0.5)
		d.msgs = append(d.msgs, chatMsg{at: post, typedAt: at, who: who, body: body, mono: true})
		return post
	}

	fpConfirmReceive := wrapWords(fmt.Sprintf("Fingerprint: %s  (confirm it with the sender by phone or in person)", r.fingerprint))
	fpConfirmSend := wrapWords(fmt.Sprintf("Receiver key fingerprint: %s  (confirm it with the receiver by phone or in person)", r.fingerprint))
	msg1, msg2 := short(r.msg1, cols-8), short(r.msg2, cols-8)

	// Day one: Thakku asks; Makku won't paste a password into the chat.
	at := say(sec(0.5), "Thakku", "Hey Makku, could you send me the staging DB password?")
	at = say(at+sec(0.8), "Makku", "Sure, but not in plain chat. Run cred-share receive and send me your key.")
	d.termsAt = at + sec(1.0)

	at = thakku.prompt(t, d.termsAt+sec(0.4), phase2, "cred-share receive")
	thakku.out(t, at+sec(0.3), phase2, muted, "Your public key (send it to the sender):")
	thakku.out(t, at+sec(0.3), phase2, plain, r.key)
	thakku.out(t, at+sec(0.3), phase2, muted, fpConfirmReceive...)
	thakku.row++ // the blank line before the paste prompt
	thakkuPrompt := at + sec(0.3)
	keyInChat := paste(at+sec(1.0), "Thakku", r.key)

	at = makku.prompt(t, keyInChat+sec(0.8), phase2, "cred-share send -save thakku")
	pasteKey := at + sec(0.9)
	makku.pasted(t, at+sec(0.3), pasteKey, phase2, "Receiver's public key, or a saved name: ", r.key)
	makku.out(t, pasteKey+sec(0.4), phase2, muted, fpConfirmSend...)
	secretAt := pasteKey + sec(0.9)
	makku.out(t, secretAt, phase2, muted, "Secret (input hidden): ")
	savedAt := secretAt + sec(1.6)
	makku.out(t, savedAt, phase2, good, r.sendSaved...)
	makku.out(t, savedAt, phase2, muted, "Send this message to the receiver:")
	makku.out(t, savedAt, phase2, plain, msg1)
	msgInChat := paste(savedAt+sec(0.6), "Makku", msg1)

	pasteMsg := msgInChat + sec(1.2)
	thakku.pasted(t, thakkuPrompt, pasteMsg, phase2, "Paste the message from the sender, or press Enter to quit: ", msg1)
	thakku.out(t, pasteMsg+sec(0.5), phase2, muted, "Decrypted secret:")
	thakku.out(t, pasteMsg+sec(0.5), phase2, good, secret1)
	at = say(pasteMsg+sec(1.2), "Thakku", "Got it, thanks!")

	// Next day: Makku saved Thakku's key, so only the message crosses the chat.
	d.phase2 = at + sec(2.0)
	phase2Now := d.phase2
	d.msgs = append(d.msgs, chatMsg{at: phase2Now, typedAt: phase2Now, body: "Next day"})
	thakku.row, makku.row = 0, 0
	at = say(phase2Now+sec(0.6), "Thakku", "Morning! Could I get the deploy token too?")
	at = say(at+sec(0.8), "Makku", "On it. I saved your key last time, no need to send it again.")
	at = makku.prompt(t, at+sec(1.0), total, "cred-share send -to thakku")
	makku.out(t, at+sec(0.3), total, good, r.sendByName)
	makku.out(t, at+sec(0.8), total, muted, "Secret (input hidden): ")
	sent2 := at + sec(2.4)
	makku.out(t, sent2, total, muted, "Send this message to the receiver:")
	makku.out(t, sent2, total, plain, msg2)
	msg2InChat := paste(sent2+sec(0.6), "Makku", msg2)
	at = thakku.prompt(t, msg2InChat+sec(1.0), total, "cred-share receive "+short(r.msg2, 24))
	thakku.out(t, at+sec(0.4), total, muted, "Decrypted secret:")
	thakku.out(t, at+sec(0.4), total, good, secret2)

	// The ending.
	at = say(at+sec(1.4), "Thakku", "That was quick! No key this time?")
	at = say(at+sec(0.8), "Makku", "Saved as thakku. And the chat only ever saw ciphertext.")
	d.end = say(at+sec(0.8), "Thakku", "Nice. I'll rotate it after the deploy.")
	return d
}

func render(r recording) string {
	// A first run times the script; the second lays it out on that loop,
	// with a pause on the last screen.
	dry := script(r, 1, 1)
	total := dry.end + sec(4.0)
	d := script(r, total, dry.phase2)
	t, thakku, makku, msgs, termsAt := d.t, d.thakku, d.makku, d.msgs, d.termsAt

	// Layout: each person's chat on top, their terminal below it.
	chatH := chatHeadH + msgsH + composerH
	termTop := chatH + termTopGap
	rows := max(thakku.rows, makku.rows)
	termH := barH + padTop + float64(rows)*lineH + 10
	height := termTop + termH

	var chats, chatCSS strings.Builder
	for i, v := range []struct{ me, other string }{{"Thakku", "Makku"}, {"Makku", "Thakku"}} {
		chats.WriteString(chatView(t, &chatCSS, msgs, v.me, v.other, float64(i)*(paneW+gap), chatH, total))
	}

	// Terminals appear once the conversation turns to cred-share.
	termCls := t.window(termsAt, total)
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %.0f %.0f" width="%.0f" height="%.0f" role="img" aria-labelledby="t">`+"\n", width, height, width, height)
	b.WriteString(`<title id="t">Thakku and Makku, each at their own computer with a chat to the other above a terminal. Thakku asks Makku for the staging DB password; Makku asks Thakku to run cred-share receive. Thakku sends the public key, Makku runs cred-share send -save thakku and sends the encrypted message, and Thakku decrypts it in the terminal. The next day Thakku asks for the deploy token: Makku runs cred-share send -to thakku, since Thakku's key was saved, and only the encrypted message crosses the chat.</title>` + "\n")
	fmt.Fprintf(&b, "<style>\ntext{font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,'DejaVu Sans Mono',monospace;font-size:%.0fpx;white-space:pre}\n.ui{font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,sans-serif}\n.tdot{animation:tdot 1.2s ease-in-out infinite}.tdot1{animation-delay:.2s}.tdot2{animation-delay:.4s}@keyframes tdot{0%%,60%%,100%%{opacity:.3}30%%{opacity:1}}\n%s%s@media (prefers-reduced-motion:reduce){*{animation:none!important}}\n</style>\n", fontPx, t.css.String(), chatCSS.String())

	b.WriteString(chats.String())

	fmt.Fprintf(&b, `<g class="%s" transform="translate(0 %.1f)">`+"\n", termCls, termTop)
	for i, p := range []*pane{thakku, makku} {
		// Clipped to the window, so a typing cover that has slid past a
		// long command doesn't show beside it.
		fmt.Fprintf(&b, `<clipPath id="pane%d"><rect x="%.1f" width="%.1f" height="%.1f" rx="10"/></clipPath>`+"\n", i, p.x, paneW, termH)
		fmt.Fprintf(&b, `<rect x="%.1f" width="%.1f" height="%.1f" rx="10" fill="%s"/>`+"\n", p.x, paneW, termH, night)
		fmt.Fprintf(&b, `<path d="M%.1f 10a10 10 0 0 1 10-10h%.1fa10 10 0 0 1 10 10v%.0fH%.1fz" fill="%s"/>`+"\n", p.x, paneW-20, barH-10, p.x, ink)
		for i := range 3 {
			fmt.Fprintf(&b, `<circle cx="%.1f" cy="%.0f" r="6" fill="%s"/>`+"\n", p.x+20+float64(i)*20, barH/2, slate)
		}
		fmt.Fprintf(&b, `<text class="ui" x="%.1f" y="%.0f" fill="%s" font-size="12" text-anchor="middle">%s</text>`+"\n", p.x+paneW/2, barH/2+4, haze, html.EscapeString(p.title))
		fmt.Fprintf(&b, `<g clip-path="url(#pane%d)">`+"\n%s</g>\n", i, p.body.String())
		fmt.Fprintf(&b, `<rect x="%.2f" y="0.75" width="%.1f" height="%.1f" rx="9.25" fill="none" stroke="%s" stroke-width="1.5"/>`+"\n", p.x+0.75, paneW-1.5, termH-1.5, slate)
	}
	b.WriteString("</g>\n</svg>\n")
	return b.String()
}

// chatView draws one person's chat with the other, at x: the other's name
// on top, the messages (their own on the right), and their own message
// box, where only they type. Each message enters at the bottom and moves
// up as newer ones arrive; past the top it's clipped away.
func chatView(t *timeline, css *strings.Builder, msgs []chatMsg, me, other string, x, chatH, total float64) string {
	var b strings.Builder
	w := paneW
	id := strings.ToLower(me)
	fmt.Fprintf(&b, `<clipPath id="msgs-%s"><rect x="%.1f" y="%.1f" width="%.1f" height="%.1f"/></clipPath>`+"\n", id, x, chatHeadH, w, msgsH)
	fmt.Fprintf(&b, `<rect x="%.2f" y="0.75" width="%.1f" height="%.1f" rx="12" fill="%s" stroke="%s" stroke-width="1.5"/>`+"\n", x+0.75, w-1.5, chatH-1.5, night, slate)
	fmt.Fprintf(&b, `<path d="M%.2f 12.75a12 12 0 0 1 12-12h%.1fa12 12 0 0 1 12 12v%.1fH%.2fz" fill="%s"/>`+"\n", x+0.75, w-25.5, chatHeadH-13.5, x+0.75, ink)
	fmt.Fprintf(&b, `<circle cx="%.1f" cy="%.1f" r="%.0f" fill="%s"/><text class="ui" x="%.1f" y="%.1f" fill="%s" font-size="12" font-weight="700" text-anchor="middle">%s</text>`+"\n",
		x+chatPad+avatarR, chatHeadH/2, avatarR, slate, x+chatPad+avatarR, chatHeadH/2+4.5, mist, me[:1])
	fmt.Fprintf(&b, `<text class="ui" x="%.1f" y="%.1f" fill="%s" font-size="14" font-weight="700">%s</text>`+"\n", x+chatPad+2*avatarR+10, chatHeadH/2+5, mist, me)
	// On the right: who the chat is with, or, while they type, that they're
	// typing, with dots that pulse.
	right := x + w - chatPad
	var theirs []chatMsg
	for _, m := range msgs {
		if m.who == other && !m.mono {
			theirs = append(theirs, m)
		}
	}
	prev := 0.0
	for _, m := range append(theirs, chatMsg{typedAt: total, at: total}) {
		if m.typedAt > prev {
			fmt.Fprintf(&b, `<text class="ui %s" x="%.1f" y="%.1f" fill="%s" font-size="12" text-anchor="end">chat with %s</text>`+"\n", t.window(prev, min(m.typedAt, total)), right, chatHeadH/2+4, haze, other)
		}
		prev = m.at
	}
	for _, m := range theirs {
		fmt.Fprintf(&b, `<g class="typing-%s %s"><text class="ui" x="%.1f" y="%.1f" fill="%s" font-size="12" font-style="italic" text-anchor="end">%s typing</text>`, strings.ToLower(other), t.window(m.typedAt, m.at), right-26, chatHeadH/2+4, haze, other)
		for k := range 3 {
			fmt.Fprintf(&b, `<circle class="tdot tdot%d" cx="%.1f" cy="%.1f" r="2" fill="%s"/>`, k, right-20+float64(k)*7, chatHeadH/2+1, haze)
		}
		b.WriteString("</g>\n")
	}

	bottom := chatHeadH + msgsH - 8 // where the newest message's bottom sits
	fmt.Fprintf(&b, `<g clip-path="url(#msgs-%s)">`+"\n", id)
	// What moves the messages up: each newer one as it posts, and, for the
	// other person's, the typing bubble that holds its place while they type.
	type shift struct{ at, by float64 }
	shifts := func(j int) []shift {
		m := msgs[j]
		full := bubbleHeight(m) + bubbleGap
		if m.who != other {
			return []shift{{m.at, full}}
		}
		return []shift{{m.typedAt, typingH + bubbleGap}, {m.at, full - typingH - bubbleGap}}
	}
	for i, m := range msgs {
		cls := fmt.Sprintf("m%s%d", id, i)
		h := bubbleHeight(m)
		var later []shift
		for j := i + 1; j < len(msgs); j++ {
			later = append(later, shifts(j)...)
		}
		sort.SliceStable(later, func(a, b int) bool { return later[a].at < later[b].at })
		up := 0.0
		for _, sh := range later {
			up += sh.by
		}
		// Without animation, every message sits where it ends up.
		fmt.Fprintf(css, ".%s{animation:%s %.2fs linear infinite;transform:translateY(%.0fpx)}", cls, cls, total, -up)
		fmt.Fprintf(css, "@keyframes %s{0%%,%.3f%%{opacity:0;transform:translateY(8px)}%.3f%%{opacity:1;transform:translateY(0)}", cls, max(pct(m.at, total)-0.001, 0), pct(m.at+appearAfter, total))
		moved := 0.0
		for _, sh := range later {
			fmt.Fprintf(css, "%.3f%%{transform:translateY(%.0fpx)}", pct(sh.at, total), -moved)
			moved += sh.by
			fmt.Fprintf(css, "%.3f%%{transform:translateY(%.0fpx)}", pct(sh.at+scrollSecs, total), -moved)
		}
		fmt.Fprintf(css, "96%%{opacity:1;transform:translateY(%.0fpx)}100%%{opacity:0;transform:translateY(%.0fpx)}}\n", -moved, -moved)

		// The empty bubble, with dots, while the other person types this one.
		if m.who == other {
			ty := bottom - typingH
			fmt.Fprintf(&b, `<g class="typing-bubble-%s %s"><rect x="%.1f" y="%.1f" width="58" height="%.0f" rx="15" fill="%s"/>`, id, t.window(m.typedAt+scrollSecs, m.at), x+chatPad, ty, typingH, ink)
			for k := range 3 {
				fmt.Fprintf(&b, `<circle class="tdot tdot%d" cx="%.1f" cy="%.1f" r="3.5" fill="%s"/>`, k, x+chatPad+17+float64(k)*12, ty+typingH/2, haze)
			}
			b.WriteString("</g>\n")
		}

		y := bottom - h
		fmt.Fprintf(&b, `<g class="%s">`, cls)
		if m.who == "" {
			fmt.Fprintf(&b, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="%s"/>`, x+chatPad, y+11, x+w-chatPad, y+11, line)
			bw := float64(len(m.body))*sansCharW + 24
			fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="22" rx="11" fill="%s" stroke="%s"/>`, x+w/2-bw/2, y, bw, ink, line)
			fmt.Fprintf(&b, `<text class="ui" x="%.1f" y="%.1f" fill="%s" font-size="12" font-weight="700" text-anchor="middle">%s</text>`, x+w/2, y+15, haze, html.EscapeString(m.body))
			b.WriteString("</g>\n")
			continue
		}
		lines := bubbleLines(m)
		longest := 0
		for _, l := range lines {
			longest = max(longest, len(l))
		}
		adv := sansCharW
		if m.mono {
			adv = charW
		}
		bw := float64(longest)*adv + 28
		bx, fill := x+chatPad, ink
		if m.who == me {
			bx, fill = x+w-chatPad-bw, line
		}
		fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.0f" rx="15" fill="%s"/>`, bx, y, bw, h, fill)
		for j, l := range lines {
			ly := y + 20 + float64(j)*bubbleLineH
			if m.mono {
				b.WriteString(text(bx+14, ly, l, mist, "", false))
			} else {
				fmt.Fprintf(&b, `<text class="ui" x="%.1f" y="%.1f" fill="%s" font-size="14">%s</text>`, bx+14, ly, mist, html.EscapeString(l))
			}
		}
		b.WriteString("</g>\n")
	}
	b.WriteString("</g>\n")

	// The message box: only my own messages are typed (or pasted) here.
	boxY := chatHeadH + msgsH + 8
	boxH := composerH - 16 - 4
	fmt.Fprintf(&b, `<g class="composer" data-who="%s"><rect x="%.1f" y="%.1f" width="%.1f" height="%.1f" rx="15" fill="%s" stroke="%s"/>`+"\n", me, x+chatPad, boxY, w-2*chatPad, boxH, ink, line)
	var mine []chatMsg
	for _, m := range msgs {
		if m.who == me {
			mine = append(mine, m)
		}
	}
	// The placeholder shows whenever I'm not typing.
	prev = 0.0
	for _, m := range append(mine, chatMsg{typedAt: total, at: total}) {
		if m.typedAt > prev {
			fmt.Fprintf(&b, `<text class="ui %s" x="%.1f" y="%.1f" fill="%s" font-size="14">Message %s</text>`+"\n", t.window(prev, min(m.typedAt, total)), x+chatPad+14, boxY+20, haze, other)
		}
		prev = m.at
	}
	maxChars := int((w - 2*chatPad - 28) / sansCharW)
	for _, m := range mine {
		if m.mono {
			b.WriteString(text(x+chatPad+14, boxY+20, short(m.body, int((w-2*chatPad-28)/charW)), mist, t.window(m.typedAt, m.at), false))
			continue
		}
		at, _ := typingSchedule(m.body)
		line, n := 0, 0
		fmt.Fprintf(&b, `<text class="ui" x="%.1f" y="%.1f" fill="%s" font-size="14">`, x+chatPad+14, boxY+20, mist)
		for i, c := range typingChunks(m.body) {
			if n+len(c) > maxChars && line < boxLines-1 {
				line, n = line+1, 0
				c = strings.TrimPrefix(c, " ")
				fmt.Fprintf(&b, "</text><text class=\"ui\" x=\"%.1f\" y=\"%.1f\" fill=\"%s\" font-size=\"14\">", x+chatPad+14, boxY+20+float64(line)*bubbleLineH, mist)
			}
			n += len(c)
			fmt.Fprintf(&b, `<tspan class="%s">%s</tspan>`, t.shown(m.typedAt+at[i], m.at), html.EscapeString(c))
		}
		b.WriteString("</text>\n")
	}
	b.WriteString("</g><!-- end composer -->\n")
	return b.String()
}
