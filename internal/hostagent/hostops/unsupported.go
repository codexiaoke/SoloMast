//go:build !linux

package hostops

import (
	"errors"
	"os"
)

const readFlags = 0

func preserveMetadata(file *os.File, info os.FileInfo) error { return file.Chmod(info.Mode().Perm()) }

// Console rejects non-Linux hosts until the native adapter is installed.
func Console(bool) error { return errors.New("unsupported platform") }

// Non-Linux builds only run the serial filesystem tests, never device actions.
func moveExclusive(root, destination *os.Root, name, dest string) error {
	if destination != root {
		return errDenied
	}
	if _, err := root.Lstat(dest); !errors.Is(err, os.ErrNotExist) {
		return errDenied
	}
	return root.Rename(name, dest)
}
