package hostagent

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"
)

func TestInstallerGateway(t *testing.T) {
	for _, tt := range []struct {
		address string
		valid   bool
	}{
		{"panel.example.org:18443", true},
		{"10.0.0.1:18443", true},
		{"example:18443\\nother", false},
		{"example:443", false},
		{"http://example:18443", false},
		{"user@example:18443", false},
	} {
		raw := fmt.Sprintf(`{"address":"%s","workspace":"wks_00000000000000000000000001","token":"%s"}`, tt.address, strings.Repeat("x", 32))
		code := base64.RawURLEncoding.EncodeToString([]byte(raw))
		got, err := InstallerGateway(strings.NewReader(code))
		if (err == nil) != tt.valid || tt.valid && got != tt.address || !tt.valid && got != "" {
			t.Errorf("gateway %q = %q, %v", tt.address, got, err)
		}
	}
}
