// Package mesh manages workspace networks without enrolling the client for host administration.
package mesh

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"net/netip"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
)

// Actor identifies the owner authorizing a change.
type Actor struct {
	Workspace id.WorkspaceID
	User      id.UserID
}

// Network pins the issuer on first approval so a configuration swap cannot reroute grants.
type Network struct {
	ID, Name, CIDR, Binding, Destination string
	Relays                               []RelayStatus
}

// Member holds only metadata, never the EasyTier secret.
type Member struct {
	AllowTun                                            bool
	ID, NetworkID, DeviceName, Address, Instance, State string
	InviteUntil, ValidUntil, Updated                    time.Time
	Owner                                               id.UserID
}

// Snapshot includes configured but unused address pools for the network form.
type Snapshot struct {
	Networks  []Network
	Members   []Member
	Available []string
}

// Change carries a single owner intent. RequestCode is the digest, not the bearer.
type Change struct {
	Policy                                               *RelayPolicy
	AllowTun                                             bool
	Action, Name, CIDR, NetworkID, RequestCode, MemberID string
	Hours                                                int
	RelayID, Binding                                     string
	Version                                              int
}

// Store serializes address reservations and compares revisions before accepting a receipt.
type Store interface {
	List(context.Context, id.WorkspaceID) (Snapshot, error)
	Relays(context.Context, id.WorkspaceID, string) ([]RelayStatus, error)
	RelayBudgets(context.Context, id.WorkspaceID) (map[string]RelayBudget, error)
	SetRelayPolicy(context.Context, Actor, string, int, RelayPolicy) error
	AuthorizeInstall(context.Context, Actor, Network, Relay, int) error
	SetRelay(context.Context, Actor, Network, RelayStatus) error
	Create(context.Context, Actor, Network) error
	Remove(context.Context, Actor, string) error
	Find(context.Context, id.WorkspaceID, string) (Network, error)
	Invite(context.Context, Actor, Network, Member, string, string) error
	Lookup(context.Context, id.WorkspaceID, string, string) (Network, Member, error)
	Transition(context.Context, Actor, Member, string, time.Time, bool) (Member, error)
}

// Service separates trusted issuer configuration from user-supplied fields.
type Service struct {
	Fleet   RelayFleet
	Store   Store
	Issuers []Issuer
	CLI     string
}

// Invalid rejects malformed changes without echoing invitation material.
func Invalid() error {
	return apperr.InvalidArgument("MESH_INVALID", "Check the network, private /24, device request and duration.")
}

// Denied conceals whether an enrollment exists in a different workspace.
func Denied() error { return apperr.Forbidden("MESH_DENIED", "Invalid or expired device enrollment.") }

// Conflict rejects stale changes, duplicate registrations and occupied ranges.
func Conflict() error {
	return apperr.Conflict("MESH_CONFLICT", "Check the current network, invitation and member state.")
}

func unavailable() error {
	return apperr.Conflict("MESH_ISSUER", "The dedicated network issuer is unavailable or changed.")
}

func validCIDR(value string) bool {
	p, err := netip.ParsePrefix(value)
	return err == nil && p.Addr().Is4() && p.Addr().IsPrivate() && p.Bits() == 24 && p.Masked().String() == value
}

func (s *Service) issuer(ws id.WorkspaceID, n Network) (Issuer, bool) {
	for _, i := range s.Issuers {
		if i.Workspace == ws && i.CIDR == n.CIDR && (n.Binding == "" || n.Binding == i.binding()) {
			return i, true
		}
	}
	return Issuer{}, false
}

// List keeps a saved network visible when its issuer is offline or unconfigured.
func (s *Service) List(ctx context.Context, a Actor) (Snapshot, error) {
	v, err := s.Store.List(ctx, a.Workspace)
	if err != nil {
		return Snapshot{}, err
	}
	records, err := s.Store.Relays(ctx, a.Workspace, "")
	if err != nil {
		return Snapshot{}, err
	}
	budgets, err := s.Store.RelayBudgets(ctx, a.Workspace)
	if err != nil {
		return Snapshot{}, err
	}
	used := map[string]bool{}
	for k, n := range v.Networks {
		used[n.CIDR] = true
		i, ok := s.issuer(a.Workspace, n)
		v.Networks[k].Relays = i.statuses(n.ID, records, budgets)
		if ok {
			v.Networks[k].Destination = i.Destination
		}
	}
	v.Available = []string{}
	for _, i := range s.Issuers {
		if i.Workspace == a.Workspace && !used[i.CIDR] {
			v.Available = append(v.Available, i.CIDR)
		}
	}
	slices.Sort(v.Available)
	now := time.Now()
	for k, m := range v.Members {
		if m.State != "revoked" && m.State != "revoking" && (!now.Before(m.ValidUntil) || m.State == "pending" && !now.Before(m.InviteUntil)) {
			v.Members[k].State = "expired"
		}
	}
	return v, nil
}

// Change accepts only dedicated issuer slots and device-generated proofs.
func (s *Service) Change(ctx context.Context, a Actor, c Change) (string, error) {
	name := strings.TrimSpace(c.Name)
	if (c.Action == "create" || c.Action == "invite") && (name == "" || len(name) > 80 || strings.IndexFunc(name, unicode.IsControl) >= 0) {
		return "", Invalid()
	}
	switch c.Action {
	case "enableRelay", "disableRelay", "setRelayLimits", "installRelay":
		return s.changeRelay(ctx, a, c)
	case "create":
		if !validCIDR(c.CIDR) {
			return "", Invalid()
		}
		n := Network{ID: id.NewVirtualNetwork(), Name: name, CIDR: c.CIDR}
		return n.ID, s.Store.Create(ctx, a, n)
	case "remove":
		return c.NetworkID, s.Store.Remove(ctx, a, c.NetworkID)
	case "invite":
		code, err := hex.DecodeString(c.RequestCode)
		if err != nil || len(code) != 32 || c.Hours < 1 || c.Hours > 168 {
			return "", Invalid()
		}
		n, err := s.Store.Find(ctx, a.Workspace, c.NetworkID)
		if err != nil {
			return "", err
		}
		i, ok := s.issuer(a.Workspace, n)
		if !ok {
			return "", unavailable()
		}
		n.Binding = i.binding()
		dest, _ := netip.ParseAddrPort(i.Destination)
		now := time.Now().UTC()
		m := Member{AllowTun: c.AllowTun, ID: id.NewNetworkMember(), NetworkID: n.ID, DeviceName: name, Instance: uuid.NewString(), InviteUntil: now.Add(10 * time.Minute), ValidUntil: now.Add(time.Duration(c.Hours) * time.Hour)}
		return m.ID, s.Store.Invite(ctx, a, n, m, strings.ToLower(c.RequestCode), dest.Addr().String())
	case "revoke":
		return c.MemberID, s.revoke(ctx, a, c.MemberID)
	default:
		return "", Invalid()
	}
}

func (s *Service) revoke(ctx context.Context, a Actor, member string) error {
	n, m, err := s.Store.Lookup(ctx, a.Workspace, member, "")
	if err != nil {
		return err
	}
	if m.State == "revoked" {
		return nil
	}
	if m.State == "pending" || !time.Now().Before(m.ValidUntil) {
		_, err = s.Store.Transition(ctx, a, m, "revoked", m.ValidUntil, false)
		return err
	}
	if m.State == "issuing" && time.Since(m.Updated) < 15*time.Second {
		return Conflict()
	}
	if m.State != "revoking" {
		m, err = s.Store.Transition(ctx, a, m, "revoking", m.ValidUntil, false)
		if err != nil {
			return err
		}
	}
	i, ok := s.issuer(a.Workspace, n)
	if !ok {
		return unavailable()
	}
	if err := i.revoke(ctx, s.CLI, m.Instance); err != nil {
		return err
	}
	_, err = s.Store.Transition(ctx, a, m, "revoked", m.ValidUntil, false)
	return err
}

// Delivery contains a secret only during the authenticated device claim.
type Delivery struct {
	STUNServers                                                               []string
	AllowTun                                                                  bool
	Label, InstanceID, Address, Network, Peer, Destination, Credential, State string
	ValidUntil                                                                time.Time
	Relays                                                                    []RelayStatus
}

// Enroll never accepts a panel session in place of a device proof.
func (s *Service) Enroll(ctx context.Context, ws id.WorkspaceID, member, token, action string) (Delivery, error) {
	var empty Delivery
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != 32 || !id.ValidNetworkMember(member) {
		return empty, Denied()
	}
	n, m, err := s.Store.Lookup(ctx, ws, member, crypto.HashToken(token))
	if err != nil {
		return empty, err
	}
	i, ok := s.issuer(ws, n)
	if !ok {
		return empty, unavailable()
	}
	a := Actor{Workspace: ws, User: m.Owner}
	d := Delivery{STUNServers: i.STUNServers, AllowTun: m.AllowTun, Label: n.Name, InstanceID: m.Instance, Address: m.Address, Network: i.Network, Peer: i.Peer, Destination: i.Destination, ValidUntil: m.ValidUntil, State: m.State}
	if action == "inspect" || action == "claim" {
		records, err := s.Store.Relays(ctx, ws, n.ID)
		if err != nil {
			return empty, err
		}
		budgets, err := s.Store.RelayBudgets(ctx, ws)
		if err != nil {
			return empty, err
		}
		for _, r := range i.statuses(n.ID, records, budgets) {
			if r.Enabled && r.State == "listening" {
				d.Relays = append(d.Relays, r)
			}
		}
	}
	switch action {
	case "inspect":
		return d, nil
	case "confirm":
		if m.State == "installed" {
			return d, nil
		}
		if m.State != "issued" {
			return empty, Conflict()
		}
		d.State = "installed"
		_, err = s.Store.Transition(ctx, a, m, d.State, m.ValidUntil, true)
		return d, err
	case "claim":
		// An interrupted claim can reuse only the same ID and the original deadline.
		retry := m.State == "issuing" && time.Since(m.Updated) >= 15*time.Second
		if m.State != "pending" && m.State != "issued" && !retry {
			return empty, Conflict()
		}
		m, err = s.Store.Transition(ctx, a, m, "issuing", m.ValidUntil, true)
		if err != nil {
			return empty, err
		}
		key, end, err := i.issue(ctx, s.CLI, m.Instance, m.ValidUntil)
		if err != nil {
			return empty, err
		}
		m, err = s.Store.Transition(ctx, a, m, "issued", end, true)
		if err != nil {
			return empty, err
		}
		d.Credential, d.ValidUntil, d.State = key, m.ValidUntil, m.State
		return d, nil
	default:
		return empty, Invalid()
	}
}
