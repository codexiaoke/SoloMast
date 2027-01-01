package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"solomast/internal/hostagent"
	"solomast/internal/platform/meshspec"
)

func runMesh(ctx context.Context, args []string, out io.Writer) error {
	usage := errors.New("usage: solomast mesh request | inspect <invitation> <local-port> | join <invitation> <local-port> | ls | doctor <instance-uuid> [--p2p] | connect <instance-uuid> [--observe|--tun] [--p2p] | disconnect <instance-uuid>")
	if len(args) == 1 && args[0] == "request" {
		var code hostagent.NetworkRequestCode
		status, err := callLocalDaemon(ctx, http.MethodPost, "/v1/networks/request", nil, &code)
		if err != nil || status != http.StatusCreated || len(code.Code) != 64 {
			return errors.New("could not request network access: check the HTTPS panel and device mode")
		}
		_, _ = fmt.Fprintf(out, "Request code: %s\nExpires at: %s\n", code.Code, code.ExpiresAt.Format(time.RFC3339))
		return nil
	}
	if len(args) == 3 && (args[0] == "inspect" || args[0] == "join") {
		port, err := strconv.ParseUint(args[2], 10, 16)
		if err != nil || port < 1024 {
			return usage
		}
		var offer hostagent.NetworkOffer
		status, err := callLocalDaemon(ctx, http.MethodPost, "/v1/networks/"+args[0], map[string]any{"invitation": args[1], "port": port}, &offer)
		if err != nil || status != http.StatusOK {
			return errors.New("check the network request, issuer, port and panel trust; inspect the same invitation and port before joining")
		}
		_, _ = fmt.Fprintf(out, "%s  %s  %s  %s -> %s  relays=%d  expires %s\n", offer.InstanceID, offer.Label, offer.VirtualAddress, offer.LocalTarget, offer.Destination, offer.RelayCount, offer.ExpiresAt.Format(time.RFC3339))
		if offer.STUN != "" {
			_, _ = fmt.Fprintln(out, "Optional UDP discovery (--p2p):", offer.STUN)
		}
		if offer.AllowTun {
			_, _ = fmt.Fprintln(out, "--tun approved. Connecting with --tun exposes local services to this network.")
		}
		if args[0] == "join" {
			_, _ = fmt.Fprintf(out, "Saved locally, panel confirmed=%v. Run solomast mesh connect %s to start.\n", offer.Confirmed, offer.InstanceID)
		}
		return nil
	}
	if len(args) == 1 && args[0] == "ls" {
		var result struct {
			Networks []hostagent.LocalNetwork `json:"networks"`
		}
		status, err := callLocalDaemon(ctx, http.MethodGet, "/v1/networks", nil, &result)
		if err != nil || status != http.StatusOK {
			return errors.New("unable to list networks: check the device version and status")
		}
		for _, n := range result.Networks {
			if n.STUN != "" {
				_, _ = fmt.Fprintln(out, "Optional UDP discovery (--p2p):", n.STUN)
			}
			if n.State == "tun" {
				_, _ = fmt.Fprintf(out, "%s  %s  tun  %s  %s\n", n.ID, n.Label, n.VirtualAddress, n.LocalTarget)
				continue
			}
			_, _ = fmt.Fprintf(out, "%s  %s  %s  %s  %s -> %s\n", n.ID, n.Label, n.State, n.VirtualAddress, n.LocalTarget, n.Destination)
			if p := n.Path; p != nil {
				_, _ = fmt.Fprintf(out, "  path=%s hops=%d", p.State, p.Hops)
				if p.Relay != "" {
					_, _ = fmt.Fprintf(out, " relay=%s", p.Relay)
				}
				if p.NextHopMS > 0 {
					_, _ = fmt.Fprintf(out, " next-hop=%.3fms", p.NextHopMS)
				}
				if q := p.Quality; q != nil {
					_, _ = fmt.Fprintf(out, " quality=%s switches=%d onward=%t", q.Reason, q.Switches, q.Onward)
				}
				_, _ = fmt.Fprintf(out, " changed=%s sampled=%s\n", p.ChangedAt.Format(time.RFC3339), p.SampledAt.Format(time.RFC3339))
			}
		}
		if len(result.Networks) == 0 {
			_, _ = fmt.Fprintln(out, "No network grants for this panel.")
		}
		return nil
	}
	if len(args) < 2 || (len(args) > 2 && args[0] != "connect" && args[0] != "doctor") {
		return usage
	}
	flags := map[string]bool{}
	for _, v := range args[2:] {
		if (v != "--observe" && v != "--tun" && v != "--p2p") || flags[v[2:]] {
			return usage
		}
		flags[v[2:]] = true
	}
	tun := flags["tun"]
	if tun && flags["observe"] {
		return usage
	}
	instance, err := uuid.Parse(args[1])
	if err != nil || instance == uuid.Nil || instance.String() != args[1] {
		return usage
	}
	switch args[0] {
	case "doctor":
		if tun || flags["observe"] {
			return usage
		}
		var result struct {
			Status meshspec.TunnelStatus `json:"status"`
		}
		status, err := callLocalDaemon(ctx, http.MethodPost, "/v1/networks/"+args[1]+"/check", flags, &result)
		if err != nil || status != http.StatusOK || result.Status.Hint() == "" {
			return errors.New("unable to check the virtual interface: check the local device version and status")
		}
		if result.Status != meshspec.TunnelReady {
			return fmt.Errorf("%s: %s", result.Status, result.Status.Hint())
		}
		_, _ = fmt.Fprintf(out, "%s: %s\n", result.Status, result.Status.Hint())
	case "connect":
		var result struct {
			hostagent.LocalNetwork
			Error string `json:"error"`
		}
		var options any
		if len(flags) > 0 {
			options = flags
		}
		status, err := callLocalDaemon(ctx, http.MethodPost, "/v1/networks/"+args[1]+"/connection", options, &result)
		if err != nil || status != http.StatusCreated {
			if result.Error != "" {
				return errors.New(result.Error)
			}
			return errors.New("unable to start network: check the local device version and status")
		}
		if tun {
			if result.State != "tun" {
				return errors.New("the device did not confirm the virtual interface")
			}
			_, _ = fmt.Fprintf(out, "%s interface %s up at %s (peers not probed)\n", result.Label, result.LocalTarget, result.VirtualAddress)
			return nil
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
