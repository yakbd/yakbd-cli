//go:build !windows

package update

import "os"

// IsTerminal reports whether f is a terminal: a character device other than the null device. (Without
// golang.org/x/term; a serial line counts as a terminal, which is harmless here.)
func IsTerminal(f *os.File) bool {
	fi, err := f.Stat()
	if err != nil || fi.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	null, err := os.Stat(os.DevNull)
	return err != nil || !os.SameFile(fi, null)
}
