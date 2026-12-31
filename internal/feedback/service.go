package feedback

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
)

const (
	defaultPageLimit  = 30
	maxPageLimit      = 100
	maxPageOffset     = 1_000_000
	maxTitleLen       = 160
	maxDetailLen      = 10_000
	maxReplyLen       = 4_000
	maxNotesLen       = 4_000
	maxReporterLen    = 120
	maxContactLen     = 200
	maxVersionLen     = 64
	maxDisplayNameLen = 120
	maxWelcomeLen     = 600
	maxPublicItems    = 100
)

var (
	slugPattern  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,62}[a-z0-9]$`)
	colorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

// ErrSlugTaken signals a portal slug already used by another project.
var ErrSlugTaken = errors.New("feedback portal slug already exists")

// ErrProjectNotFound signals a target project does not exist in the workspace.
var ErrProjectNotFound = errors.New("project not found in workspace")

// ErrNotFound signals a missing portal or feedback item.
var ErrNotFound = errors.New("feedback resource not found")

// Service coordinates workspace feedback triage and anonymous public portal access.
type Service struct {
	store             Store
	access            AccessChecker
	tasks             ProjectTaskCreator
	clock             clock.Clock
	onPublicSubmitted func(ctx context.Context, portal Portal, item Item)
}

// SetOnPublicSubmitted registers a best-effort callback invoked after an anonymous feedback submission commits.
func (s *Service) SetOnPublicSubmitted(fn func(ctx context.Context, portal Portal, item Item)) {
	s.onPublicSubmitted = fn
}

// New constructs a feedback Service with explicit dependencies.
func New(store Store, access AccessChecker, tasks ProjectTaskCreator, clk clock.Clock) (*Service, error) {
	if store == nil {
		return nil, errors.New("feedback store is required")
	}
	if access == nil {
		return nil, errors.New("feedback access checker is required")
	}
	if clk == nil {
		clk = clock.Real()
	}
	return &Service{
		store:  store,
		access: access,
		tasks:  tasks,
		clock:  clk,
	}, nil
}

// ListPortals lists feedback portal configurations for projects in a workspace.
func (s *Service) ListPortals(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID) ([]Portal, error) {
	if workspaceID.IsZero() {
		return nil, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return nil, err
	}
	items, err := s.store.ListPortals(ctx, workspaceID)
	if err != nil {
		return nil, fmt.Errorf("list feedback portals: %w", err)
	}
	return items, nil
}

// UpsertPortal creates or updates a project's opt-in public feedback portal.
func (s *Service) UpsertPortal(ctx context.Context, in UpsertPortalInput) (Portal, error) {
	if in.WorkspaceID.IsZero() {
		return Portal{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if in.ProjectID.IsZero() {
		return Portal{}, apperr.InvalidArgument("INVALID_PROJECT_ID", "Project ID is required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); err != nil {
		return Portal{}, err
	}

	slug := strings.ToLower(strings.TrimSpace(in.Slug))
	if !slugPattern.MatchString(slug) {
		return Portal{}, apperr.InvalidArgument("INVALID_PORTAL_SLUG", "Portal slug must be 3-64 lowercase letters, digits, or hyphens.")
	}
	displayName := strings.TrimSpace(in.DisplayName)
	if !validText(displayName, maxDisplayNameLen) {
		return Portal{}, apperr.InvalidArgument("INVALID_DISPLAY_NAME", "Display name exceeds maximum length.")
	}
	welcome := strings.TrimSpace(in.WelcomeMessage)
	if !validText(welcome, maxWelcomeLen) {
		return Portal{}, apperr.InvalidArgument("INVALID_WELCOME_MESSAGE", "Welcome message exceeds maximum length.")
	}
	color := strings.TrimSpace(in.AccentColor)
	if color == "" {
		color = "#4f46e5"
	}
	if !colorPattern.MatchString(color) {
		return Portal{}, apperr.InvalidArgument("INVALID_ACCENT_COLOR", "Accent color must be a 6-digit hex color.")
	}

	saved, err := s.store.UpsertPortal(ctx, Portal{
		ID:               id.NewFeedbackPortal(),
		WorkspaceID:      in.WorkspaceID,
		ProjectID:        in.ProjectID,
		Slug:             slug,
		Enabled:          in.Enabled,
		DisplayName:      displayName,
		WelcomeMessage:   welcome,
		AccentColor:      color,
		AllowPublicBoard: in.AllowPublicBoard,
	}, in.ActorID)
	if err != nil {
		if errors.Is(err, ErrSlugTaken) {
			return Portal{}, apperr.Conflict("PORTAL_SLUG_TAKEN", "This public feedback slug is already in use.")
		}
		if errors.Is(err, ErrProjectNotFound) {
			return Portal{}, apperr.NotFound("PROJECT_NOT_FOUND", "Project not found.")
		}
		return Portal{}, fmt.Errorf("upsert feedback portal: %w", err)
	}
	return saved, nil
}

// ListItems lists and filters feedback items inside a workspace.
func (s *Service) ListItems(ctx context.Context, actorID id.UserID, filter ListFilter) (ItemPage, error) {
	if filter.WorkspaceID.IsZero() {
		return ItemPage{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, filter.WorkspaceID); err != nil {
		return ItemPage{}, err
	}
	if filter.Status != nil && !validStatus(*filter.Status) {
		return ItemPage{}, apperr.InvalidArgument("INVALID_STATUS", "Unsupported feedback status.")
	}
	if filter.Category != nil && !validCategory(*filter.Category) {
		return ItemPage{}, apperr.InvalidArgument("INVALID_CATEGORY", "Unsupported feedback category.")
	}
	if filter.Source != nil && !validSource(*filter.Source) {
		return ItemPage{}, apperr.InvalidArgument("INVALID_SOURCE", "Unsupported feedback source.")
	}

	if filter.Limit <= 0 {
		filter.Limit = defaultPageLimit
	}
	if filter.Limit > maxPageLimit {
		filter.Limit = maxPageLimit
	}
	if filter.Offset < 0 {
		filter.Offset = 0
	}
	if filter.Offset > maxPageOffset {
		filter.Offset = maxPageOffset
	}
	filter.Query = strings.TrimSpace(filter.Query)

	items, total, err := s.store.ListItems(ctx, filter)
	if err != nil {
		return ItemPage{}, fmt.Errorf("list feedback items: %w", err)
	}
	return ItemPage{Items: items, Total: total, Limit: filter.Limit, Offset: filter.Offset}, nil
}

// GetItem fetches one feedback entry inside a workspace.
func (s *Service) GetItem(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, feedbackID string) (Item, error) {
	if workspaceID.IsZero() {
		return Item{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if !id.ValidFeedback(feedbackID) {
		return Item{}, notFound()
	}
	if err := s.access.CanReadWorkspace(ctx, actorID, workspaceID); err != nil {
		return Item{}, err
	}
	item, err := s.store.GetItem(ctx, workspaceID, feedbackID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Item{}, notFound()
		}
		return Item{}, fmt.Errorf("get feedback item: %w", err)
	}
	return item, nil
}

// CreateItem creates a manual or API feedback record inside a workspace.
func (s *Service) CreateItem(ctx context.Context, in CreateItemInput) (Item, error) {
	if in.WorkspaceID.IsZero() {
		return Item{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if in.ProjectID.IsZero() {
		return Item{}, apperr.InvalidArgument("INVALID_PROJECT_ID", "Project ID is required.")
	}
	if err := s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); err != nil {
		return Item{}, err
	}
	if !validCategory(in.Category) {
		return Item{}, apperr.InvalidArgument("INVALID_CATEGORY", "Unsupported feedback category.")
	}
	source := in.Source
	if source == "" {
		source = SourceManual
	}
	if source != SourceManual && source != SourceOpenAPI {
		return Item{}, apperr.InvalidArgument("INVALID_SOURCE", "Workspace creation only accepts manual or open_api sources.")
	}
	title := strings.TrimSpace(in.Title)
	if title == "" || !validText(title, maxTitleLen) {
		return Item{}, apperr.InvalidArgument("INVALID_TITLE", "Title must be 1-160 valid UTF-8 characters.")
	}
	detail := strings.TrimSpace(in.Detail)
	if !validText(detail, maxDetailLen) {
		return Item{}, apperr.InvalidArgument("INVALID_DETAIL", "Detail exceeds maximum length.")
	}
	reporter := strings.TrimSpace(in.ReporterName)
	contact := strings.TrimSpace(in.ReporterContact)
	appVersion := strings.TrimSpace(in.AppVersion)
	reply := strings.TrimSpace(in.PublicReply)
	notes := strings.TrimSpace(in.InternalNotes)
	if !validText(reporter, maxReporterLen) || !validText(contact, maxContactLen) ||
		!validText(appVersion, maxVersionLen) || !validText(reply, maxReplyLen) || !validText(notes, maxNotesLen) {
		return Item{}, apperr.InvalidArgument("INVALID_FEEDBACK", "One or more feedback fields exceed length limits.")
	}

	code, err := generateTrackingCode(s.clock.Now().UTC().Year())
	if err != nil {
		return Item{}, fmt.Errorf("generate tracking code: %w", err)
	}
	rawToken, err := crypto.RandomToken(32)
	if err != nil {
		return Item{}, fmt.Errorf("generate tracking token: %w", err)
	}

	actor := in.ActorID
	created, err := s.store.CreateItem(ctx, Item{
		ID:              id.NewFeedback(),
		WorkspaceID:     in.WorkspaceID,
		ProjectID:       in.ProjectID,
		TrackingCode:    code,
		Category:        in.Category,
		Source:          source,
		Status:          StatusTriage,
		IsPublic:        in.IsPublic,
		Title:           title,
		Detail:          detail,
		ReporterName:    reporter,
		ReporterContact: contact,
		AppVersion:      appVersion,
		PublicReply:     reply,
		InternalNotes:   notes,
	}, crypto.HashToken(rawToken), &actor)
	if err != nil {
		if errors.Is(err, ErrProjectNotFound) {
			return Item{}, apperr.NotFound("PROJECT_NOT_FOUND", "Project not found.")
		}
		return Item{}, fmt.Errorf("create feedback item: %w", err)
	}
	return created, nil
}

// UpdateItem updates triage status, visibility, replies, notes, release version, or duplicate target.
func (s *Service) UpdateItem(ctx context.Context, in UpdateItemInput) (Item, error) {
	if in.WorkspaceID.IsZero() {
		return Item{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if !id.ValidFeedback(in.FeedbackID) {
		return Item{}, notFound()
	}
	if err := s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); err != nil {
		return Item{}, err
	}

	current, err := s.store.GetItem(ctx, in.WorkspaceID, in.FeedbackID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Item{}, notFound()
		}
		return Item{}, fmt.Errorf("load feedback item: %w", err)
	}

	if in.Category != nil {
		if !validCategory(*in.Category) {
			return Item{}, apperr.InvalidArgument("INVALID_CATEGORY", "Unsupported feedback category.")
		}
		current.Category = *in.Category
	}
	if in.Status != nil {
		if !validStatus(*in.Status) {
			return Item{}, apperr.InvalidArgument("INVALID_STATUS", "Unsupported feedback status.")
		}
		current.Status = *in.Status
	}
	if in.IsPublic != nil {
		current.IsPublic = *in.IsPublic
	}
	if in.PublicReply != nil {
		reply := strings.TrimSpace(*in.PublicReply)
		if !validText(reply, maxReplyLen) {
			return Item{}, apperr.InvalidArgument("INVALID_PUBLIC_REPLY", "Public reply exceeds maximum length.")
		}
		current.PublicReply = reply
	}
	if in.InternalNotes != nil {
		notes := strings.TrimSpace(*in.InternalNotes)
		if !validText(notes, maxNotesLen) {
			return Item{}, apperr.InvalidArgument("INVALID_INTERNAL_NOTES", "Internal notes exceed maximum length.")
		}
		current.InternalNotes = notes
	}
	if in.ShippedVersion != nil {
		ver := strings.TrimSpace(*in.ShippedVersion)
		if !validText(ver, maxVersionLen) {
			return Item{}, apperr.InvalidArgument("INVALID_SHIPPED_VERSION", "Shipped version exceeds maximum length.")
		}
		current.ShippedVersion = ver
	}
	if in.ClearMerge {
		current.MergedIntoID = nil
	} else if in.MergedIntoID != nil {
		targetID := strings.TrimSpace(*in.MergedIntoID)
		if targetID == "" {
			current.MergedIntoID = nil
		} else {
			if targetID == current.ID || !id.ValidFeedback(targetID) {
				return Item{}, apperr.InvalidArgument("INVALID_MERGE_TARGET", "Cannot merge feedback into itself or an invalid target.")
			}
			target, tErr := s.store.GetItem(ctx, in.WorkspaceID, targetID)
			if tErr != nil {
				if errors.Is(tErr, ErrNotFound) {
					return Item{}, apperr.NotFound("MERGE_TARGET_NOT_FOUND", "Target feedback item not found.")
				}
				return Item{}, fmt.Errorf("load merge target: %w", tErr)
			}
			if target.ProjectID != current.ProjectID {
				return Item{}, apperr.InvalidArgument("INVALID_MERGE_TARGET", "Feedback can only be merged within the same project.")
			}
			if target.MergedIntoID != nil {
				return Item{}, apperr.Conflict("INVALID_MERGE_TARGET", "Merge target is itself a duplicate; merge into the canonical item instead.")
			}
			current.MergedIntoID = &target.ID
			current.Status = StatusDuplicate
		}
	}

	updated, err := s.store.UpdateItem(ctx, current, in.ActorID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Item{}, notFound()
		}
		return Item{}, fmt.Errorf("update feedback item: %w", err)
	}
	return updated, nil
}

// ConvertToTask creates a real project work item and links it to the feedback entry.
func (s *Service) ConvertToTask(ctx context.Context, in ConvertTaskInput) (Item, error) {
	if in.WorkspaceID.IsZero() {
		return Item{}, apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if !id.ValidFeedback(in.FeedbackID) {
		return Item{}, notFound()
	}
	if err := s.access.CanWriteWorkspace(ctx, in.ActorID, in.WorkspaceID); err != nil {
		return Item{}, err
	}
	if s.tasks == nil {
		return Item{}, apperr.Unavailable("PROJECTS_UNAVAILABLE", "Project task creation is unavailable.", nil)
	}

	item, err := s.store.GetItem(ctx, in.WorkspaceID, in.FeedbackID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Item{}, notFound()
		}
		return Item{}, fmt.Errorf("load feedback for conversion: %w", err)
	}
	if item.LinkedWorkItemID != nil {
		return item, nil
	}

	taskTitle := fmt.Sprintf("[反馈 %s] %s", item.TrackingCode, item.Title)
	if utf8.RuneCountInString(taskTitle) > 190 {
		taskTitle = string([]rune(taskTitle)[:190])
	}
	var desc strings.Builder
	desc.WriteString(item.Detail)
	if item.AppVersion != "" {
		desc.WriteString("\n\n反馈版本: " + item.AppVersion)
	}
	if item.ReporterName != "" {
		desc.WriteString("\n反馈来源: " + item.ReporterName)
	}

	workItemID, err := s.tasks.CreateProjectTask(ctx, in.WorkspaceID, item.ProjectID, in.ActorID, taskTitle, strings.TrimSpace(desc.String()), in.Priority)
	if err != nil {
		return Item{}, err
	}

	nextStatus := item.Status
	if nextStatus == StatusTriage || nextStatus == StatusPlanned {
		nextStatus = StatusInProgress
	}
	nextReply := item.PublicReply
	if nextReply == "" {
		nextReply = "已确认并转入开发计划，新版本发布后将在此页同步更新进度。"
	}
	updated, err := s.store.LinkWorkItem(ctx, in.WorkspaceID, item.ID, workItemID, nextStatus, nextReply, in.ActorID)
	if err != nil {
		return Item{}, fmt.Errorf("link feedback work item: %w", err)
	}
	return updated, nil
}

// DeleteItem removes a feedback record within a workspace.
func (s *Service) DeleteItem(ctx context.Context, actorID id.UserID, workspaceID id.WorkspaceID, feedbackID string) error {
	if workspaceID.IsZero() {
		return apperr.InvalidArgument("INVALID_WORKSPACE_ID", "Workspace ID is required.")
	}
	if !id.ValidFeedback(feedbackID) {
		return notFound()
	}
	if err := s.access.CanWriteWorkspace(ctx, actorID, workspaceID); err != nil {
		return err
	}
	if err := s.store.DeleteItem(ctx, workspaceID, feedbackID, actorID); err != nil {
		if errors.Is(err, ErrNotFound) {
			return notFound()
		}
		return fmt.Errorf("delete feedback item: %w", err)
	}
	return nil
}

// GetPublicPortal loads an enabled project's public feedback portal and published items.
func (s *Service) GetPublicPortal(ctx context.Context, slug string) (PublicPortal, error) {
	portal, err := s.enabledPortal(ctx, slug)
	if err != nil {
		return PublicPortal{}, err
	}
	items := []PublicItem{}
	if portal.AllowPublicBoard {
		items, err = s.store.ListPublicItems(ctx, portal.WorkspaceID, portal.ProjectID, maxPublicItems)
		if err != nil {
			return PublicPortal{}, fmt.Errorf("list public feedback items: %w", err)
		}
	}
	name := portal.DisplayName
	if name == "" {
		name = portal.ProjectName
	}
	return PublicPortal{
		Slug:             portal.Slug,
		DisplayName:      name,
		WelcomeMessage:   portal.WelcomeMessage,
		AccentColor:      portal.AccentColor,
		AllowPublicBoard: portal.AllowPublicBoard,
		Items:            items,
	}, nil
}

// SubmitPublic records an anonymous feedback report as private by default and returns its one-time tracking token.
func (s *Service) SubmitPublic(ctx context.Context, in SubmitPublicInput) (SubmitPublicResult, error) {
	portal, err := s.enabledPortal(ctx, in.PortalSlug)
	if err != nil {
		return SubmitPublicResult{}, err
	}
	if !validCategory(in.Category) {
		return SubmitPublicResult{}, apperr.InvalidArgument("INVALID_CATEGORY", "Unsupported feedback category.")
	}
	title := strings.TrimSpace(in.Title)
	if title == "" || !validText(title, maxTitleLen) {
		return SubmitPublicResult{}, apperr.InvalidArgument("INVALID_TITLE", "Title must be 1-160 valid UTF-8 characters.")
	}
	detail := strings.TrimSpace(in.Detail)
	if detail == "" || !validText(detail, maxDetailLen) {
		return SubmitPublicResult{}, apperr.InvalidArgument("INVALID_DETAIL", "Please describe the feedback in 1-10000 characters.")
	}
	reporter := strings.TrimSpace(in.ReporterName)
	contact := strings.TrimSpace(in.ReporterContact)
	appVersion := strings.TrimSpace(in.AppVersion)
	if !validText(reporter, maxReporterLen) || !validText(contact, maxContactLen) || !validText(appVersion, maxVersionLen) {
		return SubmitPublicResult{}, apperr.InvalidArgument("INVALID_FEEDBACK", "One or more feedback fields exceed length limits.")
	}

	code, err := generateTrackingCode(s.clock.Now().UTC().Year())
	if err != nil {
		return SubmitPublicResult{}, fmt.Errorf("generate tracking code: %w", err)
	}
	rawToken, err := crypto.RandomToken(32)
	if err != nil {
		return SubmitPublicResult{}, fmt.Errorf("generate tracking token: %w", err)
	}

	// Anonymous submissions stay private until explicitly promoted by a maintainer.
	created, err := s.store.CreateItem(ctx, Item{
		ID:              id.NewFeedback(),
		WorkspaceID:     portal.WorkspaceID,
		ProjectID:       portal.ProjectID,
		TrackingCode:    code,
		Category:        in.Category,
		Source:          SourcePublicPortal,
		Status:          StatusTriage,
		IsPublic:        false,
		Title:           title,
		Detail:          detail,
		ReporterName:    reporter,
		ReporterContact: contact,
		AppVersion:      appVersion,
	}, crypto.HashToken(rawToken), nil)
	if err != nil {
		return SubmitPublicResult{}, fmt.Errorf("submit public feedback: %w", err)
	}
	if s.onPublicSubmitted != nil {
		s.onPublicSubmitted(ctx, portal, created)
	}
	return SubmitPublicResult{
		Item:          toTrackedItem(created, nil),
		TrackingToken: rawToken,
	}, nil
}

// TrackPublic looks up a submitter's own report by its secret tracking token.
func (s *Service) TrackPublic(ctx context.Context, slug, rawToken string) (TrackedItem, error) {
	portal, err := s.enabledPortal(ctx, slug)
	if err != nil {
		return TrackedItem{}, err
	}
	token := strings.TrimSpace(rawToken)
	if len(token) < 16 || len(token) > 256 {
		return TrackedItem{}, notFound()
	}
	item, merged, err := s.store.GetItemByTokenHash(ctx, portal.WorkspaceID, portal.ProjectID, crypto.HashToken(token))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return TrackedItem{}, notFound()
		}
		return TrackedItem{}, fmt.Errorf("track public feedback: %w", err)
	}
	return toTrackedItem(item, merged), nil
}

// UpvotePublic toggles an anonymous visitor's upvote on a published public feedback item.
func (s *Service) UpvotePublic(ctx context.Context, slug, feedbackID, voterKey string) (UpvoteResult, error) {
	portal, err := s.enabledPortal(ctx, slug)
	if err != nil {
		return UpvoteResult{}, err
	}
	if !portal.AllowPublicBoard || !id.ValidFeedback(feedbackID) {
		return UpvoteResult{}, notFound()
	}
	voterHash := crypto.HashToken(portal.ID + ":" + strings.TrimSpace(voterKey))
	res, err := s.store.ToggleUpvote(ctx, portal.WorkspaceID, portal.ProjectID, feedbackID, voterHash)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return UpvoteResult{}, notFound()
		}
		return UpvoteResult{}, fmt.Errorf("upvote public feedback: %w", err)
	}
	return res, nil
}

func (s *Service) enabledPortal(ctx context.Context, slug string) (Portal, error) {
	clean := strings.ToLower(strings.TrimSpace(slug))
	if !slugPattern.MatchString(clean) {
		return Portal{}, portalNotFound()
	}
	portal, err := s.store.PortalBySlug(ctx, clean)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Portal{}, portalNotFound()
		}
		return Portal{}, fmt.Errorf("lookup public feedback portal: %w", err)
	}
	if !portal.Enabled {
		return Portal{}, portalNotFound()
	}
	return portal, nil
}

func toTrackedItem(own Item, merged *Item) TrackedItem {
	out := TrackedItem{
		TrackingCode:   own.TrackingCode,
		Category:       own.Category,
		Status:         own.Status,
		Title:          own.Title,
		Detail:         own.Detail,
		AppVersion:     own.AppVersion,
		PublicReply:    own.PublicReply,
		ShippedVersion: own.ShippedVersion,
		CreatedAt:      own.CreatedAt,
		UpdatedAt:      own.UpdatedAt,
	}
	// Follow merged canonical status/reply/version without revealing the other submitter's content.
	if merged != nil {
		out.Merged = true
		out.Status = merged.Status
		if merged.PublicReply != "" {
			out.PublicReply = merged.PublicReply
		}
		if merged.ShippedVersion != "" {
			out.ShippedVersion = merged.ShippedVersion
		}
		if merged.UpdatedAt.After(out.UpdatedAt) {
			out.UpdatedAt = merged.UpdatedAt
		}
	}
	return out
}

func generateTrackingCode(year int) (string, error) {
	var raw [3]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return fmt.Sprintf("FBK-%04d-%s", year, strings.ToUpper(hex.EncodeToString(raw[:]))), nil
}

func validText(s string, maxRunes int) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0) && utf8.RuneCountInString(s) <= maxRunes
}

func validCategory(c Category) bool {
	switch c {
	case CategoryBug, CategoryFeature, CategoryUX, CategoryOther:
		return true
	default:
		return false
	}
}

func validSource(src Source) bool {
	switch src {
	case SourcePublicPortal, SourceManual, SourceOpenAPI:
		return true
	default:
		return false
	}
}

func validStatus(st Status) bool {
	switch st {
	case StatusTriage, StatusPlanned, StatusInProgress, StatusShipped, StatusClosed, StatusDuplicate:
		return true
	default:
		return false
	}
}

func notFound() error {
	return apperr.NotFound("FEEDBACK_NOT_FOUND", "Feedback item not found.")
}

func portalNotFound() error {
	return apperr.NotFound("FEEDBACK_PORTAL_NOT_FOUND", "Feedback portal not found.")
}
