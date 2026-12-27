package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
	"time"

	"github.com/openchack/cred-share/v2/internal/keyring"
)

func TestRunningVersion(t *testing.T) {
	info := func(v string) func() (*debug.BuildInfo, bool) {
		return func() (*debug.BuildInfo, bool) { return &debug.BuildInfo{Main: debug.Module{Version: v}}, true }
	}
	none := func() (*debug.BuildInfo, bool) { return nil, false }
	for _, tc := range []struct {
		stamped string
		info    func() (*debug.BuildInfo, bool)
		want    string
		goInst  bool
	}{
		{"2.1.2", none, "2.1.2", false},
		{"v2.1.2", none, "2.1.2", false},
		{"dev", info("v2.3.0"), "2.3.0", true},
		{"dev", info("(devel)"), "", false},
		{"dev", info("v2.3.1-0.20270101000000-abcdef123456"), "", false},
		{"dev", none, "", false},
	} {
		got, goInst := runningVersion(tc.stamped, tc.info)
		if got != tc.want || goInst != tc.goInst {
			t.Errorf("runningVersion(%q) = %q, %v; want %q, %v", tc.stamped, got, goInst, tc.want, tc.goInst)
		}
	}
}

func TestNewer(t *testing.T) {
	for _, tc := range []struct {
		latest, current string
		want            bool
	}{
		{"2.3.0", "2.1.2", true},
		{"2.10.0", "2.9.9", true},
		{"2.1.2", "2.1.2", false},
		{"2.1.1", "2.1.2", false},
	} {
		if got := newer(tc.latest, tc.current); got != tc.want {
			t.Errorf("newer(%s, %s) = %v", tc.latest, tc.current, got)
		}
	}
}

func TestNewUpdaterDisabledByEnv(t *testing.T) {
	for v, want := range map[string]bool{"": false, "0": false, "1": true, "yes": true} {
		u := newUpdater(true, func(k string) string {
			if k == noUpdateCheckEnv {
				return v
			}
			return ""
		})
		if u.disabled != want {
			t.Errorf("%s=%q: disabled = %v, want %v", noUpdateCheckEnv, v, u.disabled, want)
		}
	}
}

func TestUpdateCommandFollowsTheInstall(t *testing.T) {
	arch := runtime.GOARCH
	for _, tc := range []struct {
		exe       string
		dpkg, goI bool
		want      string
	}{
		{"/opt/homebrew/Caskroom/cred-share/2.1.2/cred-share", false, false, "brew upgrade cred-share"},
		{"/usr/local/Cellar/cred-share/2.0.0/bin/cred-share", false, false, "brew upgrade cred-share"},
		{"/home/linuxbrew/.linuxbrew/bin/cred-share", false, false, "brew upgrade cred-share"},
		{`C:\Users\t\scoop\apps\cred-share\current\cred-share.exe`, false, false, "scoop update cred-share"},
		{"/usr/bin/cred-share", true, false, "sudo apt install ./cred-share_linux_" + arch + ".deb"},
		{"/usr/bin/cred-share", false, false, "sudo dnf install " + latestDownloads + "/cred-share_linux_" + arch + ".rpm"},
		{"/home/t/go/bin/cred-share", false, true, "go install github.com/openchack/cred-share/v2@latest"},
		{"/home/t/.local/bin/cred-share", false, false, "cred-share update"},
	} {
		u := &updater{
			goInstall:  tc.goI,
			exe:        func() (string, error) { return filepath.FromSlash(strings.ReplaceAll(tc.exe, `\`, "/")), nil },
			fileExists: func(string) bool { return tc.dpkg },
		}
		if got := u.updateCommand(); !strings.Contains(got, tc.want) {
			t.Errorf("%s: updateCommand() = %q, want %q", tc.exe, got, tc.want)
		}
	}
	u := &updater{exe: func() (string, error) { return "", errors.New("no") }}
	if got := u.updateCommand(); got != "cred-share update" {
		t.Errorf("unknown exe: %q", got)
	}
}

func TestDueReadsTheLastCheck(t *testing.T) {
	home := t.TempDir()
	now := time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)
	u := &updater{current: "2.1.2", errTTY: true, now: func() time.Time { return now }}
	if !u.due(home) {
		t.Error("never checked: not due")
	}
	if err := os.MkdirAll(keyring.Dir(home), 0o700); err != nil {
		t.Fatal(err)
	}
	for saved, want := range map[string]bool{
		now.Add(-time.Hour).Format(time.RFC3339):          false,
		now.Add(-8 * 24 * time.Hour).Format(time.RFC3339): true,
		now.Add(48 * time.Hour).Format(time.RFC3339):      true, // a clock that went back
		"garbage": true,
	} {
		if err := os.WriteFile(checkFile(home), []byte(saved), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := u.due(home); got != want {
			t.Errorf("last check %q: due = %v, want %v", saved, got, want)
		}
	}
	var nilU *updater
	if nilU.due(home) {
		t.Error("a nil updater is due")
	}
}

func TestLatestRejectsBadAnswers(t *testing.T) {
	for name, h := range map[string]http.HandlerFunc{
		"status": func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "rate limited", http.StatusForbidden) },
		"json":   func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "<html>") },
		"tag":    func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, `{"tag_name":"nightly"}`) },
	} {
		srv := httptest.NewServer(h)
		u := &updater{apiURL: srv.URL, client: srv.Client()}
		if v, err := u.latest(context.Background()); err == nil {
			t.Errorf("%s: latest() = %q, want an error", name, v)
		}
		srv.Close()
	}
}

func TestBinaryFromArchives(t *testing.T) {
	name, data, err := releaseArchive("9.9.9")
	if err != nil {
		t.Fatal(err)
	}
	got, err := binaryFrom(name, data)
	if err != nil || !bytes.Equal(got, releaseBinary("9.9.9")) {
		t.Fatalf("binaryFrom = %q, %v", got, err)
	}
	if _, err := binaryFrom("x.tar.gz", []byte("not gzip")); err == nil {
		t.Error("a broken tar.gz was read")
	}
	if _, err := binaryFrom("x.zip", []byte("not zip")); err == nil {
		t.Error("a broken zip was read")
	}
	if _, err := readBinary(strings.NewReader("")); err != nil {
		t.Error(err)
	}
}

func TestUpdateOfADevBuildFails(t *testing.T) {
	var errOut bytes.Buffer
	a := &app{home: t.TempDir(), in: strings.NewReader(""), out: &bytes.Buffer{}, errOut: &errOut}
	if code := a.run([]string{"update"}); code == 0 || !strings.Contains(errOut.String(), "development build") {
		t.Errorf("code %d, stderr %q", code, errOut.String())
	}
}

func TestReplaceBinaryKeepsTheOldOneOnFailure(t *testing.T) {
	if err := replaceBinary(filepath.Join(t.TempDir(), "missing-dir", "cred-share"), []byte("x")); err == nil {
		t.Error("replaced a binary in a directory that doesn't exist")
	}
}

// fakeCosign is a cosign stand-in that passes or fails verification.
func fakeCosign(t *testing.T, ok bool) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("uses a shell script")
	}
	exit := "0"
	if !ok {
		exit = "1"
	}
	p := filepath.Join(t.TempDir(), "cosign")
	script := "#!/bin/sh\n[ \"$1\" = verify-blob ] && [ -f \"$2\" ] && [ -f \"$4\" ] || exit 2\necho 'Verified OK? " + exit + "'\nexit " + exit + "\n"
	if err := os.WriteFile(p, []byte(script), 0o700); err != nil { // #nosec G306 -- a test script
		t.Fatal(err)
	}
	return p
}

func TestDownloadChecksTheSignatureWithCosign(t *testing.T) {
	rel := &releases{latest: "2.3.0"}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, ".sigstore.json") {
			fmt.Fprint(w, `{"bundle":true}`)
			return
		}
		rel.ServeHTTP(w, r)
	}))
	defer srv.Close()
	for _, ok := range []bool{true, false} {
		cosign := fakeCosign(t, ok)
		u := &updater{downloads: srv.URL + "/download", client: srv.Client(),
			lookPath: func(string) (string, error) { return cosign, nil }}
		bin, signed, err := u.download(context.Background(), "2.3.0")
		if ok && (err != nil || !signed || !bytes.Equal(bin, releaseBinary("2.3.0"))) {
			t.Errorf("a good signature: %q, signed %v, %v", bin, signed, err)
		}
		if !ok && (err == nil || !strings.Contains(err.Error(), "signature")) {
			t.Errorf("a bad signature: %v", err)
		}
	}
}

func TestDownloadOfAMissingBuild(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "abc  cred-share_2.3.0_plan9_mips.tar.gz\n")
	}))
	defer srv.Close()
	u := &updater{downloads: srv.URL, client: srv.Client(), lookPath: func(string) (string, error) { return "", errors.New("none") }}
	if _, _, err := u.download(context.Background(), "2.3.0"); err == nil || !strings.Contains(err.Error(), "no build") {
		t.Errorf("err = %v", err)
	}
}
