package projects

import (
	"errors"
	"maps"
	"regexp"
	"strings"
	"unicode"

	"solomast/internal/platform/apperr"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/id"
)

const (
	defaultPageLimit  = 20
	maxPageLimit      = 100
	maxPageOffset     = 1_000_000
	maxTitleLen       = 200
	maxProjectNameLen = 120
	maxSummaryLen     = 10_000
	maxCategoryLen    = 64
	maxTagCount       = 20
	maxTagLen         = 40
	maxSlugLen        = 80
	maxRepoURLLen     = 512
)

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// Service orchestrates idea pool management, idempotent project conversion, and project CRUD.
type Service struct {
	store         Store
	access        AccessChecker
	projectAccess ProjectVisibilityChecker
	clock         clock.Clock
}

// SetProjectVisibilityChecker enables project-level visibility and RBAC filtering.
func (s *Service) SetProjectVisibilityChecker(checker ProjectVisibilityChecker) {
	s.projectAccess = checker
}

// New constructs a projects Service with explicit dependencies.
func New(store Store, access AccessChecker, clk clock.Clock) (*Service, error) {
	if store == nil {
		return nil, errors.New("projects store is required")
	}
	if access == nil {
		return nil, errors.New("projects access checker is required")
	}
	if clk == nil {
		clk = clock.Real()
	}
	return &Service{
		store:  store,
		access: access,
		clock:  clk,
	}, nil
}

func normalizePagination(limit, offset int) (int, int) {
	if limit <= 0 {
		limit = defaultPageLimit
	}
	if limit > maxPageLimit {
		limit = maxPageLimit
	}
	if offset < 0 {
		offset = 0
	}
	if offset > maxPageOffset {
		offset = maxPageOffset
	}
	return limit, offset
}

func normalizeTags(raw []string) ([]string, error) {
	if len(raw) > maxTagCount {
		return nil, apperr.InvalidArgument("INVALID_TAGS", "At most 20 tags are allowed per idea.")
	}
	if len(raw) == 0 {
		return []string{}, nil
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		tag := strings.TrimSpace(item)
		if tag == "" {
			continue
		}
		if len(tag) > maxTagLen {
			return nil, apperr.InvalidArgument("INVALID_TAGS", "Each tag must be at most 40 characters.")
		}
		key := strings.ToLower(tag)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, tag)
	}
	return out, nil
}

func isValidIdeaStatus(s IdeaStatus) bool {
	switch s {
	case IdeaStatusActive, IdeaStatusShelved, IdeaStatusArchived, IdeaStatusConverted:
		return true
	default:
		return false
	}
}

func isMutableIdeaStatus(s IdeaStatus) bool {
	switch s {
	case IdeaStatusActive, IdeaStatusShelved, IdeaStatusArchived:
		return true
	case IdeaStatusConverted:
		return false
	default:
		return false
	}
}

func isValidProjectStage(s ProjectStage) bool {
	switch s {
	case StageDiscovery, StagePlanning, StageBuilding, StageTesting, StageLaunched, StagePaused, StageArchived:
		return true
	default:
		return false
	}
}

func isValidProjectVisibility(v ProjectVisibility) bool {
	switch v {
	case VisibilityPrivate, VisibilityTeam, VisibilityMembers:
		return true
	default:
		return false
	}
}

func resolveSlug(explicit, name string, fallbackID id.ProjectID) (string, bool, error) {
	trimmed := strings.ToLower(strings.TrimSpace(explicit))
	if trimmed != "" {
		if len(trimmed) > maxSlugLen || !slugPattern.MatchString(trimmed) {
			return "", true, apperr.InvalidArgument("INVALID_PROJECT_SLUG", "Project slug must be 1-80 lowercase alphanumeric characters separated by hyphens.")
		}
		return trimmed, true, nil
	}

	generated := slugify(name)
	if generated == "" {
		generated = "project-" + shortIDSuffix(fallbackID.String())
	}
	return generated, false, nil
}

func appendSlugSuffix(base string, fallbackID id.ProjectID) string {
	suffix := "-" + shortIDSuffix(fallbackID.String())
	maxBase := maxSlugLen - len(suffix)
	if len(base) > maxBase {
		base = strings.TrimRight(base[:maxBase], "-")
	}
	if base == "" {
		return "project" + suffix
	}
	return base + suffix
}

func slugify(raw string) string {
	var b strings.Builder
	prevHyphen := false
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			prevHyphen = false
			if b.Len() >= 60 {
				break
			}
			continue
		}
		if unicode.IsSpace(r) || r == '-' || r == '_' || r == '/' || r == '.' {
			if b.Len() > 0 && !prevHyphen {
				b.WriteByte('-')
				prevHyphen = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

func shortIDSuffix(raw string) string {
	const suffixLen = 8
	if len(raw) <= suffixLen {
		return strings.ToLower(raw)
	}
	return strings.ToLower(raw[len(raw)-suffixLen:])
}

func cloneMetadata(in map[string]any) map[string]any {
	if len(in) == 0 {
		return map[string]any{}
	}
	out := make(map[string]any, len(in))
	maps.Copy(out, in)
	return out
}
