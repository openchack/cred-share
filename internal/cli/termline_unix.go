//go:build darwin || dragonfly || freebsd || linux || netbsd || openbsd

package cli

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"golang.org/x/sys/unix"
)

// termReader returns a function that reads a line from the terminal f,
// shown or hidden, with f out of canonical mode while it reads: see
// termLines.
func termReader(f *os.File) func(show bool) (string, error) {
	fd := int(f.Fd()) // #nosec G115 -- a file descriptor fits in an int
	lines := &termLines{in: f, echo: f}
	return func(show bool) (string, error) {
		old, err := unix.IoctlGetTermios(fd, ioctlGetTermios)
		if err != nil {
			return "", err
		}
		raw := *old
		raw.Lflag &^= unix.ICANON | unix.ECHO // Ctrl-C (ISIG) still stops cred-share
		raw.Cc[unix.VMIN] = 1
		raw.Cc[unix.VTIME] = 0
		if err := unix.IoctlSetTermios(fd, ioctlSetTermios, &raw); err != nil {
			return "", err
		}
		restore := func() { _ = unix.IoctlSetTermios(fd, ioctlSetTermios, old) }
		defer restore()
		// Ctrl-C would otherwise leave the terminal without echo.
		stop := make(chan os.Signal, 1)
		signal.Notify(stop, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
		done := make(chan struct{})
		defer func() { signal.Stop(stop); close(done) }()
		go func() {
			select {
			case <-stop:
				restore()
				fmt.Fprintln(f)
				os.Exit(130)
			case <-done:
			}
		}()
		return lines.readLine(show)
	}
}
