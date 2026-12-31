package httpapi_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"solomast/internal/access"
	accesspg "solomast/internal/access/pgstore"
	"solomast/internal/artifacts"
	artifactspg "solomast/internal/artifacts/pgstore"
	"solomast/internal/httpapi"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/pgdb"
	"solomast/internal/projects"
	projectspg "solomast/internal/projects/pgstore"
)

func TestArtifactsDistributionAndAutoUpdateE2E(t *testing.T) {
	pool := pgdb.OpenTestPool(t)
	clk := clock.Real()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cipher, err := crypto.DeriveEnvelopeCipher("solomast-artifacts-e2e-master-key-1234567890")
	if err != nil {
		t.Fatalf("derive cipher: %v", err)
	}

	accessStore := accesspg.New(pool)
	accessSvc, err := access.New(accessStore, access.Config{Cipher: cipher, Clock: clk})
	if err != nil {
		t.Fatalf("init access: %v", err)
	}
	projectsSvc, err := projects.New(projectspg.New(pool, projectspg.TxHooks{}), accessSvc, clk)
	if err != nil {
		t.Fatalf("init projects: %v", err)
	}
	disk, err := artifacts.NewDiskStorage(t.TempDir())
	if err != nil {
		t.Fatalf("init disk storage: %v", err)
	}
	artifactsSvc, err := artifacts.New(artifactspg.New(pool, accessStore.InsertAuditLogTx), accessSvc, disk, clk)
	if err != nil {
		t.Fatalf("init artifacts: %v", err)
	}

	handler := httpapi.NewServer(httpapi.Deps{
		Version:   "test",
		Logger:    logger,
		DB:        pool,
		Clock:     clk,
		Access:    accessSvc,
		Projects:  projectsSvc,
		Artifacts: artifactsSvc,
	})

	// 1. Bootstrap + create project.
	bootRec := doJSON(t, handler, http.MethodPost, "/api/v1/auth/bootstrap", map[string]any{
		"username":      "relowner",
		"password":      "ReleasePass123!",
		"workspaceName": "发布空间",
	}, nil)
	if bootRec.Code != http.StatusCreated {
		t.Fatalf("bootstrap = %d", bootRec.Code)
	}
	cookies := findSessionCookie(t, bootRec.Result())
	var bootBody map[string]any
	decodeJSONBody(t, bootRec.Body, &bootBody)
	wsMap, ok := bootBody["defaultWorkspace"].(map[string]any)
	if !ok {
		t.Fatalf("missing defaultWorkspace in bootstrap response")
	}
	wsID := mustStr(t, wsMap["id"])

	prjRec := doJSON(t, handler, http.MethodPost, "/api/v1/workspaces/"+wsID+"/projects", map[string]any{
		"name": "SoloMast Desktop",
	}, cookies)
	var prjBody map[string]any
	decodeJSONBody(t, prjRec.Body, &prjBody)
	prjID := mustStr(t, prjBody["id"])

	// 2. Register distribution app with public portal enabled.
	appRec := doJSON(t, handler, http.MethodPost, "/api/v1/workspaces/"+wsID+"/distributions", map[string]any{
		"projectId":      prjID,
		"slug":           "solomast-desktop",
		"name":           "SoloMast Desktop",
		"summary":        "跨平台桌面工作台",
		"publicEnabled":  true,
		"defaultChannel": "stable",
		"minVersion":     "1.0.0",
	}, cookies)
	if appRec.Code != http.StatusCreated {
		t.Fatalf("create app = %d body=%s", appRec.Code, appRec.Body.String())
	}
	var appBody map[string]any
	decodeJSONBody(t, appRec.Body, &appBody)
	appID := mustStr(t, appBody["id"])

	// 3. Create draft release 1.2.0 and upload a macOS arm64 binary.
	relRec := doJSON(t, handler, http.MethodPost, "/api/v1/workspaces/"+wsID+"/distributions/"+appID+"/releases", map[string]any{
		"version":        "1.2.0",
		"channel":        "stable",
		"rolloutPercent": 100,
		"releaseNotes":   "新增多用户团队管理与权限预览",
	}, cookies)
	if relRec.Code != http.StatusCreated {
		t.Fatalf("create release = %d body=%s", relRec.Code, relRec.Body.String())
	}
	var relBody map[string]any
	decodeJSONBody(t, relRec.Body, &relBody)
	relID := mustStr(t, relBody["id"])

	payload := []byte("fake-dmg-binary-payload-v1.2.0-arm64")
	expectedHash := sha256.Sum256(payload)
	uploadReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		"/api/v1/workspaces/"+wsID+"/distributions/"+appID+"/releases/"+relID+"/files?filename=SoloMast-1.2.0-arm64.dmg&platform=macos&arch=arm64",
		bytes.NewReader(payload),
	)
	uploadReq.Header.Set("Content-Type", "application/octet-stream")
	for _, c := range cookies {
		uploadReq.AddCookie(c)
	}
	uploadRec := httptest.NewRecorder()
	handler.ServeHTTP(uploadRec, uploadReq)
	if uploadRec.Code != http.StatusCreated {
		t.Fatalf("upload file = %d body=%s", uploadRec.Code, uploadRec.Body.String())
	}
	var fileBody map[string]any
	decodeJSONBody(t, uploadRec.Body, &fileBody)
	fileID := mustStr(t, fileBody["id"])
	if mustStr(t, fileBody["sha256"]) != hex.EncodeToString(expectedHash[:]) {
		t.Fatalf("sha256 mismatch: got %v", fileBody["sha256"])
	}

	// Draft release must NOT be downloadable publicly.
	draftDL := doJSON(t, handler, http.MethodGet, "/api/v1/public/distributions/solomast-desktop/files/"+fileID+"/download", nil, nil)
	if draftDL.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for draft release download, got %d", draftDL.Code)
	}

	// 4. Publish release and verify public portal + update check + binary download.
	pubRec := doJSON(t, handler, http.MethodPatch, "/api/v1/workspaces/"+wsID+"/distributions/"+appID+"/releases/"+relID, map[string]any{
		"status": "published",
	}, cookies)
	if pubRec.Code != http.StatusOK {
		t.Fatalf("publish release = %d body=%s", pubRec.Code, pubRec.Body.String())
	}

	chkRec := doJSON(t, handler, http.MethodGet, "/api/v1/public/distributions/solomast-desktop/update?channel=stable&platform=macos&arch=arm64&currentVersion=0.9.0&clientId=mac-1", nil, nil)
	var chkBody map[string]any
	decodeJSONBody(t, chkRec.Body, &chkBody)
	if chkRec.Code != http.StatusOK || chkBody["updateAvailable"] != true || chkBody["mandatory"] != true {
		t.Fatalf("unexpected update check: %d %v", chkRec.Code, chkBody)
	}

	dlRec := doJSON(t, handler, http.MethodGet, "/api/v1/public/distributions/solomast-desktop/files/"+fileID+"/download", nil, nil)
	if dlRec.Code != http.StatusOK || !bytes.Equal(dlRec.Body.Bytes(), payload) {
		t.Fatalf("download failed: status=%d bytes=%q", dlRec.Code, dlRec.Body.String())
	}

	// 5. Pause (circuit-break) release -> update check must immediately stop recommending it.
	pauseRec := doJSON(t, handler, http.MethodPatch, "/api/v1/workspaces/"+wsID+"/distributions/"+appID+"/releases/"+relID, map[string]any{
		"status":      "paused",
		"pauseReason": "检测到 macOS 启动崩溃率上升，自动熔断",
	}, cookies)
	if pauseRec.Code != http.StatusOK {
		t.Fatalf("pause release = %d", pauseRec.Code)
	}
	chkAfterPause := doJSON(t, handler, http.MethodGet, "/api/v1/public/distributions/solomast-desktop/update?channel=stable&platform=macos&arch=arm64&currentVersion=0.9.0&clientId=mac-1", nil, nil)
	var chkAfterBody map[string]any
	decodeJSONBody(t, chkAfterPause.Body, &chkAfterBody)
	if chkAfterPause.Code != http.StatusOK || chkAfterBody["updateAvailable"] != false {
		t.Fatalf("expected paused release not to be recommended: %v", chkAfterBody)
	}
}
