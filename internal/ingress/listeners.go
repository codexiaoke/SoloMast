package ingress

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"solomast/internal/appstore"
	"solomast/internal/devices"
	"solomast/internal/platform/apperr"
	proto "solomast/internal/platform/deviceproto"
	"solomast/internal/platform/webspec"
)

type listener struct {
	protocol string
	port     int
}

func listeners(v webspec.Spec) []listener {
	switch v.Kind {
	case "gateway":
		ports := []listener{{"TCP", v.Port}, {"TCP", v.HTTPSPort}}
		if v.Engine == "caddy" {
			ports = append(ports, listener{"UDP", v.HTTPSPort})
		}
		return ports
	case "runtime":
		return []listener{{"TCP", v.Port}}
	case "site":
		if v.Type == "tcp" || v.Type == "udp" {
			return []listener{{strings.ToUpper(v.Type), v.Port}}
		}
	}
	return nil
}

func portTaken() error {
	return apperr.Conflict("HOSTING_PORT", "A requested listener is already reserved or in use.")
}

func (s *Service) checkPorts(ctx context.Context, a appstore.Actor, v, active webspec.Spec, lookup bool) (Result, error) {
	next, old := listeners(v), listeners(active)
	// An attached nginx owns its existing listeners independently of this integration.
	if !lookup && (v.Engine == "nginx" && v.Kind == "gateway" || slices.Equal(next, old)) {
		return Result{}, nil
	}
	rows, err := s.Apps.Fleet.Operate(ctx, devices.Key{Workspace: a.Workspace.String(), ID: v.DeviceID}, proto.Frame{Action: "ports"})
	if err != nil {
		return Result{}, err
	}
	var lines []string
	for _, p := range next {
		port := strconv.Itoa(p.port)
		status := "free"
		for _, row := range rows.Rows {
			if strings.EqualFold(row.Value, p.protocol) && strings.HasSuffix(row.Name, ":"+port) {
				if !lookup && !slices.Contains(old, p) {
					return Result{}, portTaken()
				}
				status = "busy"
				break
			}
		}
		lines = append(lines, p.protocol+" "+port+" "+status)
	}
	return Result{Text: strings.Join(lines, "\n")}, nil
}
