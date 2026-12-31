package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"

	"github.com/google/uuid"
	"solomast/internal/hostagent"
)

func runMesh(ctx context.Context, args []string, out io.Writer) error {
	usage := errors.New("usage: solomast mesh ls | connect <instance-uuid> | disconnect <instance-uuid>")
	if len(args) == 1 && args[0] == "ls" {
		var result struct {
			Networks []hostagent.LocalNetwork `json:"networks"`
		}
		status, err := callLocalDaemon(ctx, http.MethodGet, "/v1/networks", nil, &result)
		if err != nil || status != http.StatusOK {
			return errors.New("unable to list networks: check the device version and status")
		}
		for _, n := range result.Networks {
			_, _ = fmt.Fprintf(out, "%s  %s  %s  %s  %s -> %s\n", n.ID, n.Label, n.State, n.VirtualAddress, n.LocalTarget, n.Destination)
		}
		if len(result.Networks) == 0 {
			_, _ = fmt.Fprintln(out, "No network grants for this panel.")
		}
		return nil
	}
	if len(args) != 2 {
		return usage
	}
	instance, err := uuid.Parse(args[1])
	if err != nil || instance == uuid.Nil || instance.String() != args[1] {
		return usage
	}
	switch args[0] {
	case "connect":
		var result struct {
			hostagent.LocalNetwork
			Error string `json:"error"`
		}
		status, err := callLocalDaemon(ctx, http.MethodPost, "/v1/networks/"+args[1]+"/connection", nil, &result)
		if err != nil || status != http.StatusCreated {
			if result.Error != "" {
				return errors.New(result.Error)
			}
			return errors.New("unable to start network: check the local device version and status")
		}
		_, _ = fmt.Fprintf(out, "%s listening on %s -> %s (peer not probed)\n", result.Label, result.LocalTarget, result.Destination)
	case "disconnect":
		var result struct {
			Stopped bool `json:"stopped"`
		}
		status, err := callLocalDaemon(ctx, http.MethodDelete, "/v1/shares/"+args[1], nil, &result)
		if err != nil || status != http.StatusOK {
			return errors.New("unable to contact local device")
		}
		_, _ = fmt.Fprintf(out, "%s stopped=%v\n", args[1], result.Stopped)
	default:
		return usage
	}
	return nil
}
