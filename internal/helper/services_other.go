//go:build !linux

package helper

import "context"

// ServeService rejects platforms without peer identity verification.
func ServeService(context.Context, bool) error { return ErrActionNotAllowed }

// ServeConsole rejects platforms without peer identity verification.
func ServeConsole() error { return ErrActionNotAllowed }
