package redact_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"

	"solomast/internal/platform/redact"
)

func TestReplaceAttrRedactsSecrets(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{
		ReplaceAttr: redact.ReplaceAttr,
	}))

	logger.Info("auth attempt",
		"workspace_id", "wks_01h42ve5p67asdfghjkmnpqrst",
		"password", "super-secret-pass",
		"api_key", "sk-live-12345",
		"access_code", "998877",
	)

	var entry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &entry); err != nil {
		t.Fatalf("unmarshal log json: %v", err)
	}

	if got := entry["workspace_id"]; got != "wks_01h42ve5p67asdfghjkmnpqrst" {
		t.Fatalf("workspace_id unexpectedly changed: %v", got)
	}
	for _, key := range []string{"password", "api_key", "access_code"} {
		if got := entry[key]; got != "[REDACTED]" {
			t.Fatalf("key %q was not redacted: got %v", key, got)
		}
	}
}
