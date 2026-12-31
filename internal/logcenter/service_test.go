package logcenter

import (
	"strings"
	"testing"
)

func TestLogScrubbing(t *testing.T) {
	t.Parallel()

	msg, redacted := scrubMessage("connect failed postgres://admin:SuperSecret99@db.local:5432/app Bearer eyJhbGciOiJIUzI1NiJ9", 4000)
	if !redacted {
		t.Fatalf("expected message to be marked redacted")
	}
	if strings.Contains(msg, "SuperSecret99") || strings.Contains(msg, "eyJhbGciOiJIUzI1NiJ9") {
		t.Fatalf("secret leaked in scrubbed message: %q", msg)
	}

	attrs, attrRedacted := scrubAttrs(map[string]any{
		"request_id": "req_123",
		"api_key":    "sk-test1234567890",
		"nested": map[string]any{
			"password": "hunter2",
			"region":   "ap-shanghai",
		},
	})
	if !attrRedacted {
		t.Fatalf("expected attrs to be marked redacted")
	}
	if attrs["api_key"] != "[REDACTED]" || attrs["request_id"] != "req_123" {
		t.Fatalf("unexpected attrs: %#v", attrs)
	}
	nested, ok := attrs["nested"].(map[string]any)
	if !ok || nested["password"] != "[REDACTED]" || nested["region"] != "ap-shanghai" {
		t.Fatalf("unexpected nested attrs: %#v", attrs["nested"])
	}
}
