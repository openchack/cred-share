package cli

import (
	"errors"
	"io"
	"unicode/utf8"
)

// termLines reads lines typed or pasted at a terminal that has been taken
// out of canonical (line) mode, doing the line editing the terminal would.
// In canonical mode macOS takes at most 1,024 characters a line
// (MAX_CANON), fewer than a post-quantum public key (1,959) or a message to
// one; the rest of a longer paste is dropped, Enter with it.
type termLines struct {
	in      io.Reader // the terminal
	echo    io.Writer // where typed characters are shown
	pending []byte    // read past the end of the last line: the rest of a paste
}

const (
	keyEOF       = 0x04 // Ctrl-D
	keyBackspace = 0x08 // Ctrl-H
	keyKill      = 0x15 // Ctrl-U
	keyDelete    = 0x7f // the Backspace key on most terminals
)

// readLine reads one line, without its line ending, showing what's typed
// if show is set. Ctrl-D on an empty line is io.EOF.
func (t *termLines) readLine(show bool) (string, error) {
	var line []byte
	erase := func(n int) {
		if show {
			for range n {
				_, _ = io.WriteString(t.echo, "\b \b")
			}
		}
	}
	buf := make([]byte, 4096)
	for {
		if len(t.pending) == 0 {
			n, err := t.in.Read(buf)
			t.pending = append(t.pending, buf[:n]...)
			if n == 0 {
				if err == nil {
					continue
				}
				if errors.Is(err, io.EOF) && len(line) > 0 {
					return string(line), nil
				}
				return string(line), err
			}
		}
		b := t.pending[0]
		t.pending = t.pending[1:]
		switch b {
		case '\r', '\n':
			if b == '\r' && len(t.pending) > 0 && t.pending[0] == '\n' {
				t.pending = t.pending[1:]
			}
			if show {
				_, _ = io.WriteString(t.echo, "\r\n")
			}
			return string(line), nil
		case keyDelete, keyBackspace:
			if len(line) > 0 {
				_, size := utf8.DecodeLastRune(line)
				line = line[:len(line)-size]
				erase(1)
			}
		case keyKill:
			erase(utf8.RuneCount(line))
			line = line[:0]
		case keyEOF:
			if len(line) == 0 {
				return "", io.EOF
			}
		default:
			line = append(line, b)
			if show {
				_, _ = t.echo.Write([]byte{b})
			}
		}
	}
}
