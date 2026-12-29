// Package redact provides unified sensitive-field redaction for structured slog
// attributes so credentials, tokens, and access codes never leak into logs.
package redact

import (
	"log/slog"
	"strings"
)

const redactedValue = "[REDACTED]"

var sensitiveSubstrings = []string{
	"password",
	"passwd",
	"secret",
	"token",
	"authorization",
	"cookie",
	"api_key",
	"apikey",
	"access_code",
	"private_key",
	"dsn",
	"database_url",
}

// ReplaceAttr is a slog.HandlerOptions.ReplaceAttr function that masks any
// attribute whose key indicates a credential or secret material.
func ReplaceAttr(_ []string, a slog.Attr) slog.Attr {
	if IsSensitiveKey(a.Key) {
		return slog.String(a.Key, redactedValue)
	}
	return a
}

// IsSensitiveKey reports whether key should be redacted in logs and audit details.
func IsSensitiveKey(key string) bool {
	lower := strings.ToLower(strings.TrimSpace(key))
	for _, sub := range sensitiveSubstrings {
		if strings.Contains(lower, sub) {
			return true
		}
	}
	return false
}
