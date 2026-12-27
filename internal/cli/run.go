package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"slices"
	"strings"

	"github.com/openchack/cred-share/v2/internal/keyring"
	"github.com/openchack/cred-share/v2/internal/message"
	"github.com/openchack/cred-share/v2/internal/safefile"
)

const runUsage = "usage: cred-share run (--env NAME | --file-env NAME) [MESSAGE] -- COMMAND [ARGS...]"

// runCommand decrypts a message and runs a command with the secret in its
// environment, so the secret is used without being printed or kept: a
// text secret as a variable's value, a file as the path of a temporary
// file, readable only by the receiver and removed when the command ends.
func (a *app) runCommand(args []string) int {
	sep := slices.Index(args, "--")
	if sep < 0 || sep == len(args)-1 {
		return a.fail("%s", runUsage)
	}
	command := args[sep+1:]

	fs := a.flags("run")
	env := fs.String("env", "", "put a text secret in this environment variable")
	fileEnv := fs.String("file-env", "", "save the secret to a temporary file and put its path in this environment variable")
	if code, ok := parseFlags(fs, args[:sep]); !ok {
		return code
	}
	name := *env + *fileEnv
	if (*env == "") == (*fileEnv == "") || !validEnvName(name) {
		return a.fail("give one of --env NAME or --file-env NAME, with NAME a variable name such as DB_PASSWORD. %s", runUsage)
	}

	id, err := keyring.Load(a.home)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return a.fail("%v", err)
	}
	msg := strings.Join(fs.Args(), "")
	if msg == "" && !a.tty {
		b, err := a.readAll()
		if err != nil && !errors.Is(err, io.EOF) {
			return a.fail("reading message: %v", err)
		}
		msg = strings.TrimSpace(string(b))
	}
	if msg == "" {
		return a.fail("no message to open. %s", runUsage)
	}
	p, used, err := a.open(id, msg)
	if err != nil {
		return a.fail("%v", err)
	}

	value := ""
	if *env != "" {
		if p.Type == message.TypeFile {
			return a.fail("the message holds a file (%s); pass it with --file-env %s, which gives the command the path of a temporary copy", safefile.Name(p.Name), name)
		}
		value = strings.TrimSuffix(strings.TrimSuffix(string(p.Data), "\n"), "\r")
	} else {
		f, err := os.CreateTemp("", "cred-share-*")
		if err != nil {
			return a.fail("making a temporary file: %v", err)
		}
		defer func() { _ = os.Remove(f.Name()) }()
		if _, err := f.Write(p.Data); err != nil {
			_ = f.Close()
			return a.fail("writing the temporary file: %v", err)
		}
		if err := f.Close(); err != nil {
			return a.fail("writing the temporary file: %v", err)
		}
		value = f.Name()
	}

	// #nosec G204 G702 -- running the user's own command is what run is for
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = a.in, a.out, a.errOut
	cmd.Env = append(os.Environ(), name+"="+value)

	// Ctrl-C goes to the command too; cred-share waits for it to end, so
	// the temporary file is still removed.
	signal.Ignore(os.Interrupt)
	defer signal.Reset(os.Interrupt)
	err = cmd.Run()
	var exit *exec.ExitError
	if err == nil || errors.As(err, &exit) {
		// The command ran, so it had the secret: a one-time key is done.
		if uerr := used(); uerr != nil {
			fmt.Fprintf(a.errOut, "Error: %v\n", uerr)
		}
	}
	switch {
	case errors.As(err, &exit):
		if code := exit.ExitCode(); code > 0 {
			return code
		}
		return 1 // ended by a signal
	case err != nil:
		fmt.Fprintf(a.errOut, "Error: running %s: %v\n", command[0], err)
		return 127
	}
	return 0
}

// validEnvName reports whether name is a usable environment variable name.
func validEnvName(name string) bool {
	if name == "" || (name[0] >= '0' && name[0] <= '9') {
		return false
	}
	for _, r := range name {
		if r != '_' && (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') && (r < '0' || r > '9') {
			return false
		}
	}
	return true
}
