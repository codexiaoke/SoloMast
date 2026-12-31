package mesh

import (
	"context"
	"encoding/json"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"solomast/internal/platform/crypto"
	"solomast/internal/platform/webspec"
)

// Relay is a deployment-owned slot. Bind addresses and upstreams stay off the management API.
type Relay struct {
	DeviceID string `json:"deviceId,omitempty"`
	Metered  bool   `json:"metered,omitempty"`
	Node     string `json:"node,omitempty"`
	ID       string `json:"id"`
	Peer     string `json:"peer"`
	Listen   string `json:"listen"`
	Upstream string `json:"upstream,omitempty"`
}

// RelayStatus keeps requested state separate from the last worker receipt.
type RelayStatus struct {
	Budget                                              *RelayBudget
	NetworkID, ID, Binding, State, Peer, Node, DeviceID string
	Enabled                                             bool
	Version                                             int
	SampledAt                                           *time.Time
}

func validEndpoint(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || len(raw) > 300 || !webspec.Hostname(u.Hostname()) {
		return false
	}
	port, err := strconv.ParseUint(u.Port(), 10, 16)
	return err == nil && port > 0 && raw == "tcp://"+u.Host
}

func validSlot(value string) bool {
	return len(value) <= 29 && webspec.Hostname(value) && !strings.Contains(value, ".") && strings.ToLower(value) == value
}

func (r Relay) valid(i Issuer) bool {
	addr, err := netip.ParseAddrPort(r.Listen)
	return err == nil && addr.Addr().Is4() && !addr.Addr().IsMulticast() && addr.Port() >= 1024 &&
		(!r.Metered || r.Node != "") && validSlot(r.ID) && (r.Node == "" || validSlot(r.Node)) &&
		validEndpoint(r.Peer) && r.Peer != i.Peer && r.Upstream != r.Peer &&
		(r.Upstream == "" || validEndpoint(r.Upstream))
}

// Binding pins a reviewed listener, upstream and public endpoint to the same issuer.
func (r Relay) Binding(i Issuer) string {
	raw, _ := json.Marshal(r)
	return crypto.HashToken(i.binding() + string(raw))
}

// RelayPolicy applies to the aggregate of every approved slot on a node.
type RelayPolicy struct {
	Mbps, QuotaMiB int
	Period         string
}

// RelayBudget reports the current UTC period, including unconfirmed reservations.
type RelayBudget struct {
	RelayPolicy
	Version            int
	Used, Held         int64
	BySlot             map[string]int64
	Applied, Exhausted bool
	ResetAt, SampledAt *time.Time
}

func (i Issuer) statuses(network string, records []RelayStatus, budgets map[string]RelayBudget) []RelayStatus {
	slots := make(map[string]RelayStatus)
	for _, r := range i.Relays {
		var budget *RelayBudget
		if r.Metered {
			b := budgets[r.Node]
			if b.Version == 0 {
				b.Period = "month"
			}
			budget = &b
		}
		slots[r.ID] = RelayStatus{Budget: budget, DeviceID: r.DeviceID, NetworkID: network, ID: r.ID, Binding: r.Binding(i), State: "stopped", Peer: r.Peer, Node: r.Node}
	}
	var out []RelayStatus
	for _, m := range records {
		if m.NetworkID != network {
			continue
		}
		cfg, ok := slots[m.ID]
		delete(slots, m.ID)
		switch {
		case ok && cfg.Binding == m.Binding:
			m.Peer, m.Node, m.Budget, m.DeviceID = cfg.Peer, cfg.Node, cfg.Budget, cfg.DeviceID
			if m.State == "listening" && m.Budget != nil {
				if !m.Budget.Applied {
					m.State = "pending"
				} else if m.Budget.Exhausted {
					m.State = "exhausted"
				}
			}
		case !m.Enabled && m.State == "stopped":
			if !ok {
				continue
			}
			cfg.Version = m.Version
			m = cfg
		default:
			// Keep the old stop command available even if an operator removed the slot prematurely.
			m.State = "mismatch"
		}
		out = append(out, m)
	}
	for _, r := range i.Relays {
		if cfg, ok := slots[r.ID]; ok {
			out = append(out, cfg)
		}
	}
	return out
}

func (s *Service) changeRelay(ctx context.Context, a Actor, c Change) (string, error) {
	if c.RelayID == "" || c.Binding == "" || c.Version < 0 {
		return "", Invalid()
	}
	n, err := s.Store.Find(ctx, a.Workspace, c.NetworkID)
	if err != nil {
		return "", err
	}
	issuer, ok := s.issuer(a.Workspace, n)
	enabled := c.Action == "enableRelay"
	if enabled || c.Action == "installRelay" || c.Action == "setRelayLimits" {
		valid := false
		for _, r := range issuer.Relays {
			if r.ID == c.RelayID && r.Binding(issuer) == c.Binding {
				if c.Action == "installRelay" && ok {
					return s.installRelay(ctx, a, n, r, c.Version)
				}
				if c.Action == "setRelayLimits" {
					q := c.Policy
					if !ok || !r.Metered || q == nil || q.Mbps < 0 || q.Mbps > 100000 || q.QuotaMiB < 0 || q.QuotaMiB > 1000000000 || q.Period != "day" && q.Period != "month" {
						return "", Invalid()
					}
					return r.Node, s.Store.SetRelayPolicy(ctx, a, r.Node, c.Version, *q)
				}
				valid = true
				break
			}
		}
		if !ok || !valid {
			return "", Conflict()
		}
		n.Binding = issuer.binding()
	}
	r := RelayStatus{ID: c.RelayID, Binding: c.Binding, Enabled: enabled, Version: c.Version}
	return c.RelayID, s.Store.SetRelay(ctx, a, n, r)
}
