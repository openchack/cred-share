// Command demos renders docs/demo.svg, an animated demo of two people
// sharing secrets with cred-share: Alice (the receiver) and Bob (the
// sender), each in their own terminal, with the chat between them.
//
// The key, fingerprints and messages are real: demos builds cred-share,
// runs the whole exchange with a separate home directory for each of
// them, and checks that Alice gets both secrets back. The prompts the
// terminals show are the ones cred-share prints on a terminal (cli.go).
//
// The SVG is animated with CSS only, so it plays wherever an <img> does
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
	cols    = 64
	fontPx  = 13.0
	charW   = 7.8
	lineH   = 20.0
	padX    = 18.0
	padTop  = 16.0
	barH    = 32.0
	gap     = 24.0
	typeCPS = 30.0 // characters typed per second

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
	sendSaved        []string // Bob's status lines, first send
	sendByName       string   // Bob's fingerprint line, sending to a saved name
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
	alice, bob := filepath.Join(tmp, "alice"), filepath.Join(tmp, "bob")
	for _, d := range []string{alice, bob} {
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
	r.key, errOut = run(alice, "", "receive")
	r.fingerprint = fpRE.FindString(errOut)

	r.msg1, errOut = run(bob, secret1, "send", "-to", r.key, "-save", "alice")
	for _, l := range strings.Split(strings.TrimSpace(errOut), "\n") {
		if strings.HasPrefix(l, "Saved as") {
			r.sendSaved = append(r.sendSaved, l)
		}
	}
	if got, _ := run(alice, r.msg1, "receive"); got != secret1 {
		log.Fatalf("Alice got %q, want %q", got, secret1)
	}

	r.msg2, errOut = run(bob, secret2, "send", "-to", "alice")
	for _, l := range strings.Split(errOut, "\n") {
		if strings.HasPrefix(l, "Receiver key fingerprint:") {
			r.sendByName = l
		}
	}
	if got, _ := run(alice, "", "receive", r.msg2); got != secret2 {
		log.Fatalf("Alice got %q, want %q", got, secret2)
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

// typing slides a cover off a command as it's typed.
func (t *timeline) typing(start float64, chars int) string {
	t.n++
	cls := fmt.Sprintf("a%d", t.n)
	end := start + float64(chars)/typeCPS
	fmt.Fprintf(&t.css, ".%s{animation:k%d %.2fs infinite steps(%d,end)}@keyframes k%d{0%%,%.3f%%{transform:translateX(0)}%.3f%%,100%%{transform:translateX(%.1fpx)}}\n",
		cls, t.n, t.total, chars, t.n, pct(start, t.total), pct(end, t.total), float64(chars)*charW)
	return cls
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
		t.typing(at+0.4, len(cmd)), x+2*charW, y-fontPx, float64(len(cmd)+1)*charW, lineH, night)
	p.body.WriteString("</g>\n")
	p.next()
	return at + 0.4 + float64(len(cmd))/typeCPS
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
// such as "Next day"), when, and whether it's a key or message (monospace).
type chatMsg struct {
	at        float64
	who, body string
	mono      bool
}

// Chat layout.
const (
	chatSlots   = 6    // messages in view; older ones scroll off the top
	bubbleH     = 30.0 // one message
	slotH       = 40.0
	chatHeadH   = 40.0
	chatPad     = 16.0
	avatarR     = 13.0
	sansCharW   = 7.0 // a rough advance for the chat's sans-serif text
	scrollSecs  = 0.3
	termTopGap  = 20.0
	appearAfter = 0.2
)

func render(r recording) string {
	const total = 42.0
	const phase2 = 19.5 // "next day": the terminals start clear
	t := &timeline{total: total}
	alice := &pane{x: 0, title: "Alice · receiver"}
	bob := &pane{x: paneW + gap, title: "Bob · sender"}
	var msgs []chatMsg
	say := func(at float64, who, body string) { msgs = append(msgs, chatMsg{at: at, who: who, body: body}) }
	paste := func(at float64, who, body string) {
		msgs = append(msgs, chatMsg{at: at, who: who, body: body, mono: true})
	}

	fpConfirmReceive := wrapWords(fmt.Sprintf("Fingerprint: %s  (confirm it with the sender by phone or in person)", r.fingerprint))
	fpConfirmSend := wrapWords(fmt.Sprintf("Receiver key fingerprint: %s  (confirm it with the receiver by phone or in person)", r.fingerprint))
	msg1, msg2 := short(r.msg1, cols-8), short(r.msg2, cols-8)

	// Day one: Alice asks; Bob won't paste a password into the chat.
	say(0.5, "Alice", "Hey Bob, could you send me the staging DB password?")
	say(2.6, "Bob", "Sure, but not in plain chat. Run cred-share receive and send me your key.")
	termsAt := 4.6

	at := alice.prompt(t, termsAt+0.4, phase2, "cred-share receive")
	alice.out(t, at+0.3, phase2, muted, "Your public key (send it to the sender):")
	alice.out(t, at+0.3, phase2, plain, r.key)
	alice.out(t, at+0.3, phase2, muted, fpConfirmReceive...)
	alice.row++ // the blank line before the paste prompt
	alicePrompt := at + 0.3
	keyInChat := at + 1.4
	paste(keyInChat, "Alice", r.key)

	at = bob.prompt(t, keyInChat+0.8, phase2, "cred-share send -save alice")
	pasteKey := at + 0.9
	bob.pasted(t, at+0.3, pasteKey, phase2, "Receiver's public key, or a saved name: ", r.key)
	bob.out(t, pasteKey+0.4, phase2, muted, fpConfirmSend...)
	secretAt := pasteKey + 0.9
	bob.out(t, secretAt, phase2, muted, "Secret (input hidden): ")
	savedAt := secretAt + 1.6
	bob.out(t, savedAt, phase2, good, r.sendSaved...)
	bob.out(t, savedAt, phase2, muted, "Send this message to the receiver:")
	bob.out(t, savedAt, phase2, plain, msg1)
	msgInChat := savedAt + 1.0
	paste(msgInChat, "Bob", msg1)

	pasteMsg := msgInChat + 1.2
	alice.pasted(t, alicePrompt, pasteMsg, phase2, "Paste the message from the sender, or press Enter to quit: ", msg1)
	alice.out(t, pasteMsg+0.5, phase2, muted, "Decrypted secret:")
	alice.out(t, pasteMsg+0.5, phase2, good, secret1)
	say(pasteMsg+1.8, "Alice", "Got it, thanks!")

	// Next day: Bob saved her key, so only the message crosses the chat.
	msgs = append(msgs, chatMsg{at: phase2, body: "Next day"})
	alice.row, bob.row = 0, 0
	say(phase2+0.6, "Alice", "Morning! Could I get the deploy token too?")
	say(phase2+2.6, "Bob", "On it. I saved your key last time, no need to send it again.")
	at = bob.prompt(t, phase2+3.6, total, "cred-share send -to alice")
	bob.out(t, at+0.3, total, good, r.sendByName)
	bob.out(t, at+0.8, total, muted, "Secret (input hidden): ")
	sent2 := at + 2.4
	bob.out(t, sent2, total, muted, "Send this message to the receiver:")
	bob.out(t, sent2, total, plain, msg2)
	msg2InChat := sent2 + 1.0
	paste(msg2InChat, "Bob", msg2)
	at = alice.prompt(t, msg2InChat+1.0, total, "cred-share receive "+short(r.msg2, 24))
	alice.out(t, at+0.4, total, muted, "Decrypted secret:")
	alice.out(t, at+0.4, total, good, secret2)

	// The ending.
	say(at+1.8, "Alice", "That was quick! No key this time?")
	say(at+3.6, "Bob", "Saved as alice. And the chat only ever saw ciphertext.")
	say(at+5.4, "Alice", "Nice. I'll rotate it after the deploy.")

	// Layout: the chat on top, the terminals below it.
	chatH := chatHeadH + chatSlots*slotH + chatPad/2
	termTop := chatH + termTopGap
	rows := max(alice.rows, bob.rows)
	termH := barH + padTop + float64(rows)*lineH + 10
	height := termTop + termH

	// Each message enters at the bottom slot and moves up a slot whenever a
	// newer one arrives; past the top it's clipped away.
	var chat, chatCSS strings.Builder
	bottomY := chatHeadH + float64(chatSlots-1)*slotH + 4
	for i, m := range msgs {
		cls := fmt.Sprintf("m%d", i)
		fmt.Fprintf(&chatCSS, ".%s{animation:%s %.2fs linear infinite;", cls, cls, total)
		// Without animation, the last messages sit where they end up.
		final := len(msgs) - 1 - i
		if final < chatSlots {
			fmt.Fprintf(&chatCSS, "transform:translateY(%.0fpx)}", -float64(final)*slotH)
		} else {
			chatCSS.WriteString("opacity:0}")
		}
		fmt.Fprintf(&chatCSS, "@keyframes %s{0%%,%.3f%%{opacity:0;transform:translateY(8px)}%.3f%%{opacity:1;transform:translateY(0)}", cls, max(pct(m.at, total)-0.001, 0), pct(m.at+appearAfter, total))
		slot := 0
		for _, later := range msgs[i+1:] {
			fmt.Fprintf(&chatCSS, "%.3f%%{transform:translateY(%.0fpx)}", pct(later.at, total), -float64(slot)*slotH)
			slot++
			fmt.Fprintf(&chatCSS, "%.3f%%{transform:translateY(%.0fpx)}", pct(later.at+scrollSecs, total), -float64(slot)*slotH)
		}
		fmt.Fprintf(&chatCSS, "96%%{opacity:1;transform:translateY(%.0fpx)}100%%{opacity:0;transform:translateY(%.0fpx)}}\n", -float64(slot)*slotH, -float64(slot)*slotH)

		fmt.Fprintf(&chat, `<g class="%s">`, cls)
		y := bottomY
		switch m.who {
		case "":
			fmt.Fprintf(&chat, `<line x1="%.0f" y1="%.1f" x2="%.0f" y2="%.1f" stroke="%s"/>`, chatPad, y+bubbleH/2, width-chatPad, y+bubbleH/2, line)
			w := float64(len(m.body))*sansCharW + 24
			fmt.Fprintf(&chat, `<rect x="%.1f" y="%.1f" width="%.1f" height="22" rx="11" fill="%s" stroke="%s"/>`, width/2-w/2, y+bubbleH/2-11, w, ink, line)
			fmt.Fprintf(&chat, `<text class="ui" x="%.1f" y="%.1f" fill="%s" font-size="12" font-weight="700" text-anchor="middle">%s</text>`, width/2, y+bubbleH/2+4, haze, html.EscapeString(m.body))
		default:
			left := m.who == "Alice"
			bw := float64(len(m.body))*sansCharW + 28
			if m.mono {
				bw = float64(len(m.body))*charW + 28
			}
			ax, bx := chatPad+avatarR, chatPad+2*avatarR+10
			if !left {
				ax = width - chatPad - avatarR
				bx = ax - avatarR - 10 - bw
			}
			fmt.Fprintf(&chat, `<circle cx="%.1f" cy="%.1f" r="%.0f" fill="%s"/><text class="ui" x="%.1f" y="%.1f" fill="%s" font-size="13" font-weight="700" text-anchor="middle">%s</text>`,
				ax, y+bubbleH/2, avatarR, slate, ax, y+bubbleH/2+4.5, mist, m.who[:1])
			fill := ink
			if !left {
				fill = line
			}
			fmt.Fprintf(&chat, `<rect x="%.1f" y="%.1f" width="%.1f" height="%.0f" rx="15" fill="%s"/>`, bx, y, bw, bubbleH, fill)
			if m.mono {
				chat.WriteString(text(bx+14, y+20, m.body, mist, "", false))
			} else {
				fmt.Fprintf(&chat, `<text class="ui" x="%.1f" y="%.1f" fill="%s" font-size="14">%s</text>`, bx+14, y+20, mist, html.EscapeString(m.body))
			}
		}
		chat.WriteString("</g>\n")
	}

	// Terminals appear once the conversation turns to cred-share.
	termCls := t.window(termsAt, total)
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %.0f %.0f" width="%.0f" height="%.0f" role="img" aria-labelledby="t">`+"\n", width, height, width, height)
	b.WriteString(`<title id="t">A chat: Alice asks Bob for the staging DB password; Bob asks her to run cred-share receive. Alice posts her public key, Bob runs cred-share send -save alice and posts the encrypted message, and Alice decrypts it in her terminal. The next day Alice asks for the deploy token: Bob runs cred-share send -to alice, since her key was saved, and only the encrypted message crosses the chat.</title>` + "\n")
	fmt.Fprintf(&b, "<defs><clipPath id=\"chatclip\"><rect x=\"0\" y=\"%.0f\" width=\"%.0f\" height=\"%.0f\"/></clipPath></defs>\n", chatHeadH-4, width, chatH-chatHeadH)
	fmt.Fprintf(&b, "<style>\ntext{font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,'DejaVu Sans Mono',monospace;font-size:%.0fpx;white-space:pre}\n.ui{font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,sans-serif}\n%s%s@media (prefers-reduced-motion:reduce){*{animation:none!important}}\n</style>\n", fontPx, t.css.String(), chatCSS.String())

	// The chat window.
	fmt.Fprintf(&b, `<rect x="0.75" y="0.75" width="%.1f" height="%.1f" rx="12" fill="%s" stroke="%s" stroke-width="1.5"/>`+"\n", width-1.5, chatH-1.5, night, slate)
	fmt.Fprintf(&b, `<path d="M0.75 12.75a12 12 0 0 1 12-12h%.1fa12 12 0 0 1 12 12v%.1fH0.75z" fill="%s"/>`+"\n", width-25.5, chatHeadH-13.5, ink)
	fmt.Fprintf(&b, `<text class="ui" x="%.1f" y="25" fill="%s" font-size="14" font-weight="700"># team-platform</text>`+"\n", chatPad, mist)
	fmt.Fprintf(&b, `<text class="ui" x="%.1f" y="25" fill="%s" font-size="12" text-anchor="end">Alice, Bob</text>`+"\n", width-chatPad, haze)
	b.WriteString(`<g clip-path="url(#chatclip)">` + "\n" + chat.String() + "</g>\n")

	fmt.Fprintf(&b, `<g class="%s" transform="translate(0 %.1f)">`+"\n", termCls, termTop)
	for _, p := range []*pane{alice, bob} {
		fmt.Fprintf(&b, `<rect x="%.1f" width="%.1f" height="%.1f" rx="10" fill="%s"/>`+"\n", p.x, paneW, termH, night)
		fmt.Fprintf(&b, `<path d="M%.1f 10a10 10 0 0 1 10-10h%.1fa10 10 0 0 1 10 10v%.0fH%.1fz" fill="%s"/>`+"\n", p.x, paneW-20, barH-10, p.x, ink)
		for i := range 3 {
			fmt.Fprintf(&b, `<circle cx="%.1f" cy="%.0f" r="6" fill="%s"/>`+"\n", p.x+20+float64(i)*20, barH/2, slate)
		}
		fmt.Fprintf(&b, `<text class="ui" x="%.1f" y="%.0f" fill="%s" font-size="12" text-anchor="middle">%s</text>`+"\n", p.x+paneW/2, barH/2+4, haze, html.EscapeString(p.title))
		b.WriteString(p.body.String())
		fmt.Fprintf(&b, `<rect x="%.2f" y="0.75" width="%.1f" height="%.1f" rx="9.25" fill="none" stroke="%s" stroke-width="1.5"/>`+"\n", p.x+0.75, paneW-1.5, termH-1.5, slate)
	}
	b.WriteString("</g>\n</svg>\n")
	return b.String()
}
