//go:build clientonly

package main

import (
	"context"
	"errors"
)

func runMigrate(_ context.Context, _ []string) error {
	return errors.New("migrate is only included in the SoloMast server binary, not the headless client build")
}
