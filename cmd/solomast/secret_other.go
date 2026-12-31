//go:build !linux && !darwin

package main

import (
	"bufio"
	"io"
)

func readSecretFromTerminal(_ io.Reader, reader *bufio.Reader, _ io.Writer) (string, error) {
	return readLineTrimmed(reader)
}
