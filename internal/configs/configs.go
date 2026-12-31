// Package configs resolves scoped application templates and platform policy for
// the panel, external project agents and single-service consumers.
package configs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

// Actor is constructed from a session or an authenticated agent grant.
type Actor struct {
	Workspace id.WorkspaceID
	User      id.UserID
	Agent     id.AgentID
	Name      string
}

// Entry represents an explicit override or a tombstone restoring inheritance.
type Entry struct {
	Content     string `json:"content"`
	Environment string `json:"environment"`
	Format      string `json:"format"`
	Name        string `json:"name"`
	ProjectID   string `json:"projectId"`
	Removed     bool   `json:"removed"`
	ServiceID   string `json:"serviceId"`
}

// Revision attributes a publication or proposal without storing runtime secrets.
type Revision struct {
	ID        string `json:"id"`
	Entry     Entry  `json:"entry"`
	Revision  int    `json:"revision"`
	State     string `json:"state"`
	Author    string `json:"author"`
	Reviewer  string `json:"reviewer"`
	CreatedAt string `json:"createdAt"`
}

// Target identifies an existing service and its configuration policy.
type Target struct {
	ID           string `json:"id"`
	Environment  string `json:"environment"`
	Service      string `json:"service"`
	Version      string `json:"version"`
	PollSeconds  int    `json:"pollSeconds"`
	TokenDays    int    `json:"tokenDays"`
	DirectWrites bool   `json:"directWrites"`
	ProjectID    string `json:"-"`
	ProjectName  string `json:"-"`
}

// Project is a workspace-scoped navigation destination.
type Project struct {
	ID, Name     string
	Environments []string
	Pending      int
}

// Consumer distinguishes a successful download from an application confirmation.
type Consumer struct {
	ID, ServiceID, Environment, Service, Label, ExpiresAt, LastSeen, Applied, AppliedAt, Reported, Result, ReportedAt string
}

// Index exposes only the selected project and its inherited settings.
type Index struct {
	Projects  []Project  `json:"-"`
	Targets   []Target   `json:"targets"`
	Entries   []Revision `json:"entries"`
	Pending   []Revision `json:"pending"`
	Clients   []Consumer `json:"-"`
	CanManage bool       `json:"-"`
}

// Change binds a confirmation to a previous preview and exact scope revision.
type Change struct {
	Action       string `json:"action"`
	Entry        Entry  `json:"entry"`
	BaseRevision int    `json:"baseRevision"`
	Preview      string `json:"preview"`
	ReviewID     string `json:"reviewId"`
}

// Impact includes unchanged targets with a more specific override.
type Impact struct {
	ServiceID   string `json:"serviceId"`
	Environment string `json:"environment"`
	Service     string `json:"service"`
	Changed     bool   `json:"changed"`
}

// Preview is recalculated in the publishing transaction.
type Preview struct {
	Preview  string   `json:"preview"`
	Approval bool     `json:"approval"`
	Impacts  []Impact `json:"impacts"`
	State    string   `json:"state"`
}

// File is a rendered selection, with placeholders left intact.
type File struct {
	Content string `json:"content"`
	Format  string `json:"format"`
	Name    string `json:"name"`
}

// Bundle is ordered by name so two equivalent releases share a version.
type Bundle struct {
	Version     string
	PollSeconds int
	Unchanged   bool
	Files       []File
}

// Credential selects a service reader to create or revoke.
type Credential struct{ Action, ProjectID, Environment, ServiceID, Label, ClientID string }

// Issued contains the token only at creation.
type Issued struct{ ID, Token, ExpiresAt string }

// Service is the shared control and delivery boundary.
type Service interface {
	List(context.Context, Actor, string) (Index, error)
	History(context.Context, Actor, Entry) ([]Revision, error)
	Change(context.Context, Actor, Change) (Preview, error)
	Credential(context.Context, Actor, Credential) (Issued, error)
	Runtime(context.Context, id.WorkspaceID, string, string, string) (Bundle, error)
}

// Conflict asks callers to refresh instead of accepting a stale plan.
func Conflict() error {
	return apperr.Conflict("CONFIG_CHANGED", "Refresh configuration and preview again.")
}

// Denied hides resources outside the authorized scope.
func Denied() error { return apperr.Forbidden("CONFIG_DENIED", "Configuration action not permitted.") }

// Invalid rejects malformed targets and unsupported operations.
func Invalid() error {
	return apperr.InvalidArgument("CONFIG_INVALID", "Check the configuration scope, name, format and content.")
}

// SameKey excludes format because a path can have only one effective value.
func (e Entry) SameKey(other Entry) bool {
	return e.ProjectID == other.ProjectID && e.Environment == other.Environment && e.ServiceID == other.ServiceID && e.Name == other.Name
}

func (e Entry) applies(t Target) bool {
	return (e.ProjectID == "" || e.ProjectID == t.ProjectID) && (e.Environment == "" || e.Environment == t.Environment) && (e.ServiceID == "" || e.ServiceID == t.ID)
}

func rank(e Entry) int {
	switch {
	case e.ServiceID != "":
		return 3
	case e.Environment != "":
		return 2
	case e.ProjectID != "":
		return 1
	}
	return 0
}

func digest(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// Resolve is shared by preview, reader issuance, inventory and runtime delivery.
func Resolve(t Target, rows []Revision) (Target, []File) {
	selected := map[string]Entry{}
	for _, r := range rows {
		e := r.Entry
		if e.Removed || !e.applies(t) {
			continue
		}
		if prev, ok := selected[e.Name]; !ok || rank(prev) < rank(e) {
			selected[e.Name] = e
		}
	}
	t.PollSeconds = 30
	t.TokenDays = 30
	t.DirectWrites = false
	files := []File{}
	for _, e := range selected {
		if e.Format != "policy" {
			files = append(files, File{e.Content, e.Format, e.Name})
			continue
		}
		switch e.Name {
		case "runtime.pollSeconds":
			t.PollSeconds, _ = strconv.Atoi(e.Content)
		case "runtime.tokenDays":
			t.TokenDays, _ = strconv.Atoi(e.Content)
		case "agents.directWrites":
			t.DirectWrites = e.Content == "true" && development(t.Environment)
		}
	}
	slices.SortFunc(files, func(a, b File) int { return strings.Compare(a.Name, b.Name) })
	t.Version = digest(files)
	return t, files
}

func development(env string) bool {
	switch strings.ToLower(env) {
	case "dev", "development", "test", "testing", "开发", "开发环境", "测试", "测试环境":
		return true
	}
	return false
}
