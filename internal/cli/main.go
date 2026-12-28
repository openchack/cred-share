// Package cli is cred-share's command line: it shares a secret or a file
// over an untrusted channel (chat, email) by encrypting it to the
// receiver's public key. The command itself, in the module's root, only
// calls Main.
package cli

import (
	"fmt"
	"io"
	"os"

	"golang.org/x/term"
)

// version is set at build time by the release
// (-X github.com/openchack/cred-share/v2/internal/cli.version=...).
var version = "dev"

// Main runs cred-share with args and returns its exit code. It wires the
// app to the process: the user's home directory, and stdin, which is read
// as a terminal when it is one.
func Main(args []string, stdin *os.File, stdout, stderr io.Writer) int {
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintf(stderr, "Error: finding home directory: %v\n", err)
		return 1
	}
	fd := int(stdin.Fd()) // #nosec G115 -- a file descriptor fits in an int
	tty := term.IsTerminal(fd)
	var readTerm func(show bool) (string, error)
	if tty {
		readTerm = termReader(stdin)
	}
	a := &app{
		home:     home,
		in:       stdin,
		out:      stdout,
		errOut:   stderr,
		tty:      tty,
		readTerm: readTerm,
		readHidden: func() ([]byte, error) {
			if readTerm != nil {
				s, err := readTerm(false)
				fmt.Fprintln(stderr)
				return []byte(s), err
			}
			b, err := term.ReadPassword(fd)
			fmt.Fprintln(stderr)
			return b, err
		},
		outToProgram: isPipe(stdout),
		upd:          newUpdater(isTerminal(stderr), os.Getenv),
	}
	return a.run(args)
}

// isTerminal reports whether w is a terminal: update notices only go to one.
func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	return ok && term.IsTerminal(int(f.Fd())) // #nosec G115 -- a file descriptor fits in an int
}

// isPipe reports whether w is a pipe or a socket: a program reads it, as an
// AI agent reads the commands it runs. A terminal or a file is not one.
func isPipe(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&(os.ModeNamedPipe|os.ModeSocket) != 0
}
