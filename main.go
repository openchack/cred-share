// Command cred-share shares a secret or a file over an untrusted channel
// (chat, email) by encrypting it to the receiver's public key. The code is
// in internal/cli; this stays at the module's root so that
// `go install github.com/openchack/cred-share/v2@latest` installs it.
package main

import (
	"os"

	"github.com/openchack/cred-share/v2/internal/cli"
)

func main() { os.Exit(cli.Main(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }
