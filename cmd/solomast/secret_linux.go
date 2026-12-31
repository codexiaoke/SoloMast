//go:build linux

package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/sys/unix"
)

// readSecretFromTerminal disables terminal echo on Linux TTYs so bearer tokens
// entered interactively are not displayed on screen.
func readSecretFromTerminal(in io.Reader, reader *bufio.Reader, out io.Writer) (string, error) {
	file, ok := in.(*os.File)
	if !ok {
		return readLineTrimmed(reader)
	}
	fd := int(file.Fd())
	termios, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return readLineTrimmed(reader)
	}
	noEcho := *termios
	noEcho.Lflag &^= unix.ECHO
	if err := unix.IoctlSetTermios(fd, unix.TCSETS, &noEcho); err != nil {
		return readLineTrimmed(reader)
	}
	defer func() {
		_ = unix.IoctlSetTermios(fd, unix.TCSETS, termios)
		_, _ = fmt.Fprintln(out)
	}()
	line, err := reader.ReadString('\n')
	if err != nil && err != io.EOF {
		return "", err
	}
	return strings.TrimSpace(line), nil
}
