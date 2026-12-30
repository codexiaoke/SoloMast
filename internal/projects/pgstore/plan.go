package pgstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/id"
	"solomast/internal/projects"
	"solomast/internal/projects/pgstore/dbgen"
)

func iterationFromRow(r dbgen.ProjectsIteration) (projects.Iteration, error) {
	item := projects.Iteration{ID: id.IterationID(r.ID), Version: r.Version, Title: r.Title, Goal: r.Goal, Status: r.Status, StartDate: fromPgDate(r.StartDate), TargetDate: fromPgDate(r.TargetDate),
		Blocker: r.Blocker, Delivery: r.Delivery, Acceptance: r.Acceptance, WorkItemIDs: r.WorkItemIds, AgentID: id.AgentID(r.AgentID), AgentName: r.AgentName, UpdatedAt: r.UpdatedAt}
	if err := json.Unmarshal(r.Releases, &item.Releases); err != nil {
		return item, fmt.Errorf("decode release history: %w", err)
	}
	return item, nil
}

func milestoneFromRow(r dbgen.ProjectsMilestone) projects.Milestone {
	m := projects.Milestone{ID: id.MilestoneID(r.ID), Version: r.Version, Title: r.Title, Status: r.Status, TargetDate: fromPgDate(r.TargetDate), ReachedOn: fromPgDate(r.ReachedOn), Result: r.Result, AgentID: id.AgentID(r.AgentID), AgentName: r.AgentName, UpdatedAt: r.UpdatedAt}
	if r.IterationID != nil {
		m.IterationID = id.IterationID(*r.IterationID)
	}
	return m
}

// ProjectPlan includes project-wide checkpoints even when no iteration is active.
func (s *txStore) ProjectPlan(ctx context.Context, scope projects.ProjectScope) (projects.ProjectPlan, error) {
	plan := projects.ProjectPlan{Iterations: []projects.Iteration{}, Milestones: []projects.Milestone{}}
	milestones, err := s.q.ListProjectMilestones(ctx, dbgen.ListProjectMilestonesParams{WorkspaceID: scope.WorkspaceID.String(), ProjectID: scope.ProjectID.String()})
	if err != nil {
		return plan, fmt.Errorf("list project milestones: %w", err)
	}
	for _, r := range milestones {
		plan.Milestones = append(plan.Milestones, milestoneFromRow(r))
	}
	rows, err := s.q.ListProjectIterations(ctx, dbgen.ListProjectIterationsParams{WorkspaceID: scope.WorkspaceID.String(), ProjectID: scope.ProjectID.String()})
	if err != nil {
		return plan, fmt.Errorf("list project iterations: %w", err)
	}
	for _, r := range rows {
		item, err := iterationFromRow(r)
		if err != nil {
			return plan, err
		}
		plan.Iterations = append(plan.Iterations, item)
	}
	return plan, nil
}

// ProjectIteration looks up the version to patch within the authorized project.
func (s *txStore) ProjectIteration(ctx context.Context, scope projects.ProjectScope, key id.IterationID) (projects.Iteration, error) {
	row, err := s.q.GetProjectIteration(ctx, dbgen.GetProjectIterationParams{WorkspaceID: scope.WorkspaceID.String(), ProjectID: scope.ProjectID.String(), ID: string(key)})
	if errors.Is(err, pgx.ErrNoRows) {
		return projects.Iteration{}, apperr.NotFound("ITERATION_NOT_FOUND", "Iteration not found in this project.")
	}
	if err != nil {
		return projects.Iteration{}, fmt.Errorf("read iteration: %w", err)
	}
	return iterationFromRow(row)
}

// ProjectMilestone reads one checkpoint without exposing other projects' IDs.
func (s *txStore) ProjectMilestone(ctx context.Context, scope projects.ProjectScope, key id.MilestoneID) (projects.Milestone, error) {
	row, err := s.q.GetProjectMilestone(ctx, dbgen.GetProjectMilestoneParams{WorkspaceID: scope.WorkspaceID.String(), ProjectID: scope.ProjectID.String(), ID: string(key)})
	if errors.Is(err, pgx.ErrNoRows) {
		return projects.Milestone{}, apperr.NotFound("MILESTONE_NOT_FOUND", "Milestone not found in this project.")
	}
	if err != nil {
		return projects.Milestone{}, fmt.Errorf("read milestone: %w", err)
	}
	return milestoneFromRow(row), nil
}

func planWriteError(err error) error {
	// A conditional upsert returns no row if a concurrent Agent committed the next revision.
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.Conflict("PLAN_CONFLICT", "Read the latest project plan before saving.")
	}
	if e, ok := errors.AsType[*pgconn.PgError](err); ok && e.Code == pgUniqueViolationCode {
		return apperr.Conflict("PLAN_TITLE_EXISTS", "A record with this title already exists.")
	}
	return fmt.Errorf("save project plan: %w", err)
}

// SaveProjectIteration relies on the conditional upsert to protect concurrent revisions.
func (s *txStore) SaveProjectIteration(ctx context.Context, scope projects.ProjectScope, item projects.Iteration) (projects.Iteration, error) {
	start, err := toPgDate(item.StartDate)
	if err != nil {
		return projects.Iteration{}, err
	}
	target, err := toPgDate(item.TargetDate)
	if err != nil {
		return projects.Iteration{}, err
	}
	releases, err := json.Marshal(item.Releases)
	if err != nil {
		return projects.Iteration{}, fmt.Errorf("encode releases: %w", err)
	}
	row, err := s.q.SaveProjectIteration(ctx, dbgen.SaveProjectIterationParams{
		WorkspaceID: scope.WorkspaceID.String(), ProjectID: scope.ProjectID.String(), ID: string(item.ID), Version: item.Version, Title: item.Title, Goal: item.Goal, Status: item.Status,
		StartDate: start, TargetDate: target, Blocker: item.Blocker, Delivery: item.Delivery, Acceptance: item.Acceptance, WorkItemIds: nonNilStrings(item.WorkItemIDs), Releases: releases,
		AgentID: scope.AgentID.String(), AgentName: scope.AgentName})
	if err != nil {
		return projects.Iteration{}, planWriteError(err)
	}
	return iterationFromRow(row)
}

// SaveProjectMilestone preserves independently versioned checkpoints.
func (s *txStore) SaveProjectMilestone(ctx context.Context, scope projects.ProjectScope, item projects.Milestone) (projects.Milestone, error) {
	target, err := toPgDate(item.TargetDate)
	if err != nil {
		return projects.Milestone{}, err
	}
	reached, err := toPgDate(item.ReachedOn)
	if err != nil {
		return projects.Milestone{}, err
	}
	var iteration *string
	if item.IterationID != "" {
		key := string(item.IterationID)
		iteration = &key
	}
	row, err := s.q.SaveProjectMilestone(ctx, dbgen.SaveProjectMilestoneParams{
		WorkspaceID: scope.WorkspaceID.String(), ProjectID: scope.ProjectID.String(), ID: string(item.ID), Version: item.Version, IterationID: iteration, Title: item.Title, Status: item.Status,
		TargetDate: target, ReachedOn: reached, Result: item.Result, AgentID: scope.AgentID.String(), AgentName: scope.AgentName})
	if err != nil {
		return projects.Milestone{}, planWriteError(err)
	}
	return milestoneFromRow(row), nil
}
