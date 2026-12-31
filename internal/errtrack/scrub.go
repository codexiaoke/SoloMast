package errtrack

import (
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	maxRawScrubBytes   = 48 << 10
	maxStackTraceBytes = 32 << 10
	maxMessageRunes    = 2000
	maxTagEntries      = 24
	maxContextEntries  = 32
)

var (
	sensitiveKeyFragments = []string{
		"password", "passwd", "secret", "token", "apikey", "api_key",
		"authorization", "cookie", "set-cookie", "private_key", "privatekey",
		"access_key", "session", "credential", "dsn", "jwt", "bearer",
	}

	secretValuePatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)(bearer\s+)[a-z0-9\-._~+/]+=*`),
		regexp.MustCompile(`(?i)((?:postgres|postgresql|mysql|redis|mongodb|amqp)://[^:\s/]+:)[^@\s]+(@)`),
		regexp.MustCompile(`\b(sk-[a-zA-Z0-9]{12,}|ghp_[a-zA-Z0-9]{20,}|sm_err_[a-zA-Z0-9_\-]{12,})\b`),
		regexp.MustCompile(`(?i)((?:password|passwd|secret|token|api_key|apikey)\s*[=:]\s*)([^\s,;'"&]+)`),
	}

	// Normalization patterns strip variable IDs/addresses so identical bugs group reliably.
	hexAddrPattern = regexp.MustCompile(`\b0x[0-9a-fA-F]+\b`)
	uuidPattern    = regexp.MustCompile(`\b[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}\b`)
	longNumPattern = regexp.MustCompile(`\b\d{4,}\b`)
)

// scrubText removes common credential/secret patterns and enforces UTF-8 safety and length limits.
// Input is byte-capped before regex scanning so malicious payloads cannot amplify CPU usage.
func scrubText(raw string, maxRunes int) string {
	if len(raw) > maxRawScrubBytes {
		raw = raw[:maxRawScrubBytes]
	}
	clean := strings.ReplaceAll(raw, "\x00", "")
	if !utf8.ValidString(clean) {
		clean = strings.ToValidUTF8(clean, "")
	}
	for i, pat := range secretValuePatterns {
		switch i {
		case 0:
			clean = pat.ReplaceAllString(clean, "${1}[REDACTED]")
		case 1:
			clean = pat.ReplaceAllString(clean, "${1}[REDACTED]${2}")
		case 2:
			clean = pat.ReplaceAllString(clean, "[REDACTED]")
		case 3:
			clean = pat.ReplaceAllString(clean, "${1}[REDACTED]")
		}
	}
	if maxRunes > 0 && utf8.RuneCountInString(clean) > maxRunes {
		clean = string([]rune(clean)[:maxRunes])
	}
	return strings.TrimSpace(clean)
}

func scrubStackTrace(raw string) string {
	clean := scrubText(raw, 0)
	if len(clean) > maxStackTraceBytes {
		clean = clean[:maxStackTraceBytes]
	}
	return clean
}

func scrubTags(in map[string]string) map[string]string {
	out := make(map[string]string)
	for k, v := range in {
		if len(out) >= maxTagEntries {
			break
		}
		key := strings.TrimSpace(k)
		if key == "" || len(key) > 64 {
			continue
		}
		if isSensitiveKey(key) {
			out[key] = "[REDACTED]"
			continue
		}
		out[key] = scrubText(v, 256)
	}
	return out
}

func scrubContext(in map[string]any) map[string]any {
	out := make(map[string]any)
	for k, v := range in {
		if len(out) >= maxContextEntries {
			break
		}
		key := strings.TrimSpace(k)
		if key == "" || len(key) > 64 {
			continue
		}
		if isSensitiveKey(key) {
			out[key] = "[REDACTED]"
			continue
		}
		out[key] = scrubValue(key, v, 0)
	}
	return out
}

func scrubValue(key string, v any, depth int) any {
	if depth > 3 {
		return "[TRUNCATED]"
	}
	switch val := v.(type) {
	case string:
		lowerKey := strings.ToLower(key)
		if strings.Contains(lowerKey, "url") || strings.Contains(lowerKey, "uri") || strings.Contains(lowerKey, "href") {
			return stripURLSecrets(val)
		}
		return scrubText(val, 512)
	case map[string]any:
		nested := make(map[string]any)
		for nk, nv := range val {
			if len(nested) >= 16 {
				break
			}
			if isSensitiveKey(nk) {
				nested[nk] = "[REDACTED]"
			} else {
				nested[nk] = scrubValue(nk, nv, depth+1)
			}
		}
		return nested
	case []any:
		limit := min(len(val), 16)
		arr := make([]any, 0, limit)
		for i := range limit {
			arr = append(arr, scrubValue(key, val[i], depth+1))
		}
		return arr
	case bool, float64, int, int64:
		return val
	default:
		return nil
	}
}

func stripURLSecrets(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u == nil || u.Scheme == "" {
		return scrubText(raw, 512)
	}
	u.User = nil
	if u.RawQuery != "" {
		u.RawQuery = "redacted=1"
	}
	u.Fragment = ""
	return u.String()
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

// extractCulprit picks the first meaningful file/function frame from a stack trace.
func extractCulprit(stackTrace string) string {
	for line := range strings.SplitSeq(stackTrace, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "at ") ||
			strings.Contains(trimmed, ".go:") ||
			strings.Contains(trimmed, ".ts:") ||
			strings.Contains(trimmed, ".tsx:") ||
			strings.Contains(trimmed, ".js:") ||
			strings.Contains(trimmed, ".py:") ||
			strings.Contains(trimmed, "File \"") {
			if utf8.RuneCountInString(trimmed) > 160 {
				return string([]rune(trimmed)[:160])
			}
			return trimmed
		}
	}
	return ""
}

// buildFingerprint deterministically hashes project + exception type + normalized location/message.
func buildFingerprint(projectID, excType, culprit, message string) string {
	anchor := culprit
	if anchor == "" {
		anchor = message
	}
	normalized := hexAddrPattern.ReplaceAllString(anchor, "<hex>")
	normalized = uuidPattern.ReplaceAllString(normalized, "<uuid>")
	normalized = longNumPattern.ReplaceAllString(normalized, "<num>")
	normalized = strings.ToLower(strings.TrimSpace(normalized))
	sum := sha256.Sum256([]byte(projectID + "|" + strings.ToLower(strings.TrimSpace(excType)) + "|" + normalized))
	return hex.EncodeToString(sum[:])
}

// compareSemver compares loose vX.Y.Z release strings; returns -1, 0, or 1.
// Returns 0 when either string cannot be parsed as numeric version parts.
func compareSemver(a, b string) int {
	pa, okA := parseVersionParts(a)
	pb, okB := parseVersionParts(b)
	if !okA || !okB {
		return 0
	}
	n := max(len(pa), len(pb))
	for i := range n {
		var va, vb int
		if i < len(pa) {
			va = pa[i]
		}
		if i < len(pb) {
			vb = pb[i]
		}
		if va < vb {
			return -1
		}
		if va > vb {
			return 1
		}
	}
	return 0
}

func parseVersionParts(raw string) ([]int, bool) {
	clean := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(raw)), "v")
	if clean == "" {
		return nil, false
	}
	// Strip prerelease or build metadata for coarse major.minor.patch comparison.
	if idx := strings.IndexAny(clean, "-+"); idx >= 0 {
		clean = clean[:idx]
	}
	parts := strings.Split(clean, ".")
	out := make([]int, 0, len(parts))
	for _, p := range parts {
		v, err := strconv.Atoi(p)
		if err != nil || v < 0 {
			return nil, false
		}
		out = append(out, v)
	}
	return out, len(out) > 0
}

// shouldRegress reports whether an event on a resolved issue represents a real regression
// rather than a late-arriving event from an older release (PRD §2.6).
func shouldRegress(resolvedRelease, eventRelease string) bool {
	res := strings.TrimSpace(resolvedRelease)
	ev := strings.TrimSpace(eventRelease)
	if res == "" || ev == "" {
		return true
	}
	if strings.EqualFold(res, ev) {
		return true
	}
	cmp := compareSemver(ev, res)
	return cmp >= 0
}
