// Command cred-share shares a secret or a file over an untrusted channel
// (chat, email) by encrypting it to the receiver's public key.
package main

import (
	"fmt"
	"os"

	"golang.org/x/term"
)

// version is set at build time by the release (-X main.version=...).
var version = "dev"

func main() {
	home, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: finding home directory: %v\n", err)
		os.Exit(1)
	}
	fd := int(os.Stdin.Fd()) // #nosec G115 -- a file descriptor fits in an int
	a := &app{
		home:   home,
		in:     os.Stdin,
		out:    os.Stdout,
		errOut: os.Stderr,
		tty:    term.IsTerminal(fd),
		readHidden: func() ([]byte, error) {
			b, err := term.ReadPassword(fd)
			fmt.Fprintln(os.Stderr)
			return b, err
		},
	}
	os.Exit(a.run(os.Args[1:]))
}
