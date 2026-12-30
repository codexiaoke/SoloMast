package delivery

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
)

// MirrorDirection identifies which repository may be changed.
type MirrorDirection string

const (
	// MirrorPull updates the hosted copy.
	MirrorPull MirrorDirection = "pull"
	// MirrorPush updates the external copy.
	MirrorPush MirrorDirection = "push"
)

// MirrorRefAction describes the difference before any operator approval.
type MirrorRefAction string

const (
	// MirrorNoop records agreement, including a ref absent from both sides.
	MirrorNoop MirrorRefAction = "noop"
	// MirrorCreate requires the target name to remain absent.
	MirrorCreate MirrorRefAction = "create"
	// MirrorFastForward preserves the entire previous branch history.
	MirrorFastForward MirrorRefAction = "fast_forward"
	// MirrorDelete requires confirmation of the exact object being removed.
	MirrorDelete MirrorRefAction = "delete"
	// MirrorDiverged protects an independent or previously unknown target.
	MirrorDiverged MirrorRefAction = "diverged"
	// MirrorNonFastForward would discard branch history.
	MirrorNonFastForward MirrorRefAction = "non_fast_forward"
	// MirrorTagChanged compares tag objects, even when their commits agree.
	MirrorTagChanged MirrorRefAction = "tag_changed"
)

// MirrorRefPlan pins both endpoints and the last confirmed common value.
type MirrorRefPlan struct {
	Name, LastBaselineOID, SourceOID, TargetOID string
	Action                                      MirrorRefAction
	BlockedReason                               string
	ApprovedForce                               bool
}

// MirrorForceAction binds a single-use approval to the complete reviewed operation.
type MirrorForceAction struct {
	Ref       string          `json:"ref"`
	Action    MirrorRefAction `json:"action"`
	SourceOID string          `json:"sourceOid"`
	TargetOID string          `json:"targetOid"`
}

// ForceAction excludes mutable reporting fields from the approval identity.
func (p MirrorRefPlan) ForceAction() MirrorForceAction {
	return MirrorForceAction{Ref: p.Name, Action: p.Action, SourceOID: p.SourceOID, TargetOID: p.TargetOID}
}

// MirrorSyncPlan separates agreements and safe updates from changes requiring approval.
type MirrorSyncPlan struct {
	Direction                   MirrorDirection
	Locator                     RemoteLocator
	SafeChanges, BlockedChanges []MirrorRefPlan
	HasBlockers                 bool
	MissingLFS                  []LFSPointerRef
}

// MirrorSyncResult advances the baseline only for confirmed agreements and writes.
type MirrorSyncResult struct {
	Applied, Blocked []MirrorRefPlan
	NewBaseline      map[string]string
	Partial          bool
	MissingLFS       []LFSPointerRef
}

// ReportDigest identifies all reviewed actions, independent of the persisted JSON key order.
func (r MirrorSyncResult) ReportDigest() string {
	actions := make([]MirrorForceAction, len(r.Blocked))
	for i, ref := range r.Blocked {
		actions[i] = ref.ForceAction()
	}
	slices.SortFunc(actions, func(a, b MirrorForceAction) int { return strings.Compare(a.Ref, b.Ref) })
	data, _ := json.Marshal(actions)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// MirrorScope selects all branches and tags when both lists are empty.
// Otherwise only explicitly matched refs are eligible, as with ImportSelection.
type MirrorScope struct {
	AllowedBranches, AllowedTags []string
}

// Matches accepts full ref names. A trailing slash selects a subtree.
func (s MirrorScope) Matches(name string) bool {
	var patterns []string
	var prefix string
	switch {
	case strings.HasPrefix(name, "refs/heads/"):
		prefix, patterns = "refs/heads/", s.AllowedBranches
	case strings.HasPrefix(name, "refs/tags/"):
		prefix, patterns = "refs/tags/", s.AllowedTags
	default:
		return false
	}
	short := strings.TrimPrefix(name, prefix)
	if short == "" {
		return false
	}
	if len(s.AllowedBranches) == 0 && len(s.AllowedTags) == 0 {
		return true
	}
	for _, pattern := range patterns {
		pattern = strings.TrimPrefix(pattern, prefix)
		if strings.HasSuffix(pattern, "/") {
			pattern += "**"
		}
		if MatchBranchPattern(pattern, "refs/heads/"+short) {
			return true
		}
	}
	return false
}

// PlanMirrorSync compares immutable snapshots in ref name order. Ancestry alone
// cannot authorize advancing a target that changed since the last success.
func PlanMirrorSync(direction MirrorDirection, scope MirrorScope, baseline map[string]string, sourceRefs, targetRefs []Ref,
	isAncestor func(oldOID, newOID string) (bool, error)) (MirrorSyncPlan, error) {
	var plan MirrorSyncPlan
	if direction != MirrorPull && direction != MirrorPush {
		return plan, errors.New("invalid mirror direction")
	}
	refs := make(map[string]MirrorRefPlan)
	for name := range baseline {
		if scope.Matches(name) {
			refs[name] = MirrorRefPlan{}
		}
	}
	for side, snapshot := range [][]Ref{sourceRefs, targetRefs} {
		for _, ref := range snapshot {
			if !scope.Matches(ref.Name) {
				continue
			}
			change := refs[ref.Name]
			if ref.OID == "" || side == 0 && change.SourceOID != "" || side == 1 && change.TargetOID != "" {
				return plan, errors.New("empty or duplicate mirror ref")
			}
			if side == 0 {
				change.SourceOID = ref.OID
			} else {
				change.TargetOID = ref.OID
			}
			refs[ref.Name] = change
		}
	}
	plan.Direction = direction
	for _, name := range slices.Sorted(maps.Keys(refs)) {
		ref := refs[name]
		ref.Name, ref.LastBaselineOID = name, baseline[name]
		switch {
		case ref.SourceOID == ref.TargetOID:
			ref.Action = MirrorNoop
		case ref.TargetOID == "":
			ref.Action = MirrorCreate
		case ref.TargetOID != ref.LastBaselineOID:
			ref.Action, ref.BlockedReason = MirrorDiverged, "target differs from the last confirmed baseline"
		case ref.SourceOID == "":
			ref.Action, ref.BlockedReason = MirrorDelete, "source ref was deleted"
		case strings.HasPrefix(name, "refs/tags/"):
			ref.Action, ref.BlockedReason = MirrorTagChanged, "source tag object changed"
		default:
			if isAncestor == nil {
				return MirrorSyncPlan{}, errors.New("mirror ancestry check required")
			}
			ok, err := isAncestor(ref.TargetOID, ref.SourceOID)
			if err != nil {
				return MirrorSyncPlan{}, err
			}
			if ok {
				ref.Action = MirrorFastForward
			} else {
				ref.Action, ref.BlockedReason = MirrorNonFastForward, "source rewrote branch history"
			}
		}
		if ref.BlockedReason == "" {
			plan.SafeChanges = append(plan.SafeChanges, ref)
		} else {
			plan.BlockedChanges = append(plan.BlockedChanges, ref)
		}
	}
	plan.HasBlockers = len(plan.BlockedChanges) > 0
	return plan, nil
}
