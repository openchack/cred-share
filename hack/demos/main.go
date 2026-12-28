// Command demos renders docs/demo.svg, an animated demo of two people
// sharing secrets with cred-share: Thakku (the receiver) and Makku (the
// sender). On top is their chat, as someone watching it would see it:
// Thakku's messages on the left, Makku's on the right. Below it are their
// two terminals, Thakku's on the left and Makku's on the right.
//
// The key and messages are real: demos builds cred-share and runs both
// exchanges at a terminal (through script(1)), with a separate home
// directory for each of them, and checks that cred-share printed what the
// demo shows and that Thakku got the password and the file back.
//
// Messages are typed into their bubbles and commands into the terminals a
// word at a time, at a person's uneven pace, and every pause is stretched
// by tempo. The SVG is animated with CSS only, so it plays wherever an
// <img> does (GitHub's README view included); prefers-reduced-motion
// shows it still.
//
// Run from the repository root: go run ./hack/demos
package main

import (
	"bytes"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Brand neutrals (https://openchack.com/brand/), on the dark theme;
// cred-share has no accent of its own.
const (
	night = "#0B1A2E" // terminal and chat background
	ink   = "#13263F" // title bars, Thakku's bubbles
	line  = "#1E3A5C" // Makku's bubbles, the divider
	mist  = "#E6EEF6" // text
	haze  = "#9FB4CC" // secondary text
	slate = "#5A6B80" // window buttons, outline
	green = "#5FD4A0" // what worked: a saved contact, a decrypted secret
)

// Layout, in SVG user units. Every terminal line gets textLength = its
// length × charW, so columns line up whichever monospace font the reader
// has.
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

	// msgShort is how much of an encrypted message the demo shows; the
	// real one runs to several terminal lines.
	msgShort = cols - 8
)

// The demo's data.
const (
	secret1 = "correct-horse-battery-staple" // #nosec G101 -- a made-up password for the demo
	// envFile is the file sent the next day: 87 bytes.
	envFile  = "DATABASE_URL=postgres://orders@db.staging.internal:5432/orders\nSTRIPE_KEY=sk_test_51Nx\n" // #nosec G101 -- made up
	envRel   = "code/orders-svc/.env.staging"                                                              // in Makku's home
	envShown = "~/" + envRel
)

// What cred-share prints at a terminal (cli.go). record checks that the
// real runs printed exactly these.
const (
	lblKey        = "Your public key (send it to the sender):"
	promptPaste   = "Paste the message from the sender, or press Enter to quit: "
	promptKey     = "Receiver's public key, or a saved name: "
	promptSecret  = "Secret (input hidden): " // #nosec G101 -- a prompt
	lineSaved     = "Saved as thakku. Next time: cred-share send thakku"
	lblSend       = "Send this message to the receiver:"
	lblDecrypted  = "Decrypted secret:"
	promptSave    = "Save file as [.env.staging]: "
	lineFileSaved = "File saved to .env.staging (87 bytes, readable only by you)"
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

// --- recording -----------------------------------------------------------

// recording is what the real exchanges printed.
type recording struct {
	key        string
	msg1, msg2 string
}

func record() recording {
	if len(envFile) != 87 {
		log.Fatalf("the demo's file is %d bytes; the demo says 87", len(envFile))
	}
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
	for _, d := range []string{thakku, makku, filepath.Join(makku, filepath.Dir(envRel))} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			log.Fatal(err)
		}
	}
	envPath := filepath.Join(makku, envRel)
	if err := os.WriteFile(envPath, []byte(envFile), 0o600); err != nil {
		log.Fatal(err)
	}
	check := func(what string, got, want []string) {
		if err := expectLines(got, want); err != nil {
			log.Fatalf("%s: %v", what, err)
		}
	}

	// Thakku's key pair is made beforehand, so the demo doesn't show a
	// first run's "No key pair found; generated one".
	keygen := exec.Command(bin, "keygen") // #nosec G204 -- our own binary
	keygen.Env = demoEnv(thakku)
	out, err := keygen.Output()
	if err != nil {
		log.Fatalf("cred-share keygen: %v", err)
	}
	var r recording
	r.key = strings.TrimSpace(string(out))

	// Day one: Thakku waits for the message while Makku sends it.
	recv := startTTY(bin, thakku, "receive")
	recv.waitFor(promptPaste)
	check("cred-share receive", ttyLines(recv.output()), []string{lblKey, r.key, "", promptPaste})

	send := startTTY(bin, makku, "send", "--save", "thakku")
	send.waitFor(promptKey)
	send.send(r.key)
	send.waitFor(promptSecret)
	send.send(secret1)
	lines := send.wait()
	if len(lines) == 5 {
		r.msg1 = lines[4]
	}
	check("cred-share send --save thakku", lines, []string{promptKey + r.key, promptSecret, lineSaved, lblSend, r.msg1})
	if !strings.HasPrefix(r.msg1, "cs1.") {
		log.Fatalf("Makku's message is %q", r.msg1)
	}

	recv.send(r.msg1)
	check("cred-share receive, pasting the message", recv.wait(),
		[]string{lblKey, r.key, "", promptPaste + r.msg1, lblDecrypted, secret1})

	// The next day: Makku sends a file to Thakku's saved key.
	send = startTTY(bin, makku, "send", "thakku", "-f", envPath)
	lines = send.wait()
	if len(lines) == 2 {
		r.msg2 = lines[1]
	}
	check("cred-share send thakku -f", lines, []string{lblSend, r.msg2})
	if !strings.HasPrefix(r.msg2, "cs1.") {
		log.Fatalf("Makku's message is %q", r.msg2)
	}

	recv = startTTY(bin, thakku, "receive", r.msg2)
	recv.waitFor(promptSave)
	recv.send("")
	check("cred-share receive MESSAGE", recv.wait(), []string{promptSave, lineFileSaved})
	saved := filepath.Join(thakku, ".env.staging")
	fi, err := os.Stat(saved)
	if err != nil {
		log.Fatal(err)
	}
	got, err := os.ReadFile(saved) // #nosec G304 -- our own temp dir
	if err != nil {
		log.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 || fi.Size() != 87 || string(got) != envFile {
		log.Fatalf("the saved file is %v, %d bytes, %q; want 0600, 87 bytes, the file sent", fi.Mode().Perm(), fi.Size(), got)
	}
	return r
}

func demoEnv(home string) []string {
	return append(os.Environ(), "HOME="+home, "USERPROFILE="+home, "CRED_SHARE_NO_UPDATE_CHECK=1")
}

// ttySession is cred-share run at a terminal, through script(1), so it
// prompts and shows what it does as it would for a person.
type ttySession struct {
	cmd  *exec.Cmd
	in   io.WriteCloser
	mu   sync.Mutex
	buf  bytes.Buffer
	done chan struct{}
}

func startTTY(bin, home string, args ...string) *ttySession {
	argv := append([]string{"script", "-q", "/dev/null", bin}, args...)
	if runtime.GOOS == "linux" { // util-linux script takes one shell command
		quoted := []string{shellQuote(bin)}
		for _, a := range args {
			quoted = append(quoted, shellQuote(a))
		}
		argv = []string{"script", "-qec", strings.Join(quoted, " "), "/dev/null"}
	}
	cmd := exec.Command(argv[0], argv[1:]...) // #nosec G204 -- our own binary, our arguments
	cmd.Env = demoEnv(home)
	cmd.Dir = home
	in, err := cmd.StdinPipe()
	if err != nil {
		log.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		log.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		log.Fatalf("running script(1): %v", err)
	}
	s := &ttySession{cmd: cmd, in: in, done: make(chan struct{})}
	go func() {
		b := make([]byte, 4096)
		for {
			n, err := out.Read(b)
			s.mu.Lock()
			s.buf.Write(b[:n])
			s.mu.Unlock()
			if err != nil {
				close(s.done)
				return
			}
		}
	}()
	return s
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func (s *ttySession) output() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.buf.String()
}

// waitFor waits until the terminal ends with text, a prompt.
func (s *ttySession) waitFor(text string) {
	deadline := time.Now().Add(20 * time.Second)
	for !strings.HasSuffix(s.output(), text) {
		if time.Now().After(deadline) {
			log.Fatalf("waited for %q; the terminal shows %q", text, s.output())
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// send types a line at the prompt, a moment after it shows (so a hidden
// prompt has turned off echo, as for a person).
func (s *ttySession) send(line string) {
	time.Sleep(300 * time.Millisecond)
	if _, err := io.WriteString(s.in, line+"\n"); err != nil {
		log.Fatal(err)
	}
}

// wait waits for cred-share to finish and gives what the terminal showed.
func (s *ttySession) wait() []string {
	select {
	case <-s.done:
	case <-time.After(20 * time.Second):
		log.Fatalf("cred-share didn't finish; the terminal shows %q", s.output())
	}
	_ = s.in.Close()
	if err := s.cmd.Wait(); err != nil {
		log.Fatalf("%v: %v; the terminal showed %q", s.cmd.Args, err, s.output())
	}
	return ttyLines(s.output())
}

// ttyLines splits what a terminal showed into lines, without carriage
// returns or the control characters script(1) adds for the end of input.
func ttyLines(raw string) []string {
	raw = strings.Map(func(r rune) rune {
		if r == '\r' || r == '\b' || r == '\x04' {
			return -1
		}
		return r
	}, raw)
	raw = strings.TrimLeft(raw, "\n")
	lines := strings.Split(raw, "\n")
	if len(lines) > 1 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// expectLines says how got differs from want, line by line, if it does.
func expectLines(got, want []string) error {
	for i := range max(len(got), len(want)) {
		var g, w string
		if i < len(got) {
			g = got[i]
		}
		if i < len(want) {
			w = want[i]
		}
		if g != w || i >= len(got) || i >= len(want) {
			return fmt.Errorf("line %d is %q, want %q (all: %q)", i+1, g, w, got)
		}
	}
	if len(got) == 0 {
		return errors.New("nothing was printed")
	}
	return nil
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

// typing slides a cover off a command as it's typed: from start, a chunk
// at a time, as typingSchedule says.
func (t *timeline) typing(start float64, text string) string {
	t.n++
	cls := fmt.Sprintf("a%d", t.n)
	at, _ := typingSchedule(text)
	fmt.Fprintf(&t.css, ".%s{animation:k%d %.2fs step-end infinite}@keyframes k%d{0%%{transform:translateX(0)}", cls, t.n, t.total, t.n)
	n := 0
	for i, c := range typingChunks(text) {
		n += utf8.RuneCountInString(c)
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
		t += float64(utf8.RuneCountInString(c)) / typeCPS * (1 + uneven)
		at = append(at, t)
	}
	return at, t
}

// --- terminals -----------------------------------------------------------

// pane is one terminal: what it shows, line by line, in two phases (the
// first exchange, then the next day); each phase starts on a clear screen.
type pane struct {
	x     float64
	title string
	row   int
	rows  int
	body  strings.Builder
	lines []termLine
}

// termLine is a line a terminal shows, and when.
type termLine struct {
	from, to float64
	text     string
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
		cls, x, y, fill, weight, float64(utf8.RuneCountInString(s))*charW, html.EscapeString(s))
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
		p.lines = append(p.lines, termLine{at, hide, l})
		p.next()
	}
}

func (p *pane) next() {
	p.row++
	p.rows = max(p.rows, p.row)
}

// cursor blinks at col on the line above (the one just shown) while the
// terminal waits for input.
func (p *pane) cursor(t *timeline, from, to float64, col int) {
	y := p.y(p.row - 1)
	fmt.Fprintf(&p.body, `<g class="%s"><rect class="blink" x="%.1f" y="%.1f" width="%.1f" height="%.0f" fill="%s"/></g>`+"\n",
		t.window(from, to), p.x+padX+float64(col)*charW, y-fontPx+1, charW, fontPx+3, mist)
}

// prompt shows "$ command", typed out from at; it returns when typing ends.
func (p *pane) prompt(t *timeline, at, hide float64, cmd string) float64 {
	x, y := p.x+padX, p.y(p.row)
	vis := t.window(at, hide)
	fmt.Fprintf(&p.body, `<g class="%s">`, vis)
	p.body.WriteString(text(x, y, "$", green, "", true))
	p.body.WriteString(text(x+2*charW, y, cmd, mist, "", false))
	fmt.Fprintf(&p.body, `<rect class="%s" x="%.1f" y="%.1f" width="%.1f" height="%.0f" fill="%s"/>`,
		t.typing(at+sec(0.4), cmd), x+2*charW, y-fontPx, float64(utf8.RuneCountInString(cmd)+1)*charW, lineH, night)
	p.body.WriteString("</g>\n")
	p.lines = append(p.lines, termLine{at, hide, "$ " + cmd})
	p.next()
	_, d := typingSchedule(cmd)
	return at + sec(0.4) + d
}

// pasted shows a prompt, with a cursor until what's pasted after it shows,
// wrapped at the terminal's width, the way a terminal shows a long paste.
func (p *pane) pasted(t *timeline, promptAt, pasteAt, hide float64, prompt, value string) {
	full := []rune(prompt + value)
	n := utf8.RuneCountInString(prompt)
	for i := 0; i < len(full); i += cols {
		chunk := full[i:min(i+cols, len(full))]
		y := p.y(p.row)
		if i == 0 {
			p.body.WriteString(text(p.x+padX, y, prompt, haze, t.window(promptAt, hide), false))
			p.lines = append(p.lines, termLine{promptAt, hide, prompt})
			if len(chunk) > n {
				p.body.WriteString(text(p.x+padX+float64(n)*charW, y, string(chunk[n:]), mist, t.window(pasteAt, hide), false))
			}
			p.next()
			p.cursor(t, promptAt, pasteAt, n)
			continue
		}
		p.body.WriteString(text(p.x+padX, y, string(chunk), mist, t.window(pasteAt, hide), false))
		p.lines = append(p.lines, termLine{pasteAt, hide, string(chunk)})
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

// --- chat ----------------------------------------------------------------

// chatMsg is one message in the chat: who sent it (empty for a divider
// such as "Next day"), when its bubble shows, and, for text, when each of
// its typingChunks is typed into it. A key or message is pasted, all at
// once, in monospace.
type chatMsg struct {
	at        float64
	typed     []float64
	who, body string
	mono      bool
}

// Chat layout: one window across both terminals.
const (
	msgsH       = 320.0 // the messages in view; older ones scroll off the top
	bubbleH     = 30.0  // a one-line message
	bubbleLineH = 18.0  // each line after the first
	bubbleGap   = 10.0
	bubbleMaxW  = 560.0
	chatHeadH   = 44.0
	chatPad     = 16.0
	avatarR     = 13.0
	sansCharW   = 7.3  // a rough, generous advance for the chat's sans-serif text
	emojiW      = 18.0 // an emoji's advance, at 14px
	scrollSecs  = 0.3 * tempo
	termTopGap  = 16.0
	appearAfter = 0.2 * tempo
)

// sansWidth estimates how wide s is in the chat's sans-serif font.
func sansWidth(s string) float64 {
	w := 0.0
	for _, r := range s {
		if r >= 0x2600 {
			w += emojiW
		} else {
			w += sansCharW
		}
	}
	return w
}

// typedLines lays a message's typingChunks out on the lines of its
// bubble, breaking only between words, and says which line each chunk
// goes on and what it is there (a chunk starting a line loses its space).
func typedLines(body string) (lines []string, lineOf []int, chunks []string) {
	maxW := bubbleMaxW - 28
	all := typingChunks(body)
	cur := ""
	for i, c := range all {
		if strings.HasPrefix(c, " ") && cur != "" {
			word := c
			for j := i + 1; j < len(all) && !strings.HasPrefix(all[j], " "); j++ {
				word += all[j]
			}
			if sansWidth(cur+word) > maxW {
				lines = append(lines, cur)
				cur = ""
				c = c[1:]
			}
		}
		cur += c
		lineOf = append(lineOf, len(lines))
		chunks = append(chunks, c)
	}
	return append(lines, cur), lineOf, chunks
}

// bubbleLines wraps a message to fit a bubble: by words for text, by
// characters for a key or message.
func bubbleLines(m chatMsg) []string {
	if m.mono {
		inner := bubbleMaxW - 28.0 // a variable, so the width rounds down
		n := int(inner / charW)
		var out []string
		for b := []rune(m.body); len(b) > 0; {
			k := min(n, len(b))
			out = append(out, string(b[:k]))
			b = b[k:]
		}
		return out
	}
	lines, _, _ := typedLines(m.body)
	return lines
}

func bubbleHeight(m chatMsg) float64 {
	if m.who == "" {
		return 22
	}
	return bubbleH + float64(len(bubbleLines(m))-1)*bubbleLineH
}

// --- the script ----------------------------------------------------------

// step is something that happens in the story, for the tests to check
// the order of.
type step struct {
	at   float64
	what string
}

// demo is the scripted exchange, timed: what each terminal shows, the
// chat's messages, and when things happen.
type demo struct {
	t               *timeline
	thakku, makku   *pane
	msgs            []chatMsg
	steps           []step
	termsAt, phase2 float64
	end             float64 // the last message is typed
}

// script plays the exchange on a loop of total seconds. Each step follows
// the one before it, so typing takes as long as it takes. The first day's
// terminals clear when the next day starts, which a first pass times.
func script(r recording, total float64) demo {
	dry := play(r, total, total)
	return play(r, total, dry.phase2)
}

func play(r recording, total, phase2 float64) demo {
	d := demo{t: &timeline{total: total}, phase2: phase2}
	t := d.t
	thakku := &pane{x: 0, title: "Thakku · receiver"}
	makku := &pane{x: paneW + gap, title: "Makku · sender"}
	d.thakku, d.makku = thakku, makku
	stepAt := func(at float64, what string) { d.steps = append(d.steps, step{at, what}) }
	// say types a message into its bubble from at; it returns when it's typed.
	say := func(at float64, who, body string) float64 {
		stepAt(at, "chat "+who+": "+body)
		sched, typed := typingSchedule(body)
		start := at + appearAfter
		for i := range sched {
			sched[i] += start
		}
		d.msgs = append(d.msgs, chatMsg{at: at, typed: sched, who: who, body: body})
		return start + typed
	}
	// paste posts a key or message at once.
	paste := func(at float64, who, body string) float64 {
		stepAt(at, "chat "+who+": "+body)
		d.msgs = append(d.msgs, chatMsg{at: at, who: who, body: body, mono: true})
		return at + appearAfter
	}
	command := func(p *pane, who string, at, hide float64, cmd string) float64 {
		stepAt(at, who+"$ "+cmd)
		return p.prompt(t, at, hide, cmd)
	}
	msg1, msg2 := short(r.msg1, msgShort), short(r.msg2, msgShort)
	// A post-quantum public key is 1,959 characters: shown, like the
	// messages, by its start.
	key := short(r.key, msgShort)

	// Day one: Thakku asks; Makku suggests cred-share.
	at := say(sec(0.5), "Thakku", "Hey Makku, could you send me the staging DB password?")
	at = say(at+sec(1.0), "Makku", "Sure, let's cred-share it. Share your cred-share public key.")
	d.termsAt = at + sec(0.8)

	at = command(thakku, "Thakku", d.termsAt+sec(0.4), phase2, "cred-share receive")
	thakku.out(t, at+sec(0.3), phase2, muted, lblKey)
	thakku.out(t, at+sec(0.3), phase2, plain, key)
	thakku.row++ // the blank line before the paste prompt
	waitAt := at + sec(0.3)
	keyInChat := paste(waitAt+sec(1.2), "Thakku", key)

	gotKey := say(keyInChat+sec(1.0), "Makku", "Got it! Encrypting the cred now, so only your private key can open it 🔐")
	at = command(makku, "Makku", gotKey+sec(1.0), phase2, "cred-share send --save thakku")
	pasteKey := at + sec(0.9)
	makku.pasted(t, at+sec(0.3), pasteKey, phase2, promptKey, key)
	secretAt := pasteKey + sec(0.9)
	savedAt := secretAt + sec(1.6)
	makku.out(t, secretAt, phase2, muted, promptSecret)
	makku.cursor(t, secretAt, savedAt, len(promptSecret))
	makku.out(t, savedAt, phase2, good, lineSaved)
	makku.out(t, savedAt, phase2, muted, lblSend)
	makku.out(t, savedAt, phase2, plain, msg1)
	msgInChat := paste(savedAt+sec(1.0), "Makku", msg1)

	pasteMsg := msgInChat + sec(1.4)
	stepAt(pasteMsg, "Thakku pastes the message")
	thakku.pasted(t, waitAt, pasteMsg, phase2, promptPaste, msg1)
	thakku.out(t, pasteMsg+sec(0.5), phase2, muted, lblDecrypted)
	thakku.out(t, pasteMsg+sec(0.5), phase2, good, secret1)
	at = say(pasteMsg+sec(1.4), "Thakku", "Got it, thanks!")

	// The next day: Makku saved Thakku's key, so only the message crosses
	// the chat. Both terminals start clear.
	d.phase2 = at + sec(2.0)
	stepAt(d.phase2, "next day")
	d.msgs = append(d.msgs, chatMsg{at: d.phase2, body: "Next day"})
	thakku.row, makku.row = 0, 0
	at = say(d.phase2+sec(0.8), "Thakku", "Morning! Could you send me the staging .env for the orders service?")
	at = say(at+sec(1.0), "Makku", "On it, give me a sec 👍")
	at = command(makku, "Makku", at+sec(1.0), total, "cred-share send thakku -f "+envShown)
	sent := at + sec(0.8)
	makku.out(t, sent, total, muted, lblSend)
	makku.out(t, sent, total, plain, msg2)
	msg2InChat := paste(sent+sec(1.0), "Makku", msg2)

	at = command(thakku, "Thakku", msg2InChat+sec(1.2), total, "cred-share receive "+short(r.msg2, 24))
	askAt := at + sec(0.4)
	savedAt = askAt + sec(1.2)
	thakku.out(t, askAt, total, muted, promptSave)
	thakku.cursor(t, askAt, savedAt, len(promptSave))
	thakku.out(t, savedAt, total, good, lineFileSaved)

	// The ending.
	at = say(savedAt+sec(1.4), "Thakku", "🚀 That was quick! No key this time?")
	at = say(at+sec(1.0), "Makku", "Saved your public key last time with your name as alias 😎")
	d.end = say(at+sec(1.0), "Thakku", "Love it. Two commands, and not a single password left in our chat history. cred-share all the way 🙌")
	return d
}

// --- rendering -----------------------------------------------------------

const altText = "A chat between Thakku and Makku above their two terminals. Thakku asks Makku for the staging DB password, and Makku suggests cred-share. Thakku runs cred-share receive and posts the public key in the chat; Makku says they're encrypting it so only Thakku's private key can open it, runs cred-share send --save thakku, types the password, and posts the encrypted message, which Thakku pastes into the waiting terminal to see the password. The next day Thakku asks for the orders service's staging .env file: Makku runs cred-share send thakku -f, with no key to ask for since it was saved, and Thakku saves the file with cred-share receive. Only a public key and encrypted messages ever cross the chat."

func render(r recording) string {
	// A first run times the script; the second lays it out on that loop,
	// with a pause on the last screen.
	total := script(r, 1).end + sec(4.0)
	d := script(r, total)
	t, thakku, makku := d.t, d.thakku, d.makku

	// Layout: the chat on top, the terminals below it.
	chatH := chatHeadH + msgsH
	termTop := chatH + termTopGap
	rows := max(thakku.rows, makku.rows)
	termH := barH + padTop + float64(rows)*lineH + 10
	height := termTop + termH

	var chatCSS strings.Builder
	chat := chatView(t, &chatCSS, d.msgs, total)

	// Terminals appear once the conversation turns to cred-share.
	termCls := t.window(d.termsAt, total)
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %.0f %.0f" width="%.0f" height="%.0f" role="img" aria-labelledby="t">`+"\n", width, height, width, height)
	fmt.Fprintf(&b, `<title id="t">%s</title>`+"\n", html.EscapeString(altText))
	fmt.Fprintf(&b, "<style>\ntext{font-family:ui-monospace,SFMono-Regular,Menlo,Consolas,'DejaVu Sans Mono',monospace;font-size:%.0fpx;white-space:pre}\n"+
		".ui{font-family:Inter,-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,'Apple Color Emoji','Segoe UI Emoji','Noto Color Emoji',sans-serif}\n"+
		".blink{animation:blink 1.2s step-end infinite}@keyframes blink{50%%{opacity:0}}\n"+
		"%s%s@media (prefers-reduced-motion:reduce){*{animation:none!important}}\n</style>\n", fontPx, t.css.String(), chatCSS.String())

	b.WriteString(chat)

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

// avatar draws a person's initial in a circle.
func avatar(b *strings.Builder, cx, cy float64, who, cls string) {
	fill, letter := slate, mist
	if who == "Makku" {
		fill, letter = haze, night
	}
	fmt.Fprintf(b, `<circle cx="%.1f" cy="%.1f" r="%.0f" fill="%s" stroke="%s" stroke-width="2"/><text class="%s" x="%.1f" y="%.1f" fill="%s" font-size="12" font-weight="700" text-anchor="middle">%s</text>`,
		cx, cy, avatarR, fill, night, cls, cx, cy+4.5, letter, who[:1])
}

// chatView draws the chat, as someone watching it sees it: both names on
// top, Thakku's messages on the left and Makku's on the right. Each
// message enters at the bottom and moves up as newer ones arrive; past the
// top it's clipped away.
func chatView(t *timeline, css *strings.Builder, msgs []chatMsg, total float64) string {
	var b strings.Builder
	w := width
	chatH := chatHeadH + msgsH
	b.WriteString(`<g class="chat">` + "\n")
	fmt.Fprintf(&b, `<clipPath id="msgs"><rect x="0" y="%.1f" width="%.1f" height="%.1f"/></clipPath>`+"\n", chatHeadH, w, msgsH)
	fmt.Fprintf(&b, `<rect x="0.75" y="0.75" width="%.1f" height="%.1f" rx="12" fill="%s" stroke="%s" stroke-width="1.5"/>`+"\n", w-1.5, chatH-1.5, night, slate)
	fmt.Fprintf(&b, `<path d="M0.75 12.75a12 12 0 0 1 12-12h%.1fa12 12 0 0 1 12 12v%.1fH0.75z" fill="%s"/>`+"\n", w-25.5, chatHeadH-13.5, ink)
	avatar(&b, chatPad+avatarR, chatHeadH/2, "Thakku", "ui")
	avatar(&b, chatPad+avatarR*2+6, chatHeadH/2, "Makku", "ui")
	fmt.Fprintf(&b, `<text class="ui" x="%.1f" y="%.1f" fill="%s" font-size="14" font-weight="700">Thakku &amp; Makku</text>`+"\n", chatPad+avatarR*3+18, chatHeadH/2+5, mist)

	bottom := chatHeadH + msgsH - 12 // where the newest message's bottom sits
	b.WriteString(`<g clip-path="url(#msgs)">` + "\n")
	for i, m := range msgs {
		cls := fmt.Sprintf("c%d", i)
		h := bubbleHeight(m)
		// Each newer message moves this one up as it shows.
		up := 0.0
		for _, n := range msgs[i+1:] {
			up += bubbleHeight(n) + bubbleGap
		}
		// Without animation, every message sits where it ends up.
		fmt.Fprintf(css, ".%s{animation:%s %.2fs linear infinite;transform:translateY(%.0fpx)}", cls, cls, total, -up)
		fmt.Fprintf(css, "@keyframes %s{0%%,%.3f%%{opacity:0;transform:translateY(8px)}%.3f%%{opacity:1;transform:translateY(0)}", cls, max(pct(m.at, total)-0.001, 0), pct(m.at+appearAfter, total))
		moved := 0.0
		for _, n := range msgs[i+1:] {
			fmt.Fprintf(css, "%.3f%%{transform:translateY(%.0fpx)}", pct(n.at, total), -moved)
			moved += bubbleHeight(n) + bubbleGap
			fmt.Fprintf(css, "%.3f%%{transform:translateY(%.0fpx)}", pct(n.at+scrollSecs, total), -moved)
		}
		fmt.Fprintf(css, "96%%{opacity:1;transform:translateY(%.0fpx)}100%%{opacity:0;transform:translateY(%.0fpx)}}\n", -moved, -moved)

		y := bottom - h
		fmt.Fprintf(&b, `<g class="%s" data-who="%s">`, cls, m.who)
		if m.who == "" {
			fmt.Fprintf(&b, `<line x1="%.1f" y1="%.1f" x2="%.1f" y2="%.1f" stroke="%s"/>`, chatPad, y+11, w-chatPad, y+11, line)
			bw := sansWidth(m.body) + 24
			fmt.Fprintf(&b, `<rect x="%.1f" y="%.1f" width="%.1f" height="22" rx="11" fill="%s" stroke="%s"/>`, w/2-bw/2, y, bw, ink, line)
			fmt.Fprintf(&b, `<text class="ui" x="%.1f" y="%.1f" fill="%s" font-size="12" font-weight="700" text-anchor="middle">%s</text>`, w/2, y+15, haze, html.EscapeString(m.body))
			b.WriteString("</g><!-- end message -->\n")
			continue
		}
		lines := bubbleLines(m)
		longest := 0.0
		for _, l := range lines {
			if m.mono {
				longest = max(longest, float64(utf8.RuneCountInString(l))*charW)
			} else {
				longest = max(longest, sansWidth(l))
			}
		}
		bw := longest + 28
		bx, fill, ax := chatPad+2*avatarR+8, ink, chatPad+avatarR
		if m.who == "Makku" {
			bx, fill, ax = w-chatPad-2*avatarR-8-bw, line, w-chatPad-avatarR
		}
		avatar(&b, ax, y+h-avatarR, m.who, "ui avatar")
		fmt.Fprintf(&b, `<rect class="bubble" x="%.1f" y="%.1f" width="%.1f" height="%.0f" rx="15" fill="%s"/>`, bx, y, bw, h, fill)
		if m.mono {
			for j, l := range lines {
				b.WriteString(text(bx+14, y+20+float64(j)*bubbleLineH, l, mist, "", false))
			}
			b.WriteString("</g><!-- end message -->\n")
			continue
		}
		// Typed a word at a time: each word shows its line so far, until
		// the next word on that line replaces it.
		_, lineOf, chunks := typedLines(m.body)
		sofar := make([]string, len(lines))
		for k, c := range chunks {
			l := lineOf[k]
			sofar[l] += c
			until := total
			if k+1 < len(chunks) && lineOf[k+1] == l {
				until = m.typed[k+1]
			}
			fmt.Fprintf(&b, `<text class="ui %s" x="%.1f" y="%.1f" fill="%s" font-size="14">%s</text>`,
				t.window(m.typed[k], until), bx+14, y+20+float64(l)*bubbleLineH, mist, html.EscapeString(sofar[l]))
		}
		b.WriteString("</g><!-- end message -->\n")
	}
	b.WriteString("</g>\n</g>\n")
	return b.String()
}
