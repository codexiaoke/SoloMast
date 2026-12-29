package id_test

import (
	"strings"
	"testing"

	"solomast/internal/platform/id"
)

func TestTypeIDRoundTripAndValidation(t *testing.T) {
	t.Parallel()

	prj := id.NewProject()
	if !strings.HasPrefix(prj.String(), "prj_") {
		t.Fatalf("expected prj_ prefix, got %q", prj)
	}
	parsed, err := id.ParseProject(prj.String())
	if err != nil {
		t.Fatalf("ParseProject(%q) unexpected error: %v", prj, err)
	}
	if parsed != prj {
		t.Fatalf("got %q, want %q", parsed, prj)
	}

	// Cross-entity ID mix-ups must be rejected at the boundary.
	if _, err := id.ParseWorkspace(prj.String()); err == nil {
		t.Fatalf("ParseWorkspace accepted a project ID %q", prj)
	}

	invalidCases := []struct {
		name string
		raw  string
	}{
		{name: "empty", raw: ""},
		{name: "missing_underscore", raw: "prj01h42ve5p67asdfghjklqwerty"},
		{name: "too_short", raw: "prj_01h42"},
		{name: "uppercase_rejected", raw: "prj_01H42VE5P67ASDFGHJKLQWERTY"},
		{name: "overflow_first_char", raw: "prj_81h42ve5p67asdfghjklqwerty"},
		{name: "invalid_alphabet_l", raw: "prj_01h42ve5p67asdfghjklqwerty"},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := id.ParseProject(tc.raw); err == nil {
				t.Fatalf("ParseProject(%q) succeeded, expected error", tc.raw)
			}
		})
	}
}
