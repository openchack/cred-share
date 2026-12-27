package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/openchack/cred-share/v2/internal/contact"
	"github.com/openchack/cred-share/v2/internal/keyring"
	"github.com/openchack/cred-share/v2/internal/safefile"
)

// The config file, ~/.cred-share/config, says where -to STORE:USER reads a
// user's SSH public keys, which store a bare name uses, and aliases. It is
// a small subset of TOML, parsed here so that an error can name its line.
// Without the file, the built-in defaults apply; with it, what it sets is
// added to them or replaces them.

const (
	configFile = "config"
	localStore = "local" // the built-in store of saved contacts
	userParam  = "{user}"
)

func configPath(home string) string { return filepath.Join(keyring.Dir(home), configFile) }

// defaultConfig is what config init writes. It parses to the built-in
// defaults.
const defaultConfig = `# cred-share config. Run "cred-share config" to see the settings in use.

# Store used for a bare name like "send thakku". "local" is the built-in
# store of saved contacts (cred-share contacts): nothing is fetched.
default_store = "local"

# Where "send STORE:USER" reads USER's SSH public keys.
# {user} is replaced by the name after "store:".
[stores]
gh = "https://github.com/{user}.keys"
gl = "https://gitlab.com/{user}.keys"

# Short names for -to, each pointing at what -to takes.
[aliases]
# thakku = "gh:thakku-dev"
`

type config struct {
	stores       map[string]string // name -> URL with {user}
	defaultStore string
	aliases      map[string]string // name -> a -to target
}

func defaults() *config {
	return &config{
		stores:       map[string]string{"gh": "https://github.com/{user}.keys", "gl": "https://gitlab.com/{user}.keys"},
		defaultStore: localStore,
		aliases:      map[string]string{},
	}
}

// loadConfig reads home's config file, or gives the defaults if there is
// none. found reports whether there was a file.
func loadConfig(home string) (c *config, found bool, err error) {
	data, err := os.ReadFile(configPath(home))
	if errors.Is(err, fs.ErrNotExist) {
		return defaults(), false, nil
	}
	if err != nil {
		return nil, false, err
	}
	c, err = parseConfig(string(data), configPath(home))
	return c, true, err
}

var (
	storeNameRE = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,31}$`)
	bareKeyRE   = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)
)

// parseConfig parses a config file's text on top of the defaults. name is
// the file's path, for errors.
func parseConfig(text, name string) (*config, error) {
	c := defaults()
	section := ""
	seen := map[string]bool{}
	defaultLine := 0
	for n, line := range strings.Split(text, "\n") {
		n++
		bad := func(format string, args ...any) error {
			return fmt.Errorf("%s line %d: %s", name, n, fmt.Sprintf(format, args...))
		}
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "[") {
			head, rest, _ := strings.Cut(line, "]")
			if rest = strings.TrimSpace(rest); rest != "" && !strings.HasPrefix(rest, "#") {
				return nil, bad("want [stores] or [aliases]")
			}
			section = strings.TrimSpace(strings.TrimPrefix(head, "["))
			if section != "stores" && section != "aliases" {
				return nil, bad("unknown section [%s]; there are [stores] and [aliases]", section)
			}
			continue
		}
		key, value, err := parseSetting(line)
		if err != nil {
			return nil, bad("%v", err)
		}
		if section == "" && key == "default_store" || section != "" && key != "default_store" {
			id := section + "." + key
			if seen[id] {
				return nil, bad("%q is set twice", key)
			}
			seen[id] = true
		}
		switch {
		case key == "default_store" && section != "":
			return nil, bad("default_store must come before [stores], at the top of the file")
		case section == "":
			if key != "default_store" {
				return nil, bad("unknown setting %q; at the top there is only default_store", key)
			}
			c.defaultStore, defaultLine = value, n
		case section == "stores":
			if key == localStore {
				return nil, bad(`"local" is built in and can't be changed: it is your saved contacts`)
			}
			if !storeNameRE.MatchString(key) {
				return nil, bad("store name %q: use letters, digits, - and _", key)
			}
			if err := checkStoreURL(value); err != nil {
				return nil, bad("store %q: %v", key, err)
			}
			c.stores[key] = value
		default: // aliases
			if err := contact.ValidName(key); err != nil {
				return nil, bad("alias: %v", err)
			}
			if strings.TrimSpace(value) == "" {
				return nil, bad("alias %q points at nothing", key)
			}
			c.aliases[key] = value
		}
	}
	if _, ok := c.stores[c.defaultStore]; !ok && c.defaultStore != localStore {
		return nil, fmt.Errorf("%s line %d: default_store %q is not a store; there are %s", name, defaultLine, c.defaultStore, strings.Join(c.storeNames(), ", "))
	}
	return c, nil
}

// parseSetting parses `key = "value"`, with an optional comment after.
func parseSetting(line string) (key, value string, err error) {
	k, v, ok := strings.Cut(line, "=")
	if !ok {
		return "", "", errors.New(`want name = "value"`)
	}
	key = strings.TrimSpace(k)
	if len(key) >= 2 && key[0] == '"' && key[len(key)-1] == '"' {
		key = key[1 : len(key)-1]
	} else if !bareKeyRE.MatchString(key) {
		return "", "", fmt.Errorf("name %q: put it in quotes, or use letters, digits, - and _", key)
	}
	v = strings.TrimSpace(v)
	quote := byte('"')
	if v != "" && v[0] == '\'' {
		quote = '\''
	}
	end := -1
	if v != "" && v[0] == quote {
		end = strings.IndexByte(v[1:], quote)
	}
	if end < 0 {
		return "", "", fmt.Errorf(`put the value in quotes: %s = "..."`, key)
	}
	value, rest := v[1:1+end], strings.TrimSpace(v[2+end:])
	if rest != "" && !strings.HasPrefix(rest, "#") {
		return "", "", fmt.Errorf("unexpected %q after the value", rest)
	}
	if quote == '"' && strings.ContainsRune(value, '\\') {
		return "", "", errors.New(`backslashes aren't supported in "..."; use '...'`)
	}
	return key, value, nil
}

// checkStoreURL checks a store's URL: https, with {user} in its path.
func checkStoreURL(s string) error {
	if !strings.HasPrefix(s, "https://") {
		return errors.New("the URL must start with https://")
	}
	if !strings.Contains(s, userParam) {
		return errors.New("the URL must have {user} in its path, such as https://github.com/{user}.keys")
	}
	const sentinel = "cred-share-user-x7q"
	u, err := url.Parse(strings.ReplaceAll(s, userParam, sentinel))
	if err != nil {
		return fmt.Errorf("not a URL: %w", err)
	}
	if u.Host == "" || u.User != nil || strings.Contains(u.Host, sentinel) || !strings.Contains(u.Path, sentinel) {
		return errors.New("the URL must have {user} in its path, after the server's name")
	}
	return nil
}

// storeNames lists the stores, local included, sorted.
func (c *config) storeNames() []string {
	names := []string{localStore}
	for n := range c.stores {
		names = append(names, n)
	}
	slices.Sort(names)
	return names
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func tomlKey(k string) string {
	if bareKeyRE.MatchString(k) {
		return k
	}
	return fmt.Sprintf("%q", k)
}

// String is the config in effect, as a config file.
func (c *config) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "default_store = %q\n\n[stores]\n", c.defaultStore)
	for _, k := range sortedKeys(c.stores) {
		fmt.Fprintf(&b, "%s = %q\n", tomlKey(k), c.stores[k])
	}
	b.WriteString("# local: built in, your saved contacts (cred-share contacts)\n\n[aliases]\n")
	for _, k := range sortedKeys(c.aliases) {
		fmt.Fprintf(&b, "%s = %q\n", tomlKey(k), c.aliases[k])
	}
	return b.String()
}

// config prints the settings in use, or with "init" writes the defaults to
// the config file for editing.
func (a *app) config(args []string) int {
	flags := a.flags("config")
	if code, ok := a.parseFlags(flags, args); !ok {
		return code
	}
	args = flags.Args()
	path := configPath(a.home)
	switch {
	case len(args) == 0 || len(args) == 1 && args[0] == "view":
		c, found, err := loadConfig(a.home)
		if err != nil {
			return a.fail("%v", err)
		}
		if found {
			fmt.Fprintf(a.errOut, "# The settings in use, from %s and the built-in defaults:\n", path)
		} else {
			fmt.Fprintf(a.errOut, "# No %s, so these are the built-in defaults. To change them: cred-share config init\n", path)
		}
		return a.emit([]byte(c.String()))
	case len(args) == 1 && args[0] == "init":
		if err := os.MkdirAll(keyring.Dir(a.home), 0o700); err != nil {
			return a.fail("%v", err)
		}
		if err := safefile.Write(path, []byte(defaultConfig)); err != nil {
			if errors.Is(err, fs.ErrExist) {
				fmt.Fprintf(a.errOut, "%s already exists; left it unchanged. Edit it, or remove it to start again from the defaults.\n", path)
				return 0
			}
			return a.fail("writing %s: %v", path, err)
		}
		fmt.Fprintf(a.errOut, "Wrote the defaults to %s (readable only by you). Edit it to add stores, a default store or aliases.\n", path)
		return 0
	default:
		return a.fail("usage: cred-share config [view | init]")
	}
}
