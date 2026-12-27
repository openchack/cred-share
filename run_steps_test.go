package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/cucumber/godog"
)

// The run scenarios' stand-in command is this test binary, run as
// TestHelperProcess, so the scenarios run the same on every OS. It writes
// what it saw to a record file: a variable's sha256 (never the value),
// or a file's path, permissions and contents.
const helperEnv = "CRED_SHARE_TEST_HELPER"

func helperCommand(args ...string) []string {
	return append([]string{os.Args[0], "-test.run=^TestHelperProcess$", "--"}, args...)
}

func (w *world) record() string { return filepath.Join(w.root, "command-record") }

func (w *world) runCommand(flag, name string, command ...string) error {
	if err := os.Setenv(helperEnv, "1"); err != nil {
		return err
	}
	defer func() { _ = os.Unsetenv(helperEnv) }()
	args := append([]string{"run", flag, name, w.msg, "--"}, command...)
	w.run(w.receiver, "", args...)
	return nil
}

func (w *world) runWithEnv(name string) error {
	return w.runCommand("--env", name, helperCommand("env", name, w.record())...)
}

func (w *world) runExiting(code int, name string) error {
	return w.runCommand("--env", name, helperCommand("exit", strconv.Itoa(code))...)
}

func (w *world) runWithFileEnv(name string) error {
	return w.runCommand("--file-env", name, helperCommand("file", name, w.record())...)
}

func (w *world) commandSawEnv(name, want string) error {
	if err := w.ok(); err != nil {
		return err
	}
	got, err := os.ReadFile(w.record())
	if err != nil {
		return fmt.Errorf("the command didn't run: %v", err)
	}
	sum := sha256.Sum256([]byte(want))
	if string(got) != hex.EncodeToString(sum[:]) {
		return fmt.Errorf("the command didn't see %s set to %q", name, want)
	}
	return nil
}

func (w *world) exitsWith(code int) error {
	if w.last.code != code {
		return fmt.Errorf("cred-share exited %d, want %d: %s", w.last.code, code, w.last.stderr)
	}
	return nil
}

// fileRecord is what the command recorded of the file it was given.
func (w *world) fileRecord() (path string, perm os.FileMode, data string, err error) {
	if err := w.ok(); err != nil {
		return "", 0, "", err
	}
	b, err := os.ReadFile(w.record())
	if err != nil {
		return "", 0, "", fmt.Errorf("the command didn't run: %v", err)
	}
	parts := strings.SplitN(string(b), "\n", 3)
	if len(parts) != 3 {
		return "", 0, "", fmt.Errorf("the command's record is %q", b)
	}
	m, err := strconv.ParseUint(parts[1], 8, 32)
	return parts[0], os.FileMode(m), parts[2], err
}

func (w *world) commandReadFile(want, _ string) error {
	_, _, data, err := w.fileRecord()
	if err == nil && data != want {
		err = fmt.Errorf("the command read %q, want %q", data, want)
	}
	return err
}

func (w *world) thatFileOwnerOnly() error {
	_, perm, _, err := w.fileRecord()
	if err == nil && runtime.GOOS != "windows" && perm&0o077 != 0 {
		err = fmt.Errorf("the file's permissions were %o", perm)
	}
	return err
}

func (w *world) thatFileGone() error {
	path, _, _, err := w.fileRecord()
	if err != nil {
		return err
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		return fmt.Errorf("%s is still there: %v", path, err)
	}
	return nil
}

func (w *world) notSavedToFile(secret string) error {
	files, err := filesUnder(w.root)
	if err != nil {
		return err
	}
	for path := range files {
		if b, err := os.ReadFile(path); err == nil && bytes.Contains(b, []byte(secret)) { // #nosec G304 -- test files
			return fmt.Errorf("%s holds %q", path, secret)
		}
	}
	return nil
}

func initRunSteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the receiver runs a command with the secret in "([^"]*)"$`, w.runWithEnv)
	sc.Step(`^the receiver runs a command that exits with (\d+), with the secret in "([^"]*)"$`, w.runExiting)
	sc.Step(`^the receiver runs a command with the file's path in "([^"]*)"$`, w.runWithFileEnv)
	sc.Step(`^the command saw "([^"]*)" set to "([^"]*)"$`, w.commandSawEnv)
	sc.Step(`^cred-share exits with (\d+)$`, w.exitsWith)
	sc.Step(`^the command read "([^"]*)" from the file named by "([^"]*)"$`, w.commandReadFile)
	sc.Step(`^that file was readable only by the receiver$`, w.thatFileOwnerOnly)
	sc.Step(`^that file is gone once the command has ended$`, w.thatFileGone)
	sc.Step(`^"([^"]*)" wasn't saved to a file$`, w.notSavedToFile)
}
