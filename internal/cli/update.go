package cli

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"time"

	"golang.org/x/mod/semver"

	"github.com/openchack/cred-share/v2/internal/keyring"
)

// Where releases are, on GitHub.
const (
	latestReleaseAPI = "https://api.github.com/repos/openchack/cred-share/releases/latest"
	releaseDownloads = "https://github.com/openchack/cred-share/releases/download"
	latestDownloads  = "https://github.com/openchack/cred-share/releases/latest/download"
	// noUpdateCheckEnv turns the weekly check off.
	noUpdateCheckEnv = "CRED_SHARE_NO_UPDATE_CHECK"

	checkEvery = 7 * 24 * time.Hour
	// checkTimeout bounds the weekly request; checkWait is how long a
	// finished command waits for it, so the check never holds one up.
	checkTimeout = 3 * time.Second
	checkWait    = 800 * time.Millisecond
	maxBinary    = 200 << 20 // the most an archive's binary may unpack to
)

// updater knows the running version, how it was installed, and where new
// releases are. The tests point it at a local server.
type updater struct {
	current   string // the running version, such as 2.1.2; "" if unknown
	goInstall bool   // built by `go install`, which updates itself
	apiURL    string
	downloads string
	client    *http.Client
	now       func() time.Time
	exe       func() (string, error)
	// errTTY reports whether errOut is a terminal; notices only go there.
	errTTY   bool
	disabled bool
	// fileExists and lookPath look at the system, for how cred-share was
	// installed and whether cosign is there.
	fileExists func(string) bool
	lookPath   func(string) (string, error)
}

// newUpdater is the updater for the running process.
func newUpdater(errTTY bool, getenv func(string) string) *updater {
	current, goInstall := runningVersion(version, debug.ReadBuildInfo)
	return &updater{
		current:   current,
		goInstall: goInstall,
		apiURL:    latestReleaseAPI,
		downloads: releaseDownloads,
		client:    &http.Client{Timeout: 2 * time.Minute},
		now:       time.Now,
		exe:       os.Executable,
		errTTY:    errTTY,
		disabled:  getenv(noUpdateCheckEnv) != "" && getenv(noUpdateCheckEnv) != "0",
		fileExists: func(p string) bool {
			_, err := os.Stat(p)
			return err == nil
		},
		lookPath: exec.LookPath,
	}
}

// runningVersion is the version a release build was stamped with, or, for
// `go install`, the module version Go recorded. A local build has none.
func runningVersion(stamped string, buildInfo func() (*debug.BuildInfo, bool)) (v string, goInstall bool) {
	if stamped != "dev" && stamped != "" {
		return strings.TrimPrefix(stamped, "v"), false
	}
	if bi, ok := buildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" && semver.Prerelease(bi.Main.Version) == "" {
		return strings.TrimPrefix(bi.Main.Version, "v"), true
	}
	return "", false
}

// newer reports whether latest is a later version than current.
func newer(latest, current string) bool {
	return semver.Compare("v"+latest, "v"+current) > 0
}

// latest asks GitHub for the latest release (never a pre-release) and
// returns its version, without the v.
func (u *updater) latest(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.apiURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := u.client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("asking for the latest release: %s", resp.Status)
	}
	var rel struct {
		Tag string `json:"tag_name"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&rel); err != nil {
		return "", fmt.Errorf("reading the latest release: %w", err)
	}
	v := strings.TrimPrefix(rel.Tag, "v")
	if !semver.IsValid("v" + v) {
		return "", fmt.Errorf("the latest release has an unexpected tag %q", rel.Tag)
	}
	return v, nil
}

// --- the weekly check --------------------------------------------------------

func checkFile(home string) string { return filepath.Join(keyring.Dir(home), "update-check") }

// due reports whether the weekly check should run now.
func (u *updater) due(home string) bool {
	if u == nil || u.disabled || !u.errTTY || u.current == "" {
		return false
	}
	data, err := os.ReadFile(checkFile(home)) // #nosec G304 -- our own file under ~/.cred-share
	if err != nil {
		return true
	}
	last, err := time.Parse(time.RFC3339, strings.TrimSpace(string(data)))
	return err != nil || u.now().Sub(last) >= checkEvery || last.After(u.now())
}

// check looks for a newer release and returns what to tell the user, or
// "" when there's nothing to say. A check that worked is remembered, so
// the next one is a week away; one that didn't is tried again next time.
func (u *updater) check(home string) string {
	ctx, cancel := context.WithTimeout(context.Background(), checkTimeout)
	defer cancel()
	latest, err := u.latest(ctx)
	if err != nil {
		return ""
	}
	if err := os.MkdirAll(keyring.Dir(home), 0o700); err == nil {
		_ = os.WriteFile(checkFile(home), []byte(u.now().UTC().Format(time.RFC3339)+"\n"), 0o600)
	}
	if !newer(latest, u.current) {
		return ""
	}
	return fmt.Sprintf("cred-share %s is out (you have %s). Update: %s", latest, u.current, u.updateCommand())
}

// --- how cred-share was installed ------------------------------------------------

type installMethod int

const (
	selfInstalled installMethod = iota // a release download: update replaces it
	viaGo
	viaHomebrew
	viaScoop
	viaDeb
	viaRPM
)

func (u *updater) method() installMethod {
	if u.goInstall {
		return viaGo
	}
	exe, err := u.exe()
	if err != nil {
		return selfInstalled
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	p := strings.ToLower(filepath.ToSlash(exe))
	switch {
	case strings.Contains(p, "/cellar/") || strings.Contains(p, "/caskroom/") || strings.Contains(p, "/homebrew/") || strings.Contains(p, "/linuxbrew/"):
		return viaHomebrew
	case strings.Contains(p, "/scoop/"):
		return viaScoop
	case p == "/usr/bin/cred-share":
		if u.fileExists("/var/lib/dpkg/info/cred-share.list") {
			return viaDeb
		}
		return viaRPM
	}
	return selfInstalled
}

// updateCommand is what the user runs to update, for how they installed.
func (u *updater) updateCommand() string {
	arch := runtime.GOARCH
	switch u.method() {
	case viaGo:
		return "go install github.com/openchack/cred-share/v2@latest"
	case viaHomebrew:
		return "brew upgrade cred-share"
	case viaScoop:
		return "scoop update cred-share"
	case viaDeb:
		return fmt.Sprintf("curl -LO %s/cred-share_linux_%s.deb && sudo apt install ./cred-share_linux_%s.deb", latestDownloads, arch, arch)
	case viaRPM:
		return fmt.Sprintf("sudo dnf install %s/cred-share_linux_%s.rpm", latestDownloads, arch)
	}
	return "cred-share update"
}

// --- cred-share update -------------------------------------------------------

func (a *app) update(args []string) int {
	fs := a.flags("update")
	if code, ok := a.parseFlags(fs, args); !ok {
		return code
	}
	u := a.upd
	if u == nil || u.current == "" {
		return a.fail("this is a development build, with no version to update from. Install a release: https://openchack.com/projects/cred-share/")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	latest, err := u.latest(ctx)
	if err != nil {
		return a.fail("%v", err)
	}
	if !newer(latest, u.current) {
		fmt.Fprintf(a.errOut, "cred-share %s is up to date.\n", u.current)
		return 0
	}
	if cmd := u.updateCommand(); u.method() != selfInstalled {
		fmt.Fprintf(a.errOut, "cred-share %s is out (you have %s). It was installed with a package manager, so update it with that:\n    %s\n", latest, u.current, cmd)
		return 0
	}
	exe, err := u.exe()
	if err != nil {
		return a.fail("finding the running binary: %v", err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	fmt.Fprintf(a.errOut, "Downloading cred-share %s...\n", latest)
	bin, signed, err := u.download(ctx, latest)
	if err != nil {
		return a.fail("%v. cred-share was not changed.", err)
	}
	if err := replaceBinary(exe, bin); err != nil {
		return a.fail("replacing %s: %v", exe, err)
	}
	if !signed {
		fmt.Fprintln(a.errOut, "Checked the download against the release's checksums. Install cosign to have its signature checked too.")
	}
	fmt.Fprintf(a.errOut, "Updated cred-share %s → %s\n", u.current, latest)
	return 0
}

// download fetches the release archive for this system, checks it against
// the release's checksums file (and that file's signature, if cosign is
// installed), and returns the cred-share binary inside it.
func (u *updater) download(ctx context.Context, v string) (bin []byte, signed bool, err error) {
	ext := "tar.gz"
	if runtime.GOOS == "windows" {
		ext = "zip"
	}
	archive := fmt.Sprintf("cred-share_%s_%s_%s.%s", v, runtime.GOOS, runtime.GOARCH, ext)
	sums := fmt.Sprintf("cred-share_%s_checksums.txt", v)
	base := u.downloads + "/v" + v + "/"

	sumData, err := u.get(ctx, base+sums)
	if err != nil {
		return nil, false, err
	}
	if cosign, err := u.lookPath("cosign"); err == nil {
		if err := u.verifySignature(ctx, cosign, base+sums+".sigstore.json", sumData); err != nil {
			return nil, false, err
		}
		signed = true
	}
	want := ""
	for _, line := range strings.Split(string(sumData), "\n") {
		if f := strings.Fields(line); len(f) == 2 && f[1] == archive {
			want = f[0]
		}
	}
	if want == "" {
		return nil, false, fmt.Errorf("the %s release has no build for %s/%s", v, runtime.GOOS, runtime.GOARCH)
	}
	data, err := u.get(ctx, base+archive)
	if err != nil {
		return nil, false, err
	}
	got := sha256.Sum256(data)
	if hex.EncodeToString(got[:]) != want {
		return nil, false, fmt.Errorf("the download of %s doesn't match its checksum", archive)
	}
	bin, err = binaryFrom(archive, data)
	return bin, signed, err
}

func (u *updater) get(ctx context.Context, url string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	resp, err := u.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("downloading %s: %w", filepath.Base(url), err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("downloading %s: %s", filepath.Base(url), resp.Status)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxBinary))
}

// verifySignature checks the checksums file's keyless cosign signature:
// it must come from this repository's release workflow, for a v* tag.
func (u *updater) verifySignature(ctx context.Context, cosign, bundleURL string, sums []byte) error {
	bundle, err := u.get(ctx, bundleURL)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "cred-share-update-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	sumsPath, bundlePath := filepath.Join(dir, "checksums.txt"), filepath.Join(dir, "checksums.txt.sigstore.json")
	if err := os.WriteFile(sumsPath, sums, 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(bundlePath, bundle, 0o600); err != nil {
		return err
	}
	// #nosec G204 -- cosign from PATH, with fixed arguments and our own temp files
	cmd := exec.CommandContext(ctx, cosign, "verify-blob", sumsPath,
		"--bundle", bundlePath,
		"--certificate-identity-regexp", `^https://github.com/openchack/cred-share/\.github/workflows/release\.yml@refs/tags/v`,
		"--certificate-oidc-issuer", "https://token.actions.githubusercontent.com")
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("the release's signature didn't verify: %s", strings.TrimSpace(string(out)))
	}
	return nil
}

// binaryFrom takes the cred-share binary out of a release archive.
func binaryFrom(name string, data []byte) ([]byte, error) {
	want := "cred-share"
	if strings.HasSuffix(name, ".zip") {
		want = "cred-share.exe"
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", name, err)
		}
		for _, f := range zr.File {
			if filepath.Base(f.Name) == want {
				rc, err := f.Open()
				if err != nil {
					return nil, err
				}
				defer func() { _ = rc.Close() }()
				return readBinary(rc)
			}
		}
		return nil, fmt.Errorf("%s has no %s", name, want)
	}
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", name, err)
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, fmt.Errorf("%s has no %s", name, want)
		}
		if err != nil {
			return nil, fmt.Errorf("reading %s: %w", name, err)
		}
		if h.Typeflag == tar.TypeReg && filepath.Base(h.Name) == want {
			return readBinary(tr)
		}
	}
}

func readBinary(r io.Reader) ([]byte, error) {
	b, err := io.ReadAll(io.LimitReader(r, maxBinary+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxBinary {
		return nil, errors.New("the binary in the archive is too large")
	}
	return b, nil
}

// replaceBinary puts bin in place of the file at exe: written next to it,
// then renamed over it, so a failure leaves the old one. Windows can't
// overwrite a running program, so there the old one is moved aside first.
func replaceBinary(exe string, bin []byte) error {
	dir := filepath.Dir(exe)
	tmp, err := os.CreateTemp(dir, ".cred-share-update-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(bin); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o755); err != nil { // #nosec G302 -- an executable
		return err
	}
	if runtime.GOOS == "windows" {
		old := exe + ".old"
		_ = os.Remove(old)
		if err := os.Rename(exe, old); err != nil {
			return err
		}
	}
	return os.Rename(tmp.Name(), exe)
}
