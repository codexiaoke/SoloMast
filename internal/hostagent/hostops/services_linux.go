package hostops

import (
	"regexp"
	"strings"
)

// Keep systemctl selectors, flags and uninstantiated templates out of both the UI and executor.
var unitPattern = regexp.MustCompile(`^[a-zA-Z0-9_.:][a-zA-Z0-9._:@-]*\.service$`)

// ServiceName accepts a single concrete systemd service.
func ServiceName(name string) bool {
	return len(name) <= 255 && !strings.HasSuffix(name, "@.service") && unitPattern.MatchString(name)
}
