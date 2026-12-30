//go:build !linux && !darwin

package main

import (
	"context"
	"errors"
)

func runGit(context.Context, []string) error {
	return errors.New("local Git hosting requires Linux or macOS")
}
