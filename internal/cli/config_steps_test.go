package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/cucumber/godog"

	"github.com/openchack/cred-share/v2/internal/contact"
	"github.com/openchack/cred-share/v2/internal/keyring"
)

// cfg is the config file a scenario writes: only what it sets.
type cfg struct {
	stores, aliases [][2]string
	defaultStore    string
}

func (w *world) writeConfig() error {
	if err := w.people(); err != nil {
		return err
	}
	var b strings.Builder
	if w.cfg.defaultStore != "" {
		fmt.Fprintf(&b, "default_store = %q\n", w.cfg.defaultStore)
	}
	b.WriteString("[stores]\n")
	for _, s := range w.cfg.stores {
		fmt.Fprintf(&b, "%s = %q\n", s[0], s[1])
	}
	b.WriteString("[aliases]\n")
	for _, a := range w.cfg.aliases {
		fmt.Fprintf(&b, "%s = %q\n", a[0], a[1])
	}
	return w.writeConfigText(b.String())
}

func (w *world) writeConfigText(text string) error {
	if err := w.people(); err != nil {
		return err
	}
	if err := os.MkdirAll(keyring.Dir(w.sender.home), 0o700); err != nil {
		return err
	}
	return os.WriteFile(configPath(w.sender.home), []byte(text), 0o600)
}

func (w *world) noConfig() error {
	if err := w.people(); err != nil {
		return err
	}
	err := os.Remove(configPath(w.sender.home))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func (w *world) seesStore(name, url string) error {
	if err := w.ok(); err != nil {
		return err
	}
	if want := fmt.Sprintf("%s = %q", name, url); !strings.Contains(w.last.stdout, want) {
		return fmt.Errorf("no %s in: %s", want, w.last.stdout)
	}
	return nil
}

func (w *world) seesDefaultStore(name string) error {
	if want := fmt.Sprintf("default_store = %q", name); !strings.Contains(w.last.stdout, want) {
		return fmt.Errorf("no %s in: %s", want, w.last.stdout)
	}
	return nil
}

func (w *world) configHoldsDefaults() error {
	if err := w.ok(); err != nil {
		return err
	}
	got, err := os.ReadFile(configPath(w.sender.home))
	if err != nil {
		return err
	}
	if string(got) != defaultConfig {
		return fmt.Errorf("the config file holds:\n%s", got)
	}
	return ownerOnly(configPath(w.sender.home))
}

func (w *world) initAgainLeavesIt() error {
	if err := os.WriteFile(configPath(w.sender.home), []byte("# mine\n"), 0o600); err != nil {
		return err
	}
	w.run(w.sender, "", "config", "init")
	got, err := os.ReadFile(configPath(w.sender.home))
	if err != nil {
		return err
	}
	if string(got) != "# mine\n" {
		return fmt.Errorf("config init changed the file: %q", got)
	}
	if !strings.Contains(w.last.stderr, "already exists") {
		return fmt.Errorf("not told the file exists: %s", w.last.stderr)
	}
	return nil
}

func (w *world) configSetsStore(name, url string) error {
	w.cfg.stores = append(w.cfg.stores, [2]string{name, url})
	return w.writeConfig()
}

func (w *world) configSetsDefault(name string) error {
	w.cfg.defaultStore = name
	return w.writeConfig()
}

func (w *world) configAlias(name, target string) error {
	w.cfg.aliases = append(w.cfg.aliases, [2]string{name, target})
	return w.writeConfig()
}

func (w *world) notContactOrAlias(name string) error {
	if err := w.people(); err != nil {
		return err
	}
	cs, err := contact.Load(w.sender.home)
	if err != nil {
		return err
	}
	if _, ok := contact.Find(cs, name); ok {
		return fmt.Errorf("%q is a saved contact", name)
	}
	for _, a := range w.cfg.aliases {
		if a[0] == name {
			return fmt.Errorf("%q is an alias", name)
		}
	}
	return nil
}

func (w *world) toldNotSaved(name, gh, gl string) error {
	for _, s := range []string{fmt.Sprintf("no saved contact %q", name), gh, gl, "default_store"} {
		if err := w.failsWith(s); err != nil {
			return err
		}
	}
	return nil
}

func (w *world) isSavedContact(name string) error {
	if err := w.people(); err != nil {
		return err
	}
	if err := w.receiverSharesKey(); err != nil {
		return err
	}
	if err := w.senderSaved(name); err != nil {
		return err
	}
	w.host.forget()
	return nil
}

func (w *world) savedKeyUsed() error {
	if err := w.makkuGetsMessage(); err != nil {
		return err
	}
	if got := w.host.urls(); len(got) != 0 {
		return fmt.Errorf("keys were fetched: %q", got)
	}
	if err := w.thakkuReceives(); err != nil {
		return err
	}
	return w.thakkuSeesSecret()
}

func (w *world) toldLocalReserved() error {
	return w.failsWith(`"local" is built in and can't be changed`)
}

func (w *world) configLine2(line string) error {
	return w.writeConfigText("[stores]\n" + line + "\n")
}

func (w *world) seesLineWrong() error {
	if w.last.code == 0 || w.last.stdout != "" {
		return fmt.Errorf("code %d, stdout %q: want a failure and no message", w.last.code, w.last.stdout)
	}
	if !strings.Contains(w.last.stderr, "line 2") {
		return fmt.Errorf("the error doesn't say which line: %s", w.last.stderr)
	}
	if got := w.host.urls(); len(got) != 0 {
		return fmt.Errorf("keys were fetched: %q", got)
	}
	return nil
}

func initConfigSteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^there is no ~/\.cred-share/config$`, w.noConfig)
	sc.Step(`^Makku sees the store "([^"]*)" as "([^"]*)"$`, w.seesStore)
	sc.Step(`^the store "([^"]*)" as "([^"]*)"$`, w.seesStore)
	sc.Step(`^the default store is "([^"]*)"$`, w.seesDefaultStore)
	sc.Step(`^~/\.cred-share/config holds the defaults, readable only by Makku$`, w.configHoldsDefaults)
	sc.Step(`^running "cred-share config init" again leaves the file unchanged and says it exists$`, w.initAgainLeavesIt)
	sc.Step(`^the config sets the store "([^"]*)" to "([^"]*)"$`, w.configSetsStore)
	sc.Step(`^the config sets the default store to "([^"]*)"$`, w.configSetsDefault)
	sc.Step(`^the config's default store is "([^"]*)"$`, w.configSetsDefault)
	sc.Step(`^the config has the alias "([^"]*)" for "([^"]*)"$`, w.configAlias)
	sc.Step(`^"([^"]*)" is not a saved contact or an alias$`, w.notContactOrAlias)
	sc.Step(`^Makku is told "([^"]*)" is not a saved contact, and to use "([^"]*)", "([^"]*)" or set default_store$`, w.toldNotSaved)
	sc.Step(`^"([^"]*)" is a saved contact$`, w.isSavedContact)
	sc.Step(`^the saved key is used and nothing is fetched$`, w.savedKeyUsed)
	sc.Step(`^Makku is told "local" is built in and can't be changed$`, w.toldLocalReserved)
	sc.Step(`^the config's line 2 is: (.*)$`, w.configLine2)
	sc.Step(`^Makku sees that line 2 is wrong and no message is made$`, w.seesLineWrong)
}
