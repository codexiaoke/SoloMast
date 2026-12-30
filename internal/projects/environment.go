package projects

import (
	"context"
	"time"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
)

// ServiceLocation is copied into deployment history so later changes cannot rewrite it.
type ServiceLocation struct {
	Environment string `json:"environment"`
	Service     string `json:"service"`
	Device      string `json:"device"`
	URL         string `json:"url"`
	Port        int32  `json:"port"`
	Method      string `json:"method"`
	Repository  string `json:"repository"`
	Branch      string `json:"branch"`
}

// ServiceCheck represents a dated observation, not live monitoring.
type ServiceCheck struct {
	Health    string     `json:"health"`
	CheckedAt *time.Time `json:"checkedAt"`
}

// EnvironmentService keeps the observed running version separate from the latest attempt.
type EnvironmentService struct {
	ServiceLocation
	ServiceCheck
	ID             id.EnvironmentServiceID `json:"id"`
	Revision       int32                   `json:"revision"`
	CurrentVersion string                  `json:"currentVersion"`
	Commit         string                  `json:"commit"`
	CheckedBy      string                  `json:"checkedBy"`
	LastAction     string                  `json:"lastAction"`
	LastResult     string                  `json:"lastResult"`
	LastTarget     string                  `json:"lastTarget"`
	LastAttemptAt  *time.Time              `json:"lastAttemptAt"`
	AgentID        id.AgentID              `json:"agentId"`
	AgentName      string                  `json:"agentName"`
	UpdatedAt      time.Time               `json:"updatedAt"`
}

// DeploymentSnapshot preserves the service and linked records at the time of a report.
type DeploymentSnapshot struct {
	ServiceLocation
	ServiceCheck
	IterationID    id.IterationID     `json:"iterationId"`
	IterationTitle string             `json:"iterationTitle"`
	MilestoneID    id.MilestoneID     `json:"milestoneId"`
	MilestoneTitle string             `json:"milestoneTitle"`
	Items          []ReleasedWorkItem `json:"items"`
}

// DeploymentRecord is an append-only account of a completed external attempt.
type DeploymentRecord struct {
	ID            id.DeploymentID         `json:"id"`
	ServiceID     id.EnvironmentServiceID `json:"serviceId"`
	Revision      int32                   `json:"revision"`
	Action        string                  `json:"action"`
	Result        string                  `json:"result"`
	Source        string                  `json:"source"`
	OccurredAt    time.Time               `json:"occurredAt"`
	FromVersion   string                  `json:"fromVersion"`
	TargetVersion string                  `json:"targetVersion"`
	Commit        string                  `json:"commit"`
	Notes         string                  `json:"notes"`
	FailureReason string                  `json:"failureReason"`
	AgentID       id.AgentID              `json:"agentId"`
	AgentName     string                  `json:"agentName"`
	Snapshot      DeploymentSnapshot      `json:"snapshot"`
}

// ProjectEnvironments carries the service directory and one page of history.
type ProjectEnvironments struct {
	Services    []EnvironmentService `json:"services"`
	Deployments []DeploymentRecord   `json:"deployments"`
	HasMore     bool                 `json:"hasMore"`
}

// EnvironmentQueries keeps reports and their service revisions in the same project transaction.
type EnvironmentQueries interface {
	ProjectEnvironments(context.Context, ProjectScope, id.EnvironmentServiceID, int32) (ProjectEnvironments, error)
	EnvironmentService(context.Context, ProjectScope, id.EnvironmentServiceID) (EnvironmentService, error)
	SaveEnvironmentService(context.Context, ProjectScope, EnvironmentService) (EnvironmentService, error)
	InsertDeployment(context.Context, ProjectScope, DeploymentRecord) error
}

// ReadEnvironments uses the same project access check for workbench and external agents.
func (s *Service) ReadEnvironments(ctx context.Context, scope ProjectScope, serviceID string, offset int32) (ProjectEnvironments, error) {
	if _, err := s.GetProject(ctx, scope.ActorID, scope.WorkspaceID, scope.ProjectID); err != nil {
		return ProjectEnvironments{}, err
	}
	var key id.EnvironmentServiceID
	if serviceID != "" {
		var err error
		key, err = id.ParseEnvironmentService(serviceID)
		if err != nil {
			return ProjectEnvironments{}, invalidEnvironment("Invalid service ID.")
		}
	}
	if offset < 0 || offset > 1000000 {
		return ProjectEnvironments{}, invalidEnvironment("Invalid deployment history offset.")
	}
	return s.store.ProjectEnvironments(ctx, scope, key, offset)
}

func invalidEnvironment(message string) error {
	return apperr.InvalidArgument("INVALID_ENVIRONMENT", message)
}
