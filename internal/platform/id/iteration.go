package id

// IterationID identifies a project iteration across all its revisions.
type IterationID string

// NewIteration generates an iteration identifier.
func NewIteration() IterationID { return IterationID(mustGenerate("itr")) }

// ParseIteration rejects unrelated identifiers before project lookup.
func ParseIteration(raw string) (IterationID, error) {
	if err := validate(raw, "itr"); err != nil {
		return "", err
	}
	return IterationID(raw), nil
}

// MilestoneID identifies one timeline checkpoint.
type MilestoneID string

// NewMilestone generates a milestone identifier.
func NewMilestone() MilestoneID { return MilestoneID(mustGenerate("mls")) }

// ParseMilestone validates a milestone identifier.
func ParseMilestone(raw string) (MilestoneID, error) {
	if err := validate(raw, "mls"); err != nil {
		return "", err
	}
	return MilestoneID(raw), nil
}
