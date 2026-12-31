package backups

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDiskArchiveStorageRoundTripAndTamperDetection(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	st, err := NewDiskArchiveStorage(root)
	if err != nil {
		t.Fatalf("new storage: %v", err)
	}
	manifest := Manifest{
		FormatVersion: backupFormatVersion,
		BackupID:      "wbkp_test_01",
		WorkspaceID:   "wks_test_01",
		Scope:         ScopeWorkspace,
		Redacted:      true,
		CreatedAt:     time.Date(2026, 12, 31, 8, 0, 0, 0, time.UTC),
		SectionCounts: map[string]int{"projects": 2},
	}
	payload := ExportPayload{
		"projects": {
			Count: 2,
			Rows: []map[string]any{
				{"id": "prj_1", "name": "Alpha"},
				{"id": "prj_2", "name": "Beta"},
			},
		},
	}

	rel := "wks_test_01/wbkp_test_01.tar.gz"
	size, shaHex, err := st.WriteArchive(rel, manifest, payload)
	if err != nil {
		t.Fatalf("write archive: %v", err)
	}
	if size <= 0 || len(shaHex) != 64 {
		t.Fatalf("unexpected archive size=%d sha=%q", size, shaHex)
	}

	valid, computed, parsed, errMsg := st.VerifyArchive(rel, shaHex)
	if !valid || computed != shaHex || parsed.BackupID != "wbkp_test_01" || errMsg != "" {
		t.Fatalf("verify failed: valid=%v computed=%q parsed=%+v err=%q", valid, computed, parsed, errMsg)
	}

	// Flip 1 byte inside the archive and verify corruption is caught.
	full := filepath.Join(root, rel)
	raw, err := os.ReadFile(full) //nolint:gosec // G304: test temp file
	if err != nil {
		t.Fatalf("read archive: %v", err)
	}
	raw[len(raw)-1] ^= 0xff
	if err := os.WriteFile(full, raw, 0o600); err != nil {
		t.Fatalf("tamper archive: %v", err)
	}
	validAfter, _, _, errMsgAfter := st.VerifyArchive(rel, shaHex)
	if validAfter || errMsgAfter == "" {
		t.Fatalf("expected corrupted archive detection, got valid=%v err=%q", validAfter, errMsgAfter)
	}
}
