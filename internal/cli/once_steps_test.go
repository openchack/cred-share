package cli

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/cucumber/godog"

	"github.com/openchack/cred-share/v2/internal/keyring"
)

func (w *world) sharesOnceKey() error {
	if w.receiverIdentity == nil {
		w.receiverIdentity, _ = os.ReadFile(keyring.IdentityPath(w.receiver.home))
	}
	r := w.run(w.receiver, "", "receive", "--once")
	if err := w.ok(); err != nil {
		return err
	}
	w.key = strings.TrimSpace(r.stdout)
	if !strings.HasPrefix(w.key, "age1") {
		return fmt.Errorf("no public key printed: %q", r.stdout)
	}
	return nil
}

func (w *world) onceKeyFiles() ([]string, error) {
	return filepath.Glob(filepath.Join(keyring.Dir(w.receiver.home), onceDirName, "*"+onceKeySuffix))
}

func (w *world) noOnceKeysLeft() error {
	files, err := w.onceKeyFiles()
	if err == nil && len(files) != 0 {
		err = fmt.Errorf("one-time keys are left: %v", files)
	}
	return err
}

func (w *world) onceKeyNotEveryday() error {
	if len(w.keys) == 0 || w.keys[0] == w.key {
		return fmt.Errorf("the one-time key %q is the everyday key", w.key)
	}
	return nil
}

func (w *world) everydayUnchanged() error {
	now, err := os.ReadFile(keyring.IdentityPath(w.receiver.home))
	if err != nil {
		return err
	}
	if !bytes.Equal(now, w.receiverIdentity) {
		return fmt.Errorf("the everyday key changed")
	}
	return nil
}

func (w *world) onceKeyAged(days int) error {
	files, err := w.onceKeyFiles()
	if err != nil || len(files) == 0 {
		return fmt.Errorf("no one-time key: %v", err)
	}
	old := time.Now().Add(-time.Duration(days) * 24 * time.Hour)
	for _, f := range files {
		if err := os.Chtimes(f, old, old); err != nil {
			return err
		}
	}
	return nil
}

func initOnceSteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the receiver shares a one-time key with the sender$`, w.sharesOnceKey)
	sc.Step(`^the receiver has no one-time keys left$`, w.noOnceKeysLeft)
	sc.Step(`^the one-time key is not the receiver's everyday key$`, w.onceKeyNotEveryday)
	sc.Step(`^the receiver's everyday key is unchanged$`, w.everydayUnchanged)
	sc.Step(`^the one-time key is (\d+) days old$`, w.onceKeyAged)
}
