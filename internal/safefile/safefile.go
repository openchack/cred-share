// Package safefile saves a received file without letting the sender choose
// where it goes or overwrite what is there.
package safefile

import (
	"os"
	"strings"
)

const defaultFileName = "received_file"

// Name reduces a sender-supplied file name to its last element, so
// it can never point outside the directory the receiver saves into. Both /
// and \ count as separators, whatever the receiver's OS.
func Name(name string) string {
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." {
		return defaultFileName
	}
	return name
}

// Write creates path readable only by its owner, and fails rather
// than overwrite a file that already exists.
func Write(path string, data []byte) error {
	// path is the receiver's -o choice, or Name of the sender's name,
	// which keeps it in the current directory; O_EXCL never overwrites.
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) // #nosec G304 -- see above
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		_ = os.Remove(path)
		return err
	}
	return f.Close()
}
