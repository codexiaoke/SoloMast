//go:build !darwin && !windows

package helper

import "context"

// ServeMesh rejects platforms without a desktop interface service.
func ServeMesh(context.Context) error { return ErrActionNotAllowed }
