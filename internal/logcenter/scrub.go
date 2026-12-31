package logcenter

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	maxRawScrubBytes  = 16 << 10
	maxMessageRunes   = 4000
	maxAttrEntries    = 32
	maxAttrValueRunes = 512
)

var (
	sensitiveKeyFragments = []string{
		"password", "passwd", "secret", "token", "apikey", "api_key",
		"authorization", "cookie", "set-cookie", "private_key", "privatekey",
		"access_key", "session", "credential", "dsn", "jwt", "bearer",
	}

	secretPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)(bearer\s+)[a-z0-9\-._~+/]+=*`),
		regexp.MustCompile(`(?i)((?:postgres|postgresql|mysql|redis|mongodb|amqp)://[^:\s/]+:)[^@\s]+(@)`),
		regexp.MustCompile(`\b(sk-[a-zA-Z0-9]{12,}|ghp_[a-zA-Z0-9]{20,}|sm_(?:log|err|ana|agt)_[a-zA-Z0-9_\-]{12,})\b`),
		regexp.MustCompile(`(?i)((?:password|passwd|secret|token|api_key|apikey)\s*[=:]\s*)([^\s,;'"&]+)`),
	}
)

// scrubMessage removes credentials and enforces UTF-8 safety, returning whether redaction occurred.
func scrubMessage(raw string, maxRunes int) (string, bool) {
	if len(raw) > maxRawScrubBytes {
		raw = raw[:maxRawScrubBytes]
	}
	clean := strings.ReplaceAll(raw, "\x00", "")
	if !utf8.ValidString(clean) {
		clean = strings.ToValidUTF8(clean, "")
	}
	redacted := false
	for i, pat := range secretPatterns {
		var next string
		switch i {
		case 0:
			next = pat.ReplaceAllString(clean, "${1}[REDACTED]")
		case 1:
			next = pat.ReplaceAllString(clean, "${1}[REDACTED]${2}")
		case 2:
			next = pat.ReplaceAllString(clean, "[REDACTED]")
		case 3:
			next = pat.ReplaceAllString(clean, "${1}[REDACTED]")
		}
		if next != clean {
			redacted = true
			clean = next
		}
	}
	if maxRunes > 0 && utf8.RuneCountInString(clean) > maxRunes {
		clean = string([]rune(clean)[:maxRunes])
	}
	return strings.TrimSpace(clean), redacted
}

func scrubAttrs(in map[string]any) (map[string]any, bool) {
	out := make(map[string]any)
	redacted := false
	for k, v := range in {
		if len(out) >= maxAttrEntries {
			break
		}
		key := strings.TrimSpace(k)
		if key == "" || len(key) > 64 {
			continue
		}
		if isSensitiveKey(key) {
			out[key] = "[REDACTED]"
			redacted = true
			continue
		}
		sv, r := scrubAttrVal(v, 0)
		if r {
			redacted = true
		}
		out[key] = sv
	}
	return out, redacted
}

func scrubAttrVal(v any, depth int) (any, bool) {
	if depth > 3 {
		return "[TRUNCATED]", false
	}
	switch val := v.(type) {
	case string:
		return scrubMessage(val, maxAttrValueRunes)
	case map[string]any:
		nested := make(map[string]any)
		redacted := false
		for nk, nv := range val {
			if len(nested) >= 16 {
				break
			}
			if isSensitiveKey(nk) {
				nested[nk] = "[REDACTED]"
				redacted = true
			} else {
				sv, r := scrubAttrVal(nv, depth+1)
				if r {
					redacted = true
				}
				nested[nk] = sv
			}
		}
		return nested, redacted
	case []any:
		limit := min(len(val), 16)
		arr := make([]any, 0, limit)
		redacted := false
		for i := range limit {
			sv, r := scrubAttrVal(val[i], depth+1)
			if r {
				redacted = true
			}
			arr = append(arr, sv)
		}
		return arr, redacted
	case bool, float64, int, int64:
		return val, false
	default:
		return nil, false
	}
}

func isSensitiveKey(key string) bool {
	lower := strings.ToLower(key)
	for _, frag := range sensitiveKeyFragments {
		if strings.Contains(lower, frag) {
			return true
		}
	}
	return false
}
