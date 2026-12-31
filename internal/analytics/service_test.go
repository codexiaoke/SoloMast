package analytics

import (
	"testing"
	"time"
)

func TestTelemetrySanitizationAndPrivacy(t *testing.T) {
	t.Parallel()

	h1 := hashIdentifier("wks_1", "prj_1", "device-abc")
	h2 := hashIdentifier("wks_1", "prj_1", "device-abc")
	hOtherProj := hashIdentifier("wks_1", "prj_2", "device-abc")
	if h1 == "" || h1 != h2 {
		t.Fatalf("expected deterministic non-empty hash, got %q vs %q", h1, h2)
	}
	if h1 == hOtherProj {
		t.Fatalf("expected cross-project salted hashes to differ")
	}

	if got := sanitizePath("/settings/profile?token=secret#frag"); got != "/settings/profile" {
		t.Fatalf("sanitizePath = %q, want /settings/profile", got)
	}

	props := scrubProps(map[string]any{
		"plan":       "pro",
		"api_key":    "sk-123456789012",
		"user_email": "alice@example.com",
		"count":      3,
	})
	if props["plan"] != "pro" || props["count"] != 3 {
		t.Fatalf("unexpected non-sensitive props: %#v", props)
	}
	if props["api_key"] != "[REDACTED]" || props["user_email"] != "[REDACTED]" {
		t.Fatalf("expected sensitive keys redacted, got %#v", props)
	}

	origins, err := normalizeOrigins([]string{"https://App.Example.com/path", "http://localhost:3000"})
	if err != nil {
		t.Fatalf("normalizeOrigins err = %v", err)
	}
	if !originAllowed("https://app.example.com/dashboard", origins) {
		t.Fatalf("expected normalized origin to match")
	}
	if originAllowed("https://evil.example.com", origins) {
		t.Fatalf("expected disallowed origin to be rejected")
	}

	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	series := fillDailySeries([]DailyPoint{{Day: "2026-12-31", ActiveUsers: 5, Events: 12}}, now, 3)
	if len(series) != 3 || series[0].Day != "2026-12-29" || series[2].ActiveUsers != 5 {
		t.Fatalf("unexpected daily series: %#v", series)
	}
}
