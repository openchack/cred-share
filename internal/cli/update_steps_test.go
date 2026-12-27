package cli

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"time"

	"github.com/cucumber/godog"

	"github.com/openchack/cred-share/v2/internal/keyring"
)

// releases is a stand-in for GitHub's releases, for the update scenarios:
// it serves the latest release's tag, its checksums and its archive.
type releases struct {
	srv         *httptest.Server
	latest      string
	tampered    bool
	unreachable bool
	asked       atomic.Int32 // requests for the latest release
}

func releaseBinary(v string) []byte { return []byte("cred-share binary " + v + "\n") }

func releaseArchive(v string) (name string, data []byte, err error) {
	var buf bytes.Buffer
	if runtime.GOOS == "windows" {
		name = fmt.Sprintf("cred-share_%s_%s_%s.zip", v, runtime.GOOS, runtime.GOARCH)
		zw := zip.NewWriter(&buf)
		f, err := zw.Create("cred-share.exe")
		if err == nil {
			_, err = f.Write(releaseBinary(v))
		}
		if err == nil {
			err = zw.Close()
		}
		return name, buf.Bytes(), err
	}
	name = fmt.Sprintf("cred-share_%s_%s_%s.tar.gz", v, runtime.GOOS, runtime.GOARCH)
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, f := range []struct{ name, body string }{{"README.md", "readme"}, {"cred-share", string(releaseBinary(v))}} {
		if err := tw.WriteHeader(&tar.Header{Name: f.name, Mode: 0o755, Size: int64(len(f.body)), Typeflag: tar.TypeReg}); err != nil {
			return "", nil, err
		}
		if _, err := tw.Write([]byte(f.body)); err != nil {
			return "", nil, err
		}
	}
	if err := tw.Close(); err != nil {
		return "", nil, err
	}
	err = gz.Close()
	return name, buf.Bytes(), err
}

func (r *releases) ServeHTTP(rw http.ResponseWriter, req *http.Request) {
	v := r.latest
	if req.URL.Path == "/latest" {
		r.asked.Add(1)
		fmt.Fprintf(rw, `{"tag_name":"v%s","name":"cred-share %s"}`, v, v)
		return
	}
	name, data, err := releaseArchive(v)
	if err != nil {
		http.Error(rw, err.Error(), http.StatusInternalServerError)
		return
	}
	sum := sha256.Sum256(data)
	switch req.URL.Path {
	case "/download/v" + v + "/cred-share_" + v + "_checksums.txt":
		fmt.Fprintf(rw, "%s  cred-share_%s_other.tar.gz\n%s  %s\n", strings.Repeat("0", 64), v, hex.EncodeToString(sum[:]), name)
	case "/download/v" + v + "/" + name:
		if r.tampered {
			data = append(data[:len(data):len(data)], 0)
		}
		_, _ = rw.Write(data)
	default:
		http.NotFound(rw, req)
	}
}

// installed is cred-share as it is on someone's computer for the update
// scenarios: a binary somewhere, and a home with the time of the last check.
type installed struct {
	p        *person
	version  string
	exe      string
	before   []byte
	disabled bool
	now      time.Time
}

func (w *world) installedFromDownload(v string) (err error) {
	if w.inst.p, err = w.newPerson("someone"); err != nil {
		return err
	}
	w.inst.version = v
	w.inst.now = time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC)
	return w.installAt(filepath.Join(w.root, "someone", "bin", "cred-share"))
}

func (w *world) installAt(exe string) error {
	if err := os.MkdirAll(filepath.Dir(exe), 0o700); err != nil {
		return err
	}
	w.inst.exe, w.inst.before = exe, releaseBinary(w.inst.version)
	return os.WriteFile(exe, w.inst.before, 0o700) // #nosec G306 -- a stand-in binary in a test dir
}

func (w *world) installedWithHomebrew() error {
	return w.installAt(filepath.Join(w.root, "opt", "homebrew", "Caskroom", "cred-share", w.inst.version, "cred-share"))
}

func (w *world) latestRelease(v string) error {
	if w.rel == nil {
		w.rel = &releases{}
		w.rel.srv = httptest.NewServer(w.rel)
	}
	w.rel.latest = v
	return nil
}

func (w *world) lastCheck(ago time.Duration) error {
	if err := os.MkdirAll(keyring.Dir(w.inst.p.home), 0o700); err != nil {
		return err
	}
	return os.WriteFile(checkFile(w.inst.p.home), []byte(w.inst.now.Add(-ago).Format(time.RFC3339)), 0o600)
}

func (w *world) noCheckForAWeek() error     { return w.lastCheck(8 * 24 * time.Hour) }
func (w *world) checkTwoDaysAgo() error     { return w.lastCheck(2 * 24 * time.Hour) }
func (w *world) releasesUnreachable() error { w.rel.unreachable = true; return nil }
func (w *world) checkTurnedOff() error      { w.inst.disabled = true; return nil }
func (w *world) archiveTampered() error     { w.rel.tampered = true; return nil }

// runInstalled runs the installed cred-share, with stderr a terminal or not.
func (w *world) runInstalled(command string, errTTY bool) error {
	apiURL := w.rel.srv.URL + "/latest"
	if w.rel.unreachable {
		apiURL = "http://127.0.0.1:1/latest"
	}
	var out, errOut bytes.Buffer
	a := &app{home: w.inst.p.home, in: strings.NewReader(""), out: &out, errOut: &errOut}
	a.upd = &updater{
		current:    w.inst.version,
		apiURL:     apiURL,
		downloads:  w.rel.srv.URL + "/download",
		client:     w.rel.srv.Client(),
		now:        func() time.Time { return w.inst.now },
		exe:        func() (string, error) { return w.inst.exe, nil },
		errTTY:     errTTY,
		disabled:   w.inst.disabled,
		fileExists: func(string) bool { return false },
		lookPath:   func(string) (string, error) { return "", errors.New("no cosign here") },
	}
	w.last = stepResult{code: a.run(strings.Fields(command)), stdout: out.String(), stderr: errOut.String()}
	return nil
}

func (w *world) runsOnTerminal(command string) error  { return w.runInstalled(command, true) }
func (w *world) runsIntoProgram(command string) error { return w.runInstalled(command, false) }

func (w *world) succeeds() error {
	if w.last.code != 0 {
		return fmt.Errorf("it exited %d: %s", w.last.code, w.last.stderr)
	}
	return nil
}

func (w *world) toldUpdate(s string) error {
	if !strings.Contains(w.last.stderr, s) {
		return fmt.Errorf("stderr doesn't say %q: %q", s, w.last.stderr)
	}
	return nil
}

func (w *world) checkSaved() error {
	data, err := os.ReadFile(checkFile(w.inst.p.home))
	if err != nil {
		return err
	}
	if got := strings.TrimSpace(string(data)); got != w.inst.now.Format(time.RFC3339) {
		return fmt.Errorf("the saved check time is %q, not %s", got, w.inst.now.Format(time.RFC3339))
	}
	return nil
}

func (w *world) noRequest() error {
	if n := w.rel.asked.Load(); n != 0 {
		return fmt.Errorf("the latest release was asked for %d times", n)
	}
	return nil
}

func (w *world) nothingAboutUpdates() error {
	for _, s := range []string{"is out", "Update:"} {
		if strings.Contains(w.last.stderr, s) {
			return fmt.Errorf("stderr mentions updates: %q", w.last.stderr)
		}
	}
	return nil
}

func (w *world) binaryIs(want []byte) error {
	got, err := os.ReadFile(w.inst.exe)
	if err != nil {
		return err
	}
	if !bytes.Equal(got, want) {
		return fmt.Errorf("the installed binary is %q, want %q", got, want)
	}
	if runtime.GOOS != "windows" {
		if fi, err := os.Stat(w.inst.exe); err != nil || fi.Mode().Perm()&0o100 == 0 {
			return fmt.Errorf("the installed binary isn't executable: %v %v", fi.Mode(), err)
		}
	}
	return nil
}

func (w *world) binaryIsRelease(v string) error { return w.binaryIs(releaseBinary(v)) }
func (w *world) binaryUnchanged() error         { return w.binaryIs(w.inst.before) }

func initUpdateSteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^cred-share "([^"]*)" is installed from a release download$`, w.installedFromDownload)
	sc.Step(`^cred-share was installed with Homebrew$`, w.installedWithHomebrew)
	sc.Step(`^"([^"]*)" is the latest release$`, w.latestRelease)
	sc.Step(`^no update check has run for seven days$`, w.noCheckForAWeek)
	sc.Step(`^an update check ran two days ago$`, w.checkTwoDaysAgo)
	sc.Step(`^the latest release can't be reached$`, w.releasesUnreachable)
	sc.Step(`^the update check is turned off$`, w.checkTurnedOff)
	sc.Step(`^the 2\.3\.0 archive has been tampered with$`, w.archiveTampered)
	sc.Step(`^someone runs "([^"]*)" on a terminal$`, w.runsOnTerminal)
	sc.Step(`^someone runs "([^"]*)" with output to a program$`, w.runsIntoProgram)
	sc.Step(`^someone runs "([^"]*)"$`, w.runsOnTerminal)
	sc.Step(`^it succeeds$`, w.succeeds)
	sc.Step(`^they are told "([^"]*)"$`, w.toldUpdate)
	sc.Step(`^the time of the check is saved$`, w.checkSaved)
	sc.Step(`^no request is made for the latest release$`, w.noRequest)
	sc.Step(`^nothing about updates is printed$`, w.nothingAboutUpdates)
	sc.Step(`^the installed binary is the ([0-9.]+) release's$`, w.binaryIsRelease)
	sc.Step(`^the installed binary is unchanged$`, w.binaryUnchanged)
}
