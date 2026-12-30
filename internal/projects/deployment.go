package projects

import (
	"context"
	"strings"
	"time"

	"solomast/internal/platform/id"
)

// DeploymentReport describes an external outcome. Identity, source and prior version come from the server.
type DeploymentReport struct {
	ServiceID     string    `json:"serviceId"`
	BaseVersion   int32     `json:"baseVersion"`
	Action        string    `json:"action"`
	Result        string    `json:"result"`
	TargetVersion string    `json:"targetVersion"`
	Commit        string    `json:"commit"`
	OccurredAt    time.Time `json:"occurredAt"`
	Notes         string    `json:"notes"`
	FailureReason string    `json:"failureReason"`
	IterationID   string    `json:"iterationId"`
	MilestoneID   string    `json:"milestoneId"`
	WorkItemIDs   []string  `json:"workItemIds"`
	ServiceCheck
}

func (c *DeploymentReport) validate(now time.Time) error {
	c.TargetVersion = strings.TrimSpace(c.TargetVersion)
	c.FailureReason = strings.TrimSpace(c.FailureReason)
	c.Notes = strings.TrimSpace(c.Notes)
	if c.Action != "deploy" && c.Action != "rollback" || c.Result != "succeeded" && c.Result != "failed" {
		return invalidEnvironment("Report a completed deploy or rollback with its result.")
	}
	if (c.Result == "failed") != (c.FailureReason != "") || len(c.FailureReason) > 2000 {
		return invalidEnvironment("Provide a failure reason only for failed attempts.")
	}
	if c.TargetVersion == "" || len(c.TargetVersion) > 160 || len(c.Notes) > 4000 || len(c.WorkItemIDs) > 200 || c.Commit != "" && !deploymentCommitPattern.MatchString(c.Commit) {
		return invalidEnvironment("Check the target version, commit, notes and linked tasks.")
	}
	if c.OccurredAt.IsZero() || c.OccurredAt.After(now.Add(time.Minute)) || c.CheckedAt != nil && c.CheckedAt.Before(c.OccurredAt) {
		return invalidEnvironment("Report the actual deployment time before any resulting health check.")
	}
	return nil
}

func (c DeploymentReport) link(ctx context.Context, tx Tx, scope ProjectScope, snapshot *DeploymentSnapshot) error {
	if c.MilestoneID != "" {
		key, err := id.ParseMilestone(c.MilestoneID)
		if err != nil {
			return invalidEnvironment("Invalid milestone ID.")
		}
		m, err := tx.ProjectMilestone(ctx, scope, key)
		if err != nil {
			return err
		}
		snapshot.MilestoneID, snapshot.MilestoneTitle = m.ID, m.Title
		if m.IterationID != "" {
			if c.IterationID != "" && c.IterationID != string(m.IterationID) {
				return invalidEnvironment("The milestone belongs to another iteration.")
			}
			c.IterationID = string(m.IterationID)
		}
	}
	if c.IterationID != "" {
		key, err := id.ParseIteration(c.IterationID)
		if err != nil {
			return invalidEnvironment("Invalid iteration ID.")
		}
		it, err := tx.ProjectIteration(ctx, scope, key)
		if err != nil {
			return err
		}
		snapshot.IterationID, snapshot.IterationTitle = it.ID, it.Title
	}
	items, err := linkedProjectTasks(ctx, tx, scope, c.WorkItemIDs)
	if err != nil {
		return err
	}
	if len(items) != len(c.WorkItemIDs) {
		return invalidEnvironment("Duplicate work item.")
	}
	snapshot.Items = make([]ReleasedWorkItem, 0, len(items))
	for _, key := range c.WorkItemIDs {
		snapshot.Items = append(snapshot.Items, ReleasedWorkItem{ID: key, Title: items[key].Title})
	}
	return nil
}

// RecordDeployment commits a service revision and its immutable history entry together.
func (s *Service) RecordDeployment(ctx context.Context, scope ProjectScope, c DeploymentReport) (DeploymentRecord, error) {
	var saved DeploymentRecord
	now := s.clock.Now().UTC()
	if err := c.validate(now); err != nil {
		return saved, err
	}
	err := writeProjectRecord(ctx, s, scope, "deployment.recorded", func(tx Tx, _ Project) (id.DeploymentID, int32, error) {
		v, err := loadService(ctx, tx, scope, c.ServiceID, c.BaseVersion)
		if err != nil {
			return "", 0, err
		}
		if v.LastAttemptAt != nil && c.OccurredAt.Before(*v.LastAttemptAt) {
			return "", 0, invalidEnvironment("This report predates the last recorded attempt.")
		}
		check := EnvironmentService{}
		if err = check.observe(c.ServiceCheck, scope.AgentName, true, now); err != nil {
			return "", 0, err
		}
		saved = DeploymentRecord{
			ID: id.NewDeployment(), ServiceID: v.ID, Revision: v.Revision + 1, Action: c.Action, Result: c.Result, Source: "agent",
			OccurredAt: c.OccurredAt.UTC(), FromVersion: v.CurrentVersion, TargetVersion: c.TargetVersion, Commit: c.Commit, Notes: c.Notes,
			FailureReason: c.FailureReason, AgentID: scope.AgentID, AgentName: scope.AgentName,
			Snapshot: DeploymentSnapshot{ServiceLocation: v.ServiceLocation, ServiceCheck: check.ServiceCheck},
		}
		if err = c.link(ctx, tx, scope, &saved.Snapshot); err != nil {
			return "", 0, err
		}
		v.Revision = saved.Revision
		v.LastAction, v.LastResult, v.LastTarget, v.LastAttemptAt = c.Action, c.Result, c.TargetVersion, &saved.OccurredAt
		// A failed target's health check says nothing about the version still serving traffic.
		if c.Result == "succeeded" {
			v.CurrentVersion, v.Commit = c.TargetVersion, c.Commit
			v.ServiceCheck, v.CheckedBy = check.ServiceCheck, check.CheckedBy
		}
		if _, err = tx.SaveEnvironmentService(ctx, scope, v); err != nil {
			return "", 0, err
		}
		return saved.ID, saved.Revision, tx.InsertDeployment(ctx, scope, saved)
	})
	return saved, err
}
