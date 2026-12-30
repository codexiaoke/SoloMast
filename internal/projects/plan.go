package projects

import (
	"context"
	"time"

	"solomast/internal/platform/id"
)

// ProjectPlan is the project-scoped read model shared by the workbench and MCP.
type ProjectPlan struct {
	Iterations []Iteration `json:"iterations"`
	Milestones []Milestone `json:"milestones"`
}

// Iteration keeps execution, acceptance and actual releases independent.
type Iteration struct {
	ID          id.IterationID     `json:"id"`
	Version     int32              `json:"version"`
	Title       string             `json:"title"`
	Goal        string             `json:"goal"`
	Status      string             `json:"status"`
	StartDate   string             `json:"startDate"`
	TargetDate  string             `json:"targetDate"`
	Blocker     string             `json:"blocker"`
	Delivery    string             `json:"delivery"`
	Acceptance  string             `json:"acceptance"`
	WorkItemIDs []string           `json:"workItemIds"`
	Releases    []IterationRelease `json:"releases"`
	AgentID     id.AgentID         `json:"agentId"`
	AgentName   string             `json:"agentName"`
	UpdatedAt   time.Time          `json:"updatedAt"`
}

// IterationRelease preserves the outcome reported by an authenticated Agent.
type IterationRelease struct {
	Version     string             `json:"version"`
	Channel     string             `json:"channel"`
	PublishedOn string             `json:"publishedOn"`
	Notes       string             `json:"notes"`
	Items       []ReleasedWorkItem `json:"items"`
	AgentID     id.AgentID         `json:"agentId"`
	AgentName   string             `json:"agentName"`
}

// ReleasedWorkItem keeps release notes readable after a task is renamed or removed.
type ReleasedWorkItem struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// Milestone may belong directly to a project or to one of its iterations.
type Milestone struct {
	ID          id.MilestoneID `json:"id"`
	Version     int32          `json:"version"`
	IterationID id.IterationID `json:"iterationId"`
	Title       string         `json:"title"`
	Status      string         `json:"status"`
	TargetDate  string         `json:"targetDate"`
	ReachedOn   string         `json:"reachedOn"`
	Result      string         `json:"result"`
	AgentID     id.AgentID     `json:"agentId"`
	AgentName   string         `json:"agentName"`
	UpdatedAt   time.Time      `json:"updatedAt"`
}

// PlanQueries scopes all reads and conditional writes to the current project.
type PlanQueries interface {
	ProjectPlan(context.Context, ProjectScope) (ProjectPlan, error)
	ProjectIteration(context.Context, ProjectScope, id.IterationID) (Iteration, error)
	SaveProjectIteration(context.Context, ProjectScope, Iteration) (Iteration, error)
	ProjectMilestone(context.Context, ProjectScope, id.MilestoneID) (Milestone, error)
	SaveProjectMilestone(context.Context, ProjectScope, Milestone) (Milestone, error)
}

// ReadPlan authorizes the project before returning its shared plan.
func (s *Service) ReadPlan(ctx context.Context, scope ProjectScope) (ProjectPlan, error) {
	if _, err := s.GetProject(ctx, scope.ActorID, scope.WorkspaceID, scope.ProjectID); err != nil {
		return ProjectPlan{}, err
	}
	return s.store.ProjectPlan(ctx, scope)
}
