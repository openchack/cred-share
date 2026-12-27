// Command cred-share shares a secret or a file over an untrusted channel
// (chat, email) by encrypting it to the receiver's public key.
package main

import (
	"fmt"
	"io"
	"os"

	"golang.org/x/term"
)

// version is set at build time by the release (-X main.version=...).
var version = "dev"

func main() { os.Exit(runMain(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }

// runMain wires the app to the process: the user's home directory, and
// stdin, which is read as a terminal when it is one.
func runMain(args []string, stdin *os.File, stdout, stderr io.Writer) int {
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintf(stderr, "Error: finding home directory: %v\n", err)
		return 1
	}
	fd := int(stdin.Fd()) // #nosec G115 -- a file descriptor fits in an int
	a := &app{
		home:   home,
		in:     stdin,
		out:    stdout,
		errOut: stderr,
		tty:    term.IsTerminal(fd),
		readHidden: func() ([]byte, error) {
			b, err := term.ReadPassword(fd)
			fmt.Fprintln(stderr)
			return b, err
		},
		upd: newUpdater(isTerminal(stderr), os.Getenv),
	}
	return a.run(args)
}

// isTerminal reports whether w is a terminal: update notices only go to one.
func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	return ok && term.IsTerminal(int(f.Fd())) // #nosec G115 -- a file descriptor fits in an int
}
