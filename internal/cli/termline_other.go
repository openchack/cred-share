//go:build !(darwin || dragonfly || freebsd || linux || netbsd || openbsd)

package cli

import "os"

// termReader is nil here: lines are read as the terminal gives them.
func termReader(*os.File) func(show bool) (string, error) { return nil }
