package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
)

// TestHelperProcess is the command the run scenarios start; see
// helperCommand. Run as a normal test, it does nothing.
func TestHelperProcess(*testing.T) {
	if os.Getenv(helperEnv) != "1" {
		return
	}
	args := os.Args
	for i, a := range args {
		if a == "--" {
			args = args[i+1:]
			break
		}
	}
	switch args[0] {
	case "env":
		sum := sha256.Sum256([]byte(os.Getenv(args[1])))
		_ = os.WriteFile(args[2], []byte(hex.EncodeToString(sum[:])), 0o600)
	case "file":
		path := os.Getenv(args[1])
		fi, err := os.Stat(path)
		data, err2 := os.ReadFile(path) // #nosec G304 -- the file cred-share made
		if err != nil || err2 != nil {
			os.Exit(9)
		}
		_ = os.WriteFile(args[2], fmt.Appendf(nil, "%s\n%o\n%s", path, fi.Mode().Perm(), data), 0o600)
	case "exit":
		n, _ := strconv.Atoi(args[1])
		os.Exit(n)
	}
	os.Exit(0)
}

func TestValidEnvName(t *testing.T) {
	for name, want := range map[string]bool{"DB_PASSWORD": true, "_x1": true, "": false, "1X": false, "A-B": false, "A=B": false} {
		if validEnvName(name) != want {
			t.Errorf("validEnvName(%q) != %v", name, want)
		}
	}
}

func TestRunRefusesBadUse(t *testing.T) {
	home := t.TempDir()
	key := publicKey(t, home)
	msg := lastLine(runCLI(t, t.TempDir(), key+"\nhunter2", "send").stdout)
	for _, tc := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"run", "--env", "X", msg}, 1, "usage"},
		{[]string{"run", "--env", "X", msg, "--"}, 1, "usage"},
		{[]string{"run", "--env", "X", "--file-env", "Y", msg, "--", "true"}, 1, "one of --env"},
		{[]string{"run", "--env", "A-B", msg, "--", "true"}, 1, "variable name"},
		{[]string{"run", "--env", "X", "--", "true"}, 1, "no message"},
		{[]string{"run", "--env", "X", "cs1.nonsense", "--", "true"}, 1, "Error"},
		{[]string{"run", "--env", "X", msg, "--", "no-such-command-cred-share"}, 127, "running no-such-command"},
	} {
		r := runCLI(t, home, "", tc.args...)
		if r.code != tc.code || !strings.Contains(r.stderr, tc.want) || strings.Contains(r.stdout+r.stderr, "hunter2") {
			t.Errorf("%v: code %d, stderr %q", tc.args[1:len(tc.args)-1], r.code, r.stderr)
		}
	}
}
