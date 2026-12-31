// Package topology traces workspace resource dependencies without controlling the resources.
package topology

import (
	"context"
	"strings"
	"unicode"
	"unicode/utf8"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

// Actor scopes an owner-authorized inventory request.
type Actor struct {
	Workspace id.WorkspaceID
	User      id.UserID
}

// Node uses its owning module's identifier across renames and upgrades.
type Node struct {
	ID, Kind, Label, State, Environment string
	UpdatedAt                           string `json:"updated_at"`
	Pending, Manual                     bool
}

// Edge points from the consumer to its provider. Manual evidence remains independent.
type Edge struct {
	Consumer, Provider, Relation, Source string
	Version                              int
	VerifiedAt                           string `json:"verified_at"`
	ManualID                             string `json:"manual_id"`
}

// Snapshot contains two independent reachability sets for a single focus.
type Snapshot struct {
	Nodes                    []Node
	Edges                    []Edge
	Dependencies, Dependents []string
	Incomplete               bool
}

// Change describes a manual annotation, never a resource lifecycle operation.
type Change struct {
	Action, ID, Kind, Label, Consumer, Provider, Relation string
}

// Store projects confirmed bindings and serializes annotation changes with their audit entries.
type Store interface {
	Read(context.Context, Actor, string) (Snapshot, error)
	Write(context.Context, Actor, Change) error
}

// Service joins the persisted inventory with panel-local device reachability.
type Service struct {
	Store  Store
	Online func(workspace, device string) bool
}

// Read reports a disconnected device separately from the observed state of its workloads.
func (s *Service) Read(ctx context.Context, a Actor, focus string) (Snapshot, error) {
	if len(focus) > 80 || strings.ContainsRune(focus, 0) {
		return Snapshot{}, invalid()
	}
	graph, err := s.Store.Read(ctx, a, focus)
	if err != nil {
		return Snapshot{}, err
	}
	for i, n := range graph.Nodes {
		if n.Kind == "device" && s.Online != nil && s.Online(a.Workspace.String(), n.ID) {
			graph.Nodes[i].State = "online"
		}
	}
	return graph, nil
}

func invalid() error {
	return apperr.InvalidArgument("TOPOLOGY_INVALID", "Check the resource and relationship.")
}

// Change validates explicit annotations before consulting the workspace inventory.
func (s *Service) Change(ctx context.Context, a Actor, c Change) (string, error) {
	validID := func(v string) bool { return len(v) > 0 && len(v) <= 80 && !strings.ContainsRune(v, 0) }
	switch c.Action {
	case "register":
		switch c.Kind {
		case "database", "storage", "tunnel", "external":
		default:
			return "", invalid()
		}
		c.Label = strings.TrimSpace(c.Label)
		if c.Label == "" || utf8.RuneCountInString(c.Label) > 100 || strings.IndexFunc(c.Label, unicode.IsControl) != -1 {
			return "", invalid()
		}
		c.ID = id.NewTopologyResource()
	case "link":
		if !validID(c.Consumer) || !validID(c.Provider) || c.Consumer == c.Provider ||
			(c.Relation != "requires" && c.Relation != "optional" && c.Relation != "related") {
			return "", invalid()
		}
		c.ID = id.NewTopologyLink()
	case "unlink", "forget":
		if !validID(c.ID) {
			return "", invalid()
		}
	default:
		return "", invalid()
	}
	if err := s.Store.Write(ctx, a, c); err != nil {
		return "", err
	}
	return c.ID, nil
}
