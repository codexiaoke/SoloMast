package httpapi_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"solomast/internal/access"
	accesspg "solomast/internal/access/pgstore"
	"solomast/internal/backups"
	backupspg "solomast/internal/backups/pgstore"
	"solomast/internal/httpapi"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/id"
	"solomast/internal/platform/pgdb"
	"solomast/internal/projects"
	projectspg "solomast/internal/projects/pgstore"
)

func TestWorkspaceBackupVerifyPreviewAndDownloadE2E(t *testing.T) {
	pool := pgdb.OpenTestPool(t)
	clk := clock.Real()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	cipher, err := crypto.DeriveEnvelopeCipher("solomast-backups-e2e-master-key-1234567890")
	if err != nil {
		t.Fatalf("cipher: %v", err)
	}
	accessStore := accesspg.New(pool)
	accessSvc, err := access.New(accessStore, access.Config{Cipher: cipher, Clock: clk})
	if err != nil {
		t.Fatalf("access svc: %v", err)
	}
	projectsSvc, err := projects.New(projectspg.New(pool, projectspg.TxHooks{}), accessSvc, clk)
	if err != nil {
		t.Fatalf("projects svc: %v", err)
	}
	disk, err := backups.NewDiskArchiveStorage(t.TempDir())
	if err != nil {
		t.Fatalf("disk storage: %v", err)
	}
	liveProjectsCount := 1
	provider := func(_ context.Context, _ id.WorkspaceID, _ *id.ProjectID, sections []string) (backups.ExportPayload, error) {
		out := make(backups.ExportPayload, len(sections))
		for _, sec := range sections {
			if sec == "projects" {
				rows := make([]map[string]any, 0, liveProjectsCount)
				for i := range liveProjectsCount {
					rows = append(rows, map[string]any{"id": "prj_demo", "idx": i})
				}
				out[sec] = backups.SectionExport{Count: liveProjectsCount, Rows: rows}
			} else {
				out[sec] = backups.SectionExport{Count: 0, Rows: []map[string]any{}}
			}
		}
		return out, nil
	}
	backupsSvc, err := backups.New(backupspg.New(pool), accessSvc, disk, provider, clk)
	if err != nil {
		t.Fatalf("backups svc: %v", err)
	}

	handler := httpapi.NewServer(httpapi.Deps{
		Version:  "test",
		Logger:   logger,
		Access:   accessSvc,
		Projects: projectsSvc,
		Backups:  backupsSvc,
		Clock:    clk,
		DB:       pool,
	})

	// 1. Bootstrap workspace.
	bootRec := doJSON(t, handler, http.MethodPost, "/api/v1/auth/bootstrap", map[string]any{
		"username":      "bkpowner",
		"password":      "BackupPass123!",
		"workspaceName": "备份空间",
	}, nil)
	if bootRec.Code != http.StatusCreated {
		t.Fatalf("bootstrap = %d", bootRec.Code)
	}
	cookies := findSessionCookie(t, bootRec.Result())
	var bootBody map[string]any
	decodeJSONBody(t, bootRec.Body, &bootBody)
	wsMap, ok := bootBody["defaultWorkspace"].(map[string]any)
	if !ok {
		t.Fatalf("missing defaultWorkspace")
	}
	wsID := mustStr(t, wsMap["id"])

	// 2. Create workspace backup snapshot.
	crtRec := doJSON(t, handler, http.MethodPost, "/api/v1/workspaces/"+wsID+"/backups", map[string]any{
		"scope":            "workspace",
		"label":            "发布前保底快照",
		"includedSections": []string{"projects", "work_items"},
	}, cookies)
	if crtRec.Code != http.StatusCreated {
		t.Fatalf("create backup = %d body=%s", crtRec.Code, crtRec.Body.String())
	}
	var snapBody map[string]any
	decodeJSONBody(t, crtRec.Body, &snapBody)
	bkpID := mustStr(t, snapBody["id"])
	expectedSHA := mustStr(t, snapBody["sha256"])

	// 3. Verify integrity -> status becomes verified.
	verRec := doJSON(t, handler, http.MethodPost, "/api/v1/workspaces/"+wsID+"/backups/"+bkpID+"/verify", nil, cookies)
	if verRec.Code != http.StatusOK {
		t.Fatalf("verify backup = %d body=%s", verRec.Code, verRec.Body.String())
	}
	var verBody map[string]any
	decodeJSONBody(t, verRec.Body, &verBody)
	if verBody["valid"] != true {
		t.Fatalf("expected valid=true, got %v", verBody)
	}

	// 4. Advance live count and preview non-destructive restore -> warning emitted.
	liveProjectsCount = 3
	prevRec := doJSON(t, handler, http.MethodPost, "/api/v1/workspaces/"+wsID+"/backups/"+bkpID+"/restore-preview", nil, cookies)
	if prevRec.Code != http.StatusOK {
		t.Fatalf("restore preview = %d body=%s", prevRec.Code, prevRec.Body.String())
	}
	var prevBody map[string]any
	decodeJSONBody(t, prevRec.Body, &prevBody)
	if prevBody["integrityOk"] != true {
		t.Fatalf("expected integrityOk=true, got %v", prevBody)
	}

	// 5. Stream download .tar.gz and verify downloaded bytes match SHA-256.
	dlReq := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/v1/workspaces/"+wsID+"/backups/"+bkpID+"/download", nil)
	for _, c := range cookies {
		dlReq.AddCookie(c)
	}
	dlRec := httptest.NewRecorder()
	handler.ServeHTTP(dlRec, dlReq)
	if dlRec.Code != http.StatusOK {
		t.Fatalf("download backup = %d", dlRec.Code)
	}
	sum := sha256.Sum256(dlRec.Body.Bytes())
	if hex.EncodeToString(sum[:]) != expectedSHA {
		t.Fatalf("downloaded archive sha mismatch")
	}

	// 6. Update recurring backup schedule.
	schRec := doJSON(t, handler, http.MethodPut, "/api/v1/workspaces/"+wsID+"/backup-schedule", map[string]any{
		"enabled":          true,
		"intervalHours":    12,
		"retentionCount":   7,
		"includedSections": []string{"projects", "ideas"},
	}, cookies)
	if schRec.Code != http.StatusOK {
		t.Fatalf("update schedule = %d body=%s", schRec.Code, schRec.Body.String())
	}

	// 7. Delete snapshot.
	delRec := doJSON(t, handler, http.MethodDelete, "/api/v1/workspaces/"+wsID+"/backups/"+bkpID, nil, cookies)
	if delRec.Code != http.StatusNoContent {
		t.Fatalf("delete backup = %d", delRec.Code)
	}
}
