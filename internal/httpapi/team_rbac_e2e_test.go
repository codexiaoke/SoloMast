package httpapi_test

import (
	"io"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"solomast/internal/access"
	accesspg "solomast/internal/access/pgstore"
	"solomast/internal/httpapi"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/pgdb"
	"solomast/internal/projects"
	projectspg "solomast/internal/projects/pgstore"
)

func TestTeamWorkspacesInvitationsGroupsAndProjectRBACE2E(t *testing.T) {
	pool := pgdb.OpenTestPool(t)
	clk := clock.Real()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	cipher, err := crypto.DeriveEnvelopeCipher("solomast-team-rbac-e2e-master-key-1234567890")
	if err != nil {
		t.Fatalf("derive cipher: %v", err)
	}

	accessStore := accesspg.New(pool)
	accessSvc, err := access.New(accessStore, access.Config{
		Cipher: cipher,
		Clock:  clk,
	})
	if err != nil {
		t.Fatalf("new access service: %v", err)
	}

	projectsStore := projectspg.New(pool, projectspg.TxHooks{})
	projectsSvc, err := projects.New(projectsStore, accessSvc, clk)
	if err != nil {
		t.Fatalf("new projects service: %v", err)
	}
	projectsSvc.SetProjectVisibilityChecker(accessSvc)

	handler := httpapi.NewServer(httpapi.Deps{
		Version:  "test",
		Logger:   logger,
		DB:       pool,
		Clock:    clk,
		Access:   accessSvc,
		Projects: projectsSvc,
	})

	// 1. Bootstrap super admin.
	bootRec := doJSON(t, handler, http.MethodPost, "/api/v1/auth/bootstrap", map[string]any{
		"username":      "founder",
		"password":      "FounderPass123!",
		"displayName":   "Founder",
		"workspaceName": "个人工作台",
	}, nil)
	if bootRec.Code != http.StatusCreated {
		t.Fatalf("bootstrap status = %d body=%s", bootRec.Code, bootRec.Body.String())
	}
	adminCookie := findSessionCookie(t, bootRec.Result())

	// 2. Create a team workspace.
	wsRec := doJSON(t, handler, http.MethodPost, "/api/v1/workspaces", map[string]any{
		"name": "SoloMast 核心团队",
	}, adminCookie)
	if wsRec.Code != http.StatusCreated {
		t.Fatalf("create team workspace status = %d body=%s", wsRec.Code, wsRec.Body.String())
	}
	var wsBody map[string]any
	decodeJSONBody(t, wsRec.Body, &wsBody)
	teamWSID := mustStr(t, wsBody["id"])

	// 3. Create an invitation link and accept it anonymously as a new collaborator ("alice").
	invRec := doJSON(t, handler, http.MethodPost, "/api/v1/workspaces/"+teamWSID+"/invitations", map[string]any{
		"role":           "member",
		"accountRole":    "member",
		"targetUsername": "alice",
		"note":           "欢迎加入前端协作",
		"expiresInHours": 24,
	}, adminCookie)
	if invRec.Code != http.StatusCreated {
		t.Fatalf("create invitation status = %d body=%s", invRec.Code, invRec.Body.String())
	}
	var invBody map[string]any
	decodeJSONBody(t, invRec.Body, &invBody)
	rawInviteToken := mustStr(t, invBody["token"])

	previewRec := doJSON(t, handler, http.MethodGet, "/api/v1/invitations/"+rawInviteToken, nil, nil)
	var previewBody map[string]any
	decodeJSONBody(t, previewRec.Body, &previewBody)
	if previewRec.Code != http.StatusOK || previewBody["valid"] != true {
		t.Fatalf("preview invitation status = %d body=%v", previewRec.Code, previewBody)
	}

	acceptRec := doJSON(t, handler, http.MethodPost, "/api/v1/invitations/"+rawInviteToken+"/accept", map[string]any{
		"username":    "alice",
		"displayName": "Alice Dev",
		"password":    "AlicePass123!",
	}, nil)
	var acceptBody map[string]any
	decodeJSONBody(t, acceptRec.Body, &acceptBody)
	if acceptRec.Code != http.StatusOK || acceptBody["createdAccount"] != true {
		t.Fatalf("accept invitation status = %d body=%v", acceptRec.Code, acceptBody)
	}
	aliceCookie := findSessionCookie(t, acceptRec.Result())
	userMap, _ := acceptBody["user"].(map[string]any)
	aliceUserID := mustStr(t, userMap["id"])

	// 4. Create two projects in the team workspace: one private, one members-visible.
	privRec := doJSON(t, handler, http.MethodPost, "/api/v1/workspaces/"+teamWSID+"/projects", map[string]any{
		"name":       "机密核心项目",
		"visibility": "private",
	}, adminCookie)
	if privRec.Code != http.StatusCreated {
		t.Fatalf("create private project status = %d body=%s", privRec.Code, privRec.Body.String())
	}
	var privPrj map[string]any
	decodeJSONBody(t, privRec.Body, &privPrj)
	privPrjID := mustStr(t, privPrj["id"])

	memRec := doJSON(t, handler, http.MethodPost, "/api/v1/workspaces/"+teamWSID+"/projects", map[string]any{
		"name":       "前端工作台",
		"visibility": "members",
	}, adminCookie)
	if memRec.Code != http.StatusCreated {
		t.Fatalf("create members project status = %d body=%s", memRec.Code, memRec.Body.String())
	}
	var memPrj map[string]any
	decodeJSONBody(t, memRec.Body, &memPrj)
	memPrjID := mustStr(t, memPrj["id"])

	// Before group assignment, Alice sees 0 projects in team workspace.
	listBeforeRec := doJSON(t, handler, http.MethodGet, "/api/v1/workspaces/"+teamWSID+"/projects", nil, aliceCookie)
	var listBefore map[string]any
	decodeJSONBody(t, listBeforeRec.Body, &listBefore)
	beforeItems, _ := listBefore["items"].([]any)
	if listBeforeRec.Code != http.StatusOK || len(beforeItems) != 0 {
		t.Fatalf("expected alice to see 0 projects before grants, got %d %v", listBeforeRec.Code, listBefore)
	}

	// 5. Create member group "前端组", add Alice, assign group as developer on BOTH projects.
	grpRec := doJSON(t, handler, http.MethodPost, "/api/v1/workspaces/"+teamWSID+"/groups", map[string]any{
		"name":        "前端组",
		"description": "负责 Web 与桌面端",
	}, adminCookie)
	if grpRec.Code != http.StatusCreated {
		t.Fatalf("create group status = %d body=%s", grpRec.Code, grpRec.Body.String())
	}
	var grpBody map[string]any
	decodeJSONBody(t, grpRec.Body, &grpBody)
	grpID := mustStr(t, grpBody["id"])

	setMemRec := doJSON(t, handler, http.MethodPut, "/api/v1/workspaces/"+teamWSID+"/groups/"+grpID+"/members", map[string]any{
		"userIds": []string{aliceUserID},
	}, adminCookie)
	if setMemRec.Code != http.StatusOK {
		t.Fatalf("set group members status = %d body=%s", setMemRec.Code, setMemRec.Body.String())
	}

	for _, pid := range []string{privPrjID, memPrjID} {
		aRec := doJSON(t, handler, http.MethodPost, "/api/v1/workspaces/"+teamWSID+"/projects/"+pid+"/role-assignments", map[string]any{
			"subjectType": "group",
			"subjectId":   grpID,
			"role":        "developer",
		}, adminCookie)
		if aRec.Code != http.StatusCreated {
			t.Fatalf("assign group role on %s status = %d body=%s", pid, aRec.Code, aRec.Body.String())
		}
	}

	// Verify PRD §8.3: private project ignores group grant; members project IS visible to Alice.
	listAfterRec := doJSON(t, handler, http.MethodGet, "/api/v1/workspaces/"+teamWSID+"/projects", nil, aliceCookie)
	var listAfter map[string]any
	decodeJSONBody(t, listAfterRec.Body, &listAfter)
	afterItems, _ := listAfter["items"].([]any)
	if listAfterRec.Code != http.StatusOK || len(afterItems) != 1 {
		t.Fatalf("expected alice to see only members project (1), got %v", listAfter)
	}
	privGetRec := doJSON(t, handler, http.MethodGet, "/api/v1/workspaces/"+teamWSID+"/projects/"+privPrjID, nil, aliceCookie)
	if privGetRec.Code != http.StatusNotFound {
		t.Fatalf("expected private project to return 404 to non-invited group member, got %d", privGetRec.Code)
	}

	// 6. Add explicit deny on git write + temporary allow on prod deploy, then run Permission Preview.
	future := time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339)
	denyRec := doJSON(t, handler, http.MethodPut, "/api/v1/workspaces/"+teamWSID+"/projects/"+memPrjID+"/permission-overrides", map[string]any{
		"userId":     aliceUserID,
		"permission": "project.git.write",
		"effect":     "deny",
		"reason":     "仅允许只读评审",
	}, adminCookie)
	if denyRec.Code != http.StatusOK {
		t.Fatalf("upsert deny override status = %d body=%s", denyRec.Code, denyRec.Body.String())
	}
	allowRec := doJSON(t, handler, http.MethodPut, "/api/v1/workspaces/"+teamWSID+"/projects/"+memPrjID+"/permission-overrides", map[string]any{
		"userId":     aliceUserID,
		"permission": "project.deploy.prod",
		"effect":     "allow",
		"reason":     "临时值班上线",
		"expiresAt":  future,
	}, adminCookie)
	if allowRec.Code != http.StatusOK {
		t.Fatalf("upsert allow override status = %d body=%s", allowRec.Code, allowRec.Body.String())
	}

	pvRec := doJSON(t, handler, http.MethodPost, "/api/v1/workspaces/"+teamWSID+"/projects/"+memPrjID+"/permission-preview", map[string]any{
		"targetUserId":       aliceUserID,
		"removeFromGroupIds": []string{grpID},
	}, adminCookie)
	var previewRes map[string]any
	decodeJSONBody(t, pvRec.Body, &previewRes)
	if pvRec.Code != http.StatusOK {
		t.Fatalf("permission preview status = %d body=%v", pvRec.Code, previewRes)
	}
	changesList, _ := previewRes["changes"].([]any)
	if len(changesList) == 0 {
		t.Fatalf("expected permission preview to report changes when simulating group removal")
	}

	// 7. Remove Alice from team workspace and verify handover counts.
	remRec := doJSON(t, handler, http.MethodDelete, "/api/v1/workspaces/"+teamWSID+"/members/"+aliceUserID, nil, adminCookie)
	var handover map[string]any
	decodeJSONBody(t, remRec.Body, &handover)
	if remRec.Code != http.StatusOK {
		t.Fatalf("remove member status = %d body=%v", remRec.Code, handover)
	}
	removedGroups, _ := handover["removedGroups"].(float64)
	removedOverrides, _ := handover["removedOverrides"].(float64)
	if int(removedGroups) != 1 || int(removedOverrides) != 2 {
		t.Fatalf("unexpected handover counts: %v", handover)
	}

	// 8. Admin creates a temporary account, logs in, then disables it and verifies session revocation.
	tempRec := doJSON(t, handler, http.MethodPost, "/api/v1/admin/users", map[string]any{
		"username":      "contractor",
		"displayName":   "外包测试",
		"password":      "TempPass123!",
		"role":          "temporary",
		"expiresAt":     future,
		"workspaceId":   teamWSID,
		"workspaceRole": "member",
	}, adminCookie)
	var tempUser map[string]any
	decodeJSONBody(t, tempRec.Body, &tempUser)
	if tempRec.Code != http.StatusCreated {
		t.Fatalf("create temporary user status = %d body=%v", tempRec.Code, tempUser)
	}
	tempUserID := mustStr(t, tempUser["id"])

	loginRec := doJSON(t, handler, http.MethodPost, "/api/v1/auth/login", map[string]any{
		"username": "contractor",
		"password": "TempPass123!",
	}, nil)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("temporary user login status = %d body=%s", loginRec.Code, loginRec.Body.String())
	}
	tempCookie := findSessionCookie(t, loginRec.Result())

	disRec := doJSON(t, handler, http.MethodPatch, "/api/v1/admin/users/"+tempUserID, map[string]any{
		"isActive": false,
	}, adminCookie)
	if disRec.Code != http.StatusOK {
		t.Fatalf("disable temporary user status = %d body=%s", disRec.Code, disRec.Body.String())
	}
	meRec := doJSON(t, handler, http.MethodGet, "/api/v1/auth/me", nil, tempCookie)
	if meRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected disabled user session to be revoked immediately, got %d", meRec.Code)
	}

	// 9. Upgrade founder's initial personal workspace in place into a team workspace.
	var bootBody map[string]any
	decodeJSONBody(t, bootRec.Body, &bootBody)
	defaultWS, _ := bootBody["defaultWorkspace"].(map[string]any)
	personalWSID := mustStr(t, defaultWS["id"])
	convRec := doJSON(t, handler, http.MethodPost, "/api/v1/workspaces/"+personalWSID+"/convert-to-team", map[string]any{
		"name": "个人转团队工作台",
	}, adminCookie)
	var convBody map[string]any
	decodeJSONBody(t, convRec.Body, &convBody)
	if convRec.Code != http.StatusOK {
		t.Fatalf("convert personal workspace to team status = %d body=%v", convRec.Code, convBody)
	}
	upgradedWS, _ := convBody["workspace"].(map[string]any)
	freshPersonal, _ := convBody["newPersonalWorkspace"].(map[string]any)
	if mustStr(t, upgradedWS["kind"]) != "team" || mustStr(t, freshPersonal["kind"]) != "personal" {
		t.Fatalf("unexpected convert result: %v", convBody)
	}
}

func findSessionCookie(t *testing.T, resp *http.Response) []*http.Cookie {
	t.Helper()
	for _, c := range resp.Cookies() {
		if c.Name == httpapi.SessionCookieName {
			return []*http.Cookie{c}
		}
	}
	t.Fatalf("missing session cookie %q", httpapi.SessionCookieName)
	return nil
}

func mustStr(t *testing.T, v any) string {
	t.Helper()
	s, ok := v.(string)
	if !ok || s == "" {
		t.Fatalf("expected non-empty string, got %#v", v)
	}
	return s
}
