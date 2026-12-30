package main

import "testing"

func TestPanelTLSDoesNotDowngrade(t *testing.T) {
	t.Setenv("SOLOMAST_SETUP_ENTRY_FILE", "")
	t.Setenv("SOLOMAST_TLS_KEY_FILE", "")
	t.Setenv("SOLOMAST_TLS_CERT_FILE", "")
	if cfg, _, err := panelTLS(); err != nil || cfg != nil {
		t.Fatal("unexpected development TLS configuration")
	}
	for _, tc := range []struct{ cert, key, entry string }{
		{"missing", "", ""}, {"", "missing", ""}, {"missing", "missing", ""}, {"", "", "missing"},
	} {
		t.Setenv("SOLOMAST_TLS_CERT_FILE", tc.cert)
		t.Setenv("SOLOMAST_TLS_KEY_FILE", tc.key)
		t.Setenv("SOLOMAST_SETUP_ENTRY_FILE", tc.entry)
		if _, _, err := panelTLS(); err == nil {
			t.Fatal("invalid TLS settings allowed plain HTTP")
		}
	}
}
