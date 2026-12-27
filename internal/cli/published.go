package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/openchack/cred-share/v2/internal/contact"
	"github.com/openchack/cred-share/v2/internal/keyring"
)

// Sending to published SSH keys: -to gh:thakku reads the SSH public keys
// GitHub publishes for thakku, at https://github.com/thakku.keys, and
// encrypts to every one cred-share can use. The keys are remembered per
// store:user, so if they change the sender is warned rather than silently
// encrypting to new keys.

const (
	maxKeysSize   = 64 << 10 // a keys page larger than this isn't one
	keysTimeout   = 10 * time.Second
	knownKeysFile = "known_keys"
)

var (
	storeUserRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)
	hostRE      = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,252}[A-Za-z0-9])?(:[0-9]{1,5})?$`)
	keyTypeRE   = regexp.MustCompile(`^[a-z0-9@.-]{1,64}$`)
)

// recipients is who -to names: their public keys, and where they came from.
type recipients struct {
	keys   []string // canonical public keys
	name   string   // the saved contact or alias they were found by, if any
	source string   // STORE:USER, when read from a key store
	// pin remembers keys read from a key store. Call it once the message is
	// made, so keys are only remembered when they were used.
	pin func() error
}

// resolveTo finds the keys -to names. In order: a public key; STORE:USER,
// with local:NAME for a saved contact; an alias; a saved contact; and last
// default_store:NAME, unless the default store is local. acceptNew allows
// keys from a store that changed since the last time.
func (a *app) resolveTo(to string, acceptNew bool) (*recipients, error) {
	to = strings.Join(strings.Fields(to), "")
	if to == "" {
		return nil, errors.New("the receiver's public key is required")
	}
	if strings.HasPrefix(to, "LS0tLS1CRUdJTi") { // base64 of "-----BEGIN"
		return nil, errors.New("that is a key from an older version of cred-share. Ask the receiver to upgrade and run `cred-share receive` for a new key")
	}
	return a.resolve(to, acceptNew, true)
}

func (a *app) resolve(to string, acceptNew, aliases bool) (*recipients, error) {
	if strings.HasPrefix(strings.ToLower(to), "age1") {
		_, key, err := keyring.ParseRecipient(to)
		if err != nil {
			return nil, fmt.Errorf("invalid public key: %w", err)
		}
		return &recipients{keys: []string{key}}, nil
	}
	if store, user, ok := strings.Cut(to, ":"); ok {
		if store == localStore {
			return a.fromContacts(user, nil, false)
		}
		cfg, _, err := loadConfig(a.home)
		if err != nil {
			return nil, err
		}
		return a.fromStore(cfg, store, user, acceptNew)
	}
	if contact.ValidName(to) != nil {
		_, _, err := keyring.ParseRecipient(to)
		return nil, fmt.Errorf("invalid public key: %w", err)
	}
	cfg, _, err := loadConfig(a.home)
	if err != nil {
		return nil, err
	}
	if target, ok := cfg.aliases[to]; ok && aliases {
		r, err := a.resolve(strings.Join(strings.Fields(target), ""), acceptNew, false)
		if err != nil {
			return nil, fmt.Errorf("alias %s (%s): %w", to, target, err)
		}
		if r.name == "" {
			r.name = to
		}
		return r, nil
	}
	return a.fromContacts(to, cfg, acceptNew)
}

// fromContacts finds a saved contact. Given cfg, a name that isn't saved
// is looked up in the default store, unless that's local.
func (a *app) fromContacts(name string, cfg *config, acceptNew bool) (*recipients, error) {
	contacts, err := contact.Load(a.home)
	if err != nil {
		return nil, fmt.Errorf("reading saved contacts: %w", err)
	}
	if c, ok := contact.Find(contacts, name); ok {
		for _, k := range c.Keys {
			if _, _, err := keyring.ParseRecipient(k); err != nil {
				return nil, fmt.Errorf("saved contact %s: invalid public key: %w", name, err)
			}
		}
		return &recipients{keys: c.Keys, name: c.Name}, nil
	}
	if cfg != nil && cfg.defaultStore != localStore {
		return a.fromStore(cfg, cfg.defaultStore, name, acceptNew)
	}
	if cfg == nil {
		cfg = defaults()
	}
	var uses []string
	for _, s := range cfg.storeNames() {
		if s != localStore {
			uses = append(uses, fmt.Sprintf("%q", s+":"+name))
		}
	}
	return nil, fmt.Errorf("no saved contact %q. Give their public key (age1...) and add -save %s to save it, use %s for the SSH keys they publish, or set default_store in %s",
		name, name, orList(uses), configPath(a.home))
}

// orList joins items as "a", "a or b", or "a, b or c".
func orList(items []string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}
	return strings.Join(items[:len(items)-1], ", ") + " or " + items[len(items)-1]
}

// fromStore reads user's SSH keys from a key store. A user given as
// USER@HOST is read from HOST, as a self-hosted GitLab.
func (a *app) fromStore(cfg *config, store, user string, acceptNew bool) (*recipients, error) {
	tmpl, ok := cfg.stores[store]
	if !ok {
		return nil, fmt.Errorf("unknown key store %q in %s:%s. There are %s; add one under [stores] in %s",
			store, store, user, strings.Join(cfg.storeNames(), ", "), configPath(a.home))
	}
	source := store + ":" + user
	user, host, hasHost := strings.Cut(user, "@")
	if !storeUserRE.MatchString(user) {
		return nil, fmt.Errorf("%s: %q isn't a user name (letters, digits, - _ and . only)", source, user)
	}
	u, err := url.Parse(strings.ReplaceAll(tmpl, userParam, user))
	if err != nil {
		return nil, fmt.Errorf("store %s: %w", store, err)
	}
	if hasHost {
		if !hostRE.MatchString(host) {
			return nil, fmt.Errorf("%s: %q isn't a server name", source, host)
		}
		u.Host = host
	}

	body, err := a.fetchKeys(u.String())
	if err != nil {
		return nil, fmt.Errorf("%s: %w", source, err)
	}
	keys, skipped := parseKeysList(body)
	askThem := "Ask them for a cred-share public key instead: they run cred-share receive and send you what it prints."
	if len(keys) == 0 && len(skipped) == 0 {
		return nil, fmt.Errorf("%s has no SSH keys at %s. %s", source, u, askThem)
	}
	if len(keys) == 0 {
		return nil, fmt.Errorf("none of the SSH keys %s publishes can be used (%s): cred-share can use ssh-ed25519 and ssh-rsa keys, not hardware (sk-) or ECDSA keys. %s",
			source, strings.Join(skipped, ", "), askThem)
	}
	fmt.Fprintf(a.errOut, "Encrypting to %s, %s from %s\n", source, plural(len(keys), "SSH key"), u)
	if len(skipped) > 0 {
		fmt.Fprintf(a.errOut, "Skipped %s cred-share can't use: %s\n", plural(len(skipped), "key"), strings.Join(skipped, ", "))
	}

	known, err := loadKnownKeys(a.home)
	if err != nil {
		return nil, err
	}
	old, seen := known[source]
	changed := seen && !contact.SameKeys(old, keys)
	if changed {
		fmt.Fprintf(a.errOut, "Warning: the SSH keys %s publishes changed since you last sent to them (fingerprint %s, now %s). That's expected if they added or replaced a key, but it could also mean someone else has taken over the account. If in doubt, check with them on a call.\n",
			source, contact.KeysFingerprint(old), contact.KeysFingerprint(keys))
		if !acceptNew {
			if !a.tty {
				return nil, fmt.Errorf("not sent, since %s's keys changed. If the new keys are right, run again with --accept-new-keys", source)
			}
			answer, err := a.readLine("Encrypt to the new keys? [y/N]: ")
			if err != nil && !errors.Is(err, io.EOF) {
				return nil, err
			}
			if ans := strings.ToLower(strings.TrimSpace(answer)); ans != "y" && ans != "yes" {
				return nil, fmt.Errorf("not sent, since %s's keys changed. To use the new keys, answer y, or add --accept-new-keys", source)
			}
		}
	}
	r := &recipients{keys: keys, source: source, pin: func() error { return nil }}
	if !seen || changed {
		r.pin = func() error {
			known[source] = keys
			return saveKnownKeys(a.home, known)
		}
	}
	return r, nil
}

func plural(n int, what string) string {
	if n == 1 {
		return "1 " + what
	}
	return fmt.Sprintf("%d %ss", n, what)
}

// fetchKeys reads a keys page over https: a short wait, a size limit, and
// no redirect away from https.
func (a *app) fetchKeys(u string) (string, error) {
	base := a.keysClient
	if base == nil {
		base = &http.Client{Timeout: keysTimeout}
	}
	c := *base
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" {
			return fmt.Errorf("refusing a redirect to %s, which isn't https", req.URL.Redacted())
		}
		if len(via) >= 5 {
			return errors.New("too many redirects")
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), keysTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "cred-share/"+version)
	resp, err := c.Do(req)
	if err != nil {
		return "", fmt.Errorf("couldn't read the keys: %w", err)
	}
	defer func() { _ = resp.Body.Close() }() // read-only: nothing to lose on close
	switch {
	case resp.StatusCode == http.StatusNotFound:
		return "", fmt.Errorf("no such user (HTTP 404 from %s)", u)
	case resp.StatusCode != http.StatusOK:
		return "", fmt.Errorf("HTTP %d from %s", resp.StatusCode, u)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxKeysSize+1))
	if err != nil {
		return "", fmt.Errorf("reading %s: %w", u, err)
	}
	if len(body) > maxKeysSize {
		return "", fmt.Errorf("%s is too large to be a list of SSH keys", u)
	}
	return string(body), nil
}

// parseKeysList reads a keys page, one SSH public key a line, into the
// keys age can encrypt to and the types of those it can't.
func parseKeysList(body string) (keys, skipped []string) {
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if _, key, err := keyring.ParseSSHRecipient(line); err == nil {
			if !slices.Contains(keys, key) {
				keys = append(keys, key)
			}
			continue
		}
		kind := strings.Fields(line)[0]
		if !keyTypeRE.MatchString(kind) {
			kind = "a line that isn't an SSH key"
		}
		if !slices.Contains(skipped, kind) {
			skipped = append(skipped, kind)
		}
	}
	return keys, skipped
}

// loadKnownKeys reads the keys last used for each STORE:USER.
func loadKnownKeys(home string) (map[string][]string, error) {
	known := map[string][]string{}
	path := filepath.Join(keyring.Dir(home), knownKeysFile)
	f, err := os.Open(path) // #nosec G304 -- a file of our own in ~/.cred-share
	if errors.Is(err, fs.ErrNotExist) {
		return known, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }() // read-only: nothing to lose on close
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, maxKeysSize*2)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return nil, fmt.Errorf("%s line %d: want STORE:USER and keys", path, n)
		}
		known[fields[0]] = fields[1:]
	}
	return known, sc.Err()
}

func saveKnownKeys(home string, known map[string][]string) error {
	var b strings.Builder
	b.WriteString("# cred-share: the SSH keys last used for each STORE:USER, to warn if they change\n")
	for _, source := range slices.Sorted(maps.Keys(known)) {
		fmt.Fprintf(&b, "%s %s\n", source, strings.Join(known[source], " "))
	}
	return keyring.ReplaceFile(home, knownKeysFile, b.String())
}
