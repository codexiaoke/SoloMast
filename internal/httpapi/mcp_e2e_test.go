package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"solomast/internal/access"
	accesspg "solomast/internal/access/pgstore"
	"solomast/internal/agents"
	agentspg "solomast/internal/agents/pgstore"
	configpg "solomast/internal/configs/pgstore"
	"solomast/internal/httpapi"
	"solomast/internal/httpapi/generated"
	"solomast/internal/mcp"
	"solomast/internal/platform/clock"
	"solomast/internal/platform/crypto"
	"solomast/internal/platform/pgdb"
	"solomast/internal/projects"
	projectspg "solomast/internal/projects/pgstore"
	"solomast/internal/system"
	systempg "solomast/internal/system/pgstore"
)

func TestMCPRemoteGatewayEndToEnd(t *testing.T) {
	pool := pgdb.OpenTestPool(t)
	clk := clock.Real()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	cipher, err := crypto.DeriveEnvelopeCipher("mcp-e2e-test-master-key-2026")
	if err != nil {
		t.Fatalf("DeriveEnvelopeCipher: %v", err)
	}
	accessStore := accesspg.New(pool)
	accessSvc, err := access.New(accessStore, access.Config{Cipher: cipher, Clock: clk})
	if err != nil {
		t.Fatalf("access.New: %v", err)
	}
	systemStore := systempg.New(pool)
	systemSvc, err := system.New(systemStore, accessSvc, clk)
	if err != nil {
		t.Fatalf("system.New: %v", err)
	}
	projectsStore := projectspg.New(pool, projectspg.TxHooks{})
	projectsSvc, err := projects.New(projectsStore, accessSvc, clk)
	if err != nil {
		t.Fatalf("projects.New: %v", err)
	}
	agentsStore := agentspg.New(pool, agentspg.TxHooks{
		OnTimeline: func(txCtx context.Context, tx pgx.Tx, rec agents.TimelineRecord) error {
			return systemStore.InsertTimelineEventTx(txCtx, tx, system.TimelineEvent{
				ID:           rec.ID,
				WorkspaceID:  rec.WorkspaceID,
				OperationID:  rec.OperationID,
				EventType:    rec.EventType,
				ActorID:      rec.ActorID,
				ProjectID:    rec.ProjectID,
				ResourceType: rec.ResourceType,
				ResourceID:   rec.ResourceID,
				Summary:      rec.Summary,
				Metadata:     rec.Metadata,
				OccurredAt:   rec.OccurredAt,
				ReceivedAt:   clk.Now().UTC(),
			})
		},
		OnAudit: func(txCtx context.Context, tx pgx.Tx, rec agents.AuditRecord) error {
			return accessStore.InsertAuditLogTx(txCtx, tx, access.AuditEntry{
				ID:          rec.ID,
				WorkspaceID: rec.WorkspaceID,
				OperationID: rec.OperationID,
				ActorID:     rec.ActorID,
				Action:      rec.Action,
				TargetType:  rec.TargetType,
				TargetID:    rec.TargetID,
				Result:      access.AuditResult(rec.Result),
				IPAddr:      rec.IPAddr,
				Details:     rec.Details,
			})
		},
	})
	agentsSvc, err := agents.New(agentsStore, accessSvc, clk)
	if err != nil {
		t.Fatalf("agents.New: %v", err)
	}

	configStore := &configpg.Store{Pool: pool, Audit: accessStore.InsertAuditLogTx}
	gateway := mcp.NewGateway(mcp.Config{
		Configs:  configStore,
		Agents:   agentsSvc,
		Projects: projectsSvc,
		Logger:   logger,
		Version:  "test-1.0",
	})
	srv := httptest.NewServer(httpapi.NewServer(httpapi.Deps{
		Version:  "test-1.0",
		Logger:   logger,
		DB:       pool,
		Clock:    clk,
		Access:   accessSvc,
		Agents:   agentsSvc,
		Projects: projectsSvc,
		System:   systemSvc,
		MCP:      gateway,
		Configs:  configStore,
	}))
	defer srv.Close()

	client := srv.Client()

	// 1. Bootstrap owner and obtain session cookie.
	bootResp := postJSON(t, client, srv.URL+"/api/v1/auth/bootstrap", "", map[string]any{
		"username": "mcpadmin",
		"password": "SecurePass2026!",
	})
	defer func() { _ = bootResp.Body.Close() }()
	if bootResp.StatusCode != http.StatusCreated {
		t.Fatalf("bootstrap status = %d", bootResp.StatusCode)
	}
	var cookieHeader string
	for _, c := range bootResp.Cookies() {
		if c.Name == "solomast_session" {
			cookieHeader = c.Name + "=" + c.Value
		}
	}
	var bootData generated.BootstrapResponse
	decodeJSONBody(t, bootResp.Body, &bootData)
	wsID := bootData.DefaultWorkspace.Id

	// 2. Create two projects and one private personal task.
	prjAllowed := createTestProject(t, client, srv.URL, cookieHeader, wsID, "Allowed Repo")
	prjSecret := createTestProject(t, client, srv.URL, cookieHeader, wsID, "Restricted Repo")

	personalTaskResp := postJSON(t, client, srv.URL+"/api/v1/workspaces/"+wsID+"/work-items", cookieHeader, map[string]any{
		"title":        "Private personal errand",
		"personalOnly": true,
	})
	defer func() { _ = personalTaskResp.Body.Close() }()
	var personalTask generated.WorkItem
	decodeJSONBody(t, personalTaskResp.Body, &personalTask)

	// 3. Create develop external agent scoped ONLY to prjAllowed.
	agResp := postJSON(t, client, srv.URL+"/api/v1/workspaces/"+wsID+"/agents", cookieHeader, map[string]any{
		"name":           "Claude Code · Studio",
		"clientType":     "claude_code",
		"deviceLabel":    "Mac Studio",
		"permissionMode": "develop",
		"allProjects":    false,
		"projectIds":     []string{prjAllowed.Id},
	})
	defer func() { _ = agResp.Body.Close() }()
	if agResp.StatusCode != http.StatusCreated {
		t.Fatalf("create agent status = %d", agResp.StatusCode)
	}
	var issued generated.ExternalAgentTokenResponse
	decodeJSONBody(t, agResp.Body, &issued)
	token := issued.Token

	// 4. Unauthenticated /mcp call must return 401.
	unauthResp := callMCP(t, client, srv.URL+"/mcp", "", map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "initialize",
	})
	_ = unauthResp.Body.Close()
	if unauthResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without bearer token, got %d", unauthResp.StatusCode)
	}

	// 5. Initialize + notifications/initialized + tools/list.
	initResp := callMCP(t, client, srv.URL+"/mcp", token, map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "initialize",
		"params": map[string]any{"protocolVersion": "2025-03-26"},
	})
	defer func() { _ = initResp.Body.Close() }()
	if initResp.StatusCode != http.StatusOK || initResp.Header.Get("Mcp-Session-Id") != issued.Agent.Id {
		t.Fatalf("unexpected initialize status=%d session=%q", initResp.StatusCode, initResp.Header.Get("Mcp-Session-Id"))
	}

	notifResp := callMCP(t, client, srv.URL+"/mcp", token, map[string]any{
		"jsonrpc": "2.0", "method": "notifications/initialized",
	})
	_ = notifResp.Body.Close()
	if notifResp.StatusCode != http.StatusAccepted {
		t.Fatalf("expected 202 for notifications/initialized, got %d", notifResp.StatusCode)
	}

	listToolsResp := callMCP(t, client, srv.URL+"/mcp", token, map[string]any{
		"jsonrpc": "2.0", "id": 2, "method": "tools/list",
	})
	defer func() { _ = listToolsResp.Body.Close() }()
	var toolsListEnvelope struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	decodeJSONBody(t, listToolsResp.Body, &toolsListEnvelope)
	if len(toolsListEnvelope.Result.Tools) != 19 {
		t.Fatalf("expected 19 tools for develop agent, got %d", len(toolsListEnvelope.Result.Tools))
	}

	testConfigApproval(t, client, srv.URL, token, wsID, cookieHeader, prjAllowed.Id, prjSecret.Id)

	// 6. solomast_list_projects must expose ONLY prjAllowed.
	listProjText, isErr := callMCPTool(t, client, srv.URL+"/mcp", token, "solomast_list_projects", map[string]any{})
	if isErr {
		t.Fatalf("solomast_list_projects failed: %s", listProjText)
	}
	if !strings.Contains(listProjText, prjAllowed.Id) || strings.Contains(listProjText, prjSecret.Id) {
		t.Fatalf("unexpected project visibility: %s", listProjText)
	}

	// 7. solomast_get_project_context on prjSecret must be denied.
	if _, isErr := callMCPTool(t, client, srv.URL+"/mcp", token, "solomast_get_project_context", map[string]any{
		"projectId": prjSecret.Id,
	}); !isErr {
		t.Fatalf("expected prjSecret context access to be denied")
	}

	// 8. Create task on prjAllowed, update it to doing, and ensure personal task cannot be touched.
	createTaskText, isErr := callMCPTool(t, client, srv.URL+"/mcp", token, "solomast_create_task", map[string]any{
		"projectId": prjAllowed.Id,
		"title":     "Wire remote MCP gateway",
		"priority":  "high",
	})
	if isErr {
		t.Fatalf("solomast_create_task failed: %s", createTaskText)
	}
	var createdTask struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(createTaskText), &createdTask); err != nil || createdTask.ID == "" {
		t.Fatalf("decode created task: %v (%s)", err, createTaskText)
	}

	updateTaskText, isErr := callMCPTool(t, client, srv.URL+"/mcp", token, "solomast_update_task_status", map[string]any{
		"workItemId": createdTask.ID,
		"status":     "doing",
	})
	if isErr || !strings.Contains(updateTaskText, `"doing"`) {
		t.Fatalf("solomast_update_task_status unexpected result: err=%v body=%s", isErr, updateTaskText)
	}

	if _, isErr := callMCPTool(t, client, srv.URL+"/mcp", token, "solomast_update_task_status", map[string]any{
		"workItemId": personalTask.Id,
		"status":     "done",
	}); !isErr {
		t.Fatalf("expected personal task modification by external agent to be denied")
	}

	testAgentTaskChanges(t, client, srv.URL+"/mcp", token, prjAllowed.Id, createdTask.ID, personalTask.Id)
	testAgentDocuments(t, client, srv.URL, token, cookieHeader, wsID, prjAllowed.Id, prjSecret.Id, createdTask.ID, personalTask.Id)
	testAgentPlan(t, client, srv.URL, token, cookieHeader, wsID, prjAllowed.Id, prjSecret.Id, createdTask.ID, personalTask.Id)
	testAgentCollaboration(t, client, srv.URL, token, cookieHeader, wsID, prjAllowed.Id, prjSecret.Id, createdTask.ID, personalTask.Id)
	// 9. Report a handover and verify it mirrors into project memories.
	handoverText, isErr := callMCPTool(t, client, srv.URL+"/mcp", token, "solomast_report_progress", map[string]any{
		"projectId":    prjAllowed.Id,
		"status":       "handoff",
		"summary":      "MCP gateway implemented and verified.",
		"goal":         "Ship MCP support",
		"questions":    "Which clients are required?",
		"acceptance":   "All tests pass",
		"artifacts":    "internal/mcp/server.go",
		"handoverNote": "Ready to build frontend setup guide.",
		"branch":       "feat/m2b",
		"syncState":    "ahead",
	})
	if isErr || !strings.Contains(handoverText, `"memoryRecorded": true`) {
		t.Fatalf("solomast_report_progress failed: err=%v body=%s", isErr, handoverText)
	}

	second, failed := callMCPTool(t, client, srv.URL+"/mcp", token, "solomast_report_progress", map[string]any{
		"projectId": prjAllowed.Id, "status": "handoff", "summary": "Setup guide ready.", "syncState": "dirty",
	})
	if failed || !strings.Contains(second, `"memoryRecorded": true`) {
		t.Fatalf("second handoff failed: %s", second)
	}
	memURL := srv.URL + "/api/v1/workspaces/" + wsID + "/projects/" + prjAllowed.Id + "/memories"
	for _, kind := range []string{"decision", "note"} {
		resp := postJSON(t, client, memURL, cookieHeader, map[string]any{
			"kind": kind, "title": kind, "content": "Keep the setup guide in the repository.",
		})
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("create %s: status %d", kind, resp.StatusCode)
		}
	}
	memReq, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, memURL, nil)
	memReq.Header.Set("Cookie", cookieHeader)
	memResp, err := client.Do(memReq)
	if err != nil {
		t.Fatalf("get memories: %v", err)
	}
	defer func() { _ = memResp.Body.Close() }()
	var memList generated.ProjectMemoryListResponse
	decodeJSONBody(t, memResp.Body, &memList)
	rows := memList.Items
	if len(rows) != 4 {
		t.Fatalf("expected two handoffs and two manual entries, got %d", len(rows))
	}
	if rows[0].Kind != "note" || rows[1].Kind != "decision" ||
		!strings.Contains(rows[2].Content, "Setup guide ready") || !strings.Contains(rows[3].Content, "MCP gateway implemented") {
		t.Fatal("expected newest memories first, including both handoffs")
	}
	if rows[2].SourceType != "agent_report" || rows[2].SourceId == "" || rows[2].SourceId == rows[3].SourceId ||
		rows[2].Metadata["syncState"] != "dirty" || rows[3].Metadata["branch"] != "feat/m2b" {
		t.Fatal("handoffs must retain their own report and sync state")
	}
	if rows[3].Title != "Ship MCP support" || rows[3].Metadata["questions"] != "Which clients are required?" ||
		rows[3].Metadata["acceptance"] != "All tests pass" || !strings.Contains(rows[3].Content, "internal/mcp/server.go") {
		t.Fatal("structured handoff lost context")
	}
	testAgentMemories(t, client, srv.URL+"/mcp", memURL, cookieHeader, token, prjAllowed.Id, prjSecret.Id, issued.Agent.Id)
	// A burst of notes must not displace the current handoff from the bounded agent context.
	for range 14 {
		resp := postJSON(t, client, memURL, cookieHeader, map[string]any{
			"kind": "note", "title": "Follow-up", "content": "Updated reference.",
		})
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("create follow-up: status %d", resp.StatusCode)
		}
	}
	projectContext, failed := callMCPTool(t, client, srv.URL+"/mcp", token, "solomast_get_project_context", map[string]any{
		"projectId": prjAllowed.Id,
	})
	if failed || !strings.Contains(projectContext, rows[2].Id) || strings.Contains(projectContext, rows[3].Id) {
		t.Fatal("bounded project context must keep the latest handoff")
	}

	// 10. Revoke agent and verify immediate 401 on subsequent MCP request.
	revResp := postJSON(t, client, srv.URL+"/api/v1/workspaces/"+wsID+"/agents/"+issued.Agent.Id+"/revoke", cookieHeader, nil)
	_ = revResp.Body.Close()
	if revResp.StatusCode != http.StatusOK {
		t.Fatalf("revoke agent status = %d", revResp.StatusCode)
	}
	afterRevoke := callMCP(t, client, srv.URL+"/mcp", token, map[string]any{
		"jsonrpc": "2.0", "id": 9, "method": "ping",
	})
	_ = afterRevoke.Body.Close()
	if afterRevoke.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 after revocation, got %d", afterRevoke.StatusCode)
	}

	// 11. Read-only agent should only see read tools and be blocked from creating tasks.
	roResp := postJSON(t, client, srv.URL+"/api/v1/workspaces/"+wsID+"/agents", cookieHeader, map[string]any{
		"name":           "Read-Only Observer",
		"permissionMode": "read_only",
		"allProjects":    true,
	})
	defer func() { _ = roResp.Body.Close() }()
	var roIssued generated.ExternalAgentTokenResponse
	decodeJSONBody(t, roResp.Body, &roIssued)

	roToolsResp := callMCP(t, client, srv.URL+"/mcp", roIssued.Token, map[string]any{
		"jsonrpc": "2.0", "id": 10, "method": "tools/list",
	})
	defer func() { _ = roToolsResp.Body.Close() }()
	var roTools struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	decodeJSONBody(t, roToolsResp.Body, &roTools)
	if len(roTools.Result.Tools) != 7 {
		t.Fatalf("expected 7 read-only tools, got %d", len(roTools.Result.Tools))
	}
	testReadOnlyEnvironments(t, client, srv.URL, roIssued.Token, prjAllowed.Id)
	for _, tool := range []string{"solomast_change_config", "solomast_save_iteration", "solomast_save_milestone"} {
		if _, failed := callMCPTool(t, client, srv.URL+"/mcp", roIssued.Token, tool, map[string]any{"projectId": prjAllowed.Id, "title": "Read only"}); !failed {
			t.Fatal("read-only agent changed the project plan")
		}
	}
	if _, failed := callMCPTool(t, client, srv.URL+"/mcp", roIssued.Token, "solomast_save_document", map[string]any{"projectId": prjAllowed.Id, "path": "new.md", "markdown": "Test", "summary": "Invalid"}); !failed {
		t.Fatal("read-only agent must not create documents")
	}
	if _, failed := callMCPTool(t, client, srv.URL+"/mcp", roIssued.Token, "solomast_record_memory", map[string]any{
		"projectId": prjAllowed.Id, "kind": "note", "title": "Private note", "content": "Should fail",
	}); !failed {
		t.Fatal("read-only agent must not append memories")
	}
	if _, failed := callMCPTool(t, client, srv.URL+"/mcp", roIssued.Token, "solomast_update_task", map[string]any{"workItemId": createdTask.ID, "title": "Should fail"}); !failed {
		t.Fatal("read-only agent must not edit tasks")
	}
	if _, isErr := callMCPTool(t, client, srv.URL+"/mcp", roIssued.Token, "solomast_create_task", map[string]any{
		"projectId": prjAllowed.Id,
		"title":     "Should fail",
	}); !isErr {
		t.Fatalf("expected read-only agent to be blocked from creating tasks")
	}
}

func testAgentTaskChanges(t *testing.T, client *http.Client, endpoint, token, projectID, parent, personal string) {
	t.Helper()
	call := func(name string, args map[string]any, wantError bool) string {
		t.Helper()
		body, failed := callMCPTool(t, client, endpoint, token, name, args)
		if failed != wantError {
			t.Fatalf("%s failed=%v: %.450s", name, failed, body)
		}
		return body
	}
	child := call("solomast_create_task", map[string]any{
		"projectId": projectID, "parentId": parent, "kind": "bug", "title": "Retry on timeout", "criteria": "No duplicate records",
		"checklist": []map[string]any{{"title": "Tests", "done": false}}, "branch": "fix/retry", "dueDate": "2027-02-07",
	}, false)
	var task struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal([]byte(child), &task); err != nil || !strings.Contains(child, parent) {
		t.Fatalf("child without parent: %s", child)
	}
	result := call("solomast_update_task", map[string]any{
		"workItemId": task.ID, "title": "Retry once", "description": "Stop after first retry", "priority": "high", "status": "review",
		"dueDate": "", "tags": []string{"api"}, "checklist": []map[string]any{{"title": "Tests", "done": true}},
	}, false)
	for _, expected := range []string{parent, "No duplicate records", "fix/retry", "Retry once", "Stop after first retry", "review", "high", "api", `"done": true`} {
		if !strings.Contains(result, expected) || strings.Contains(result, "2027-02-07") {
			t.Fatalf("incomplete update: %s", result)
		}
	}
	for _, args := range []map[string]any{
		{"workItemId": parent, "parentId": task.ID}, {"workItemId": parent, "parentId": parent},
		{"workItemId": task.ID, "parentId": personal}, {"workItemId": personal, "title": "Private change"},
		{"workItemId": task.ID, "agentId": "spoof", "title": "Changed"}, {"workItemId": task.ID, "status": "inbox"},
		{"workItemId": task.ID, "dueDate": "bad"}, {"workItemId": task.ID, "kind": "invalid"}, {"workItemId": task.ID},
	} {
		call("solomast_update_task", args, true)
	}
	result = call("solomast_get_project_context", map[string]any{"projectId": projectID}, false)
	if !strings.Contains(result, "Retry once") || !strings.Contains(result, "No duplicate records") || strings.Contains(result, personal) {
		t.Fatalf("unexpected task context: %.500s", result)
	}
	result = call("solomast_update_task", map[string]any{"workItemId": task.ID, "parentId": "", "branch": "", "checklist": []any{}}, false)
	if strings.Contains(result, parent) || strings.Contains(result, "fix/retry") || strings.Contains(result, "Tests") {
		t.Fatalf("cannot clear fields: %s", result)
	}
}

func testAgentMemories(t *testing.T, client *http.Client, endpoint, memURL, cookie, token, projectID, deniedID, agentID string) {
	t.Helper()
	for _, tc := range []struct {
		project, kind, outcome string
		fail                   bool
	}{
		{deniedID, "note", "", true},
		{projectID, "idea_origin", "", true},
		{projectID, "decision", "unknown", true},
		{projectID, "decision", "deferred", false},
		{projectID, "note", "", false},
	} {
		text, failed := callMCPTool(t, client, endpoint, token, "solomast_record_memory", map[string]any{
			"projectId": tc.project, "kind": tc.kind, "title": "Export limits", "content": "Review after profiling.", "outcome": tc.outcome,
		})
		if failed != tc.fail {
			t.Fatalf("record %s: error=%v result=%s", tc.kind, failed, text)
		}
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, memURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Cookie", cookie)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	var result generated.ProjectMemoryListResponse
	decodeJSONBody(t, resp.Body, &result)
	rows := result.Items
	if len(rows) != 6 || rows[0].Kind != "note" || rows[1].Kind != "decision" || rows[1].Metadata["outcome"] != "deferred" || !rows[3].Confirmed {
		t.Fatal("agent memories must append to the existing history")
	}
	for _, row := range rows[:2] {
		if row.SourceType != "agent" || row.Metadata["agentId"] != agentID || row.Confirmed {
			t.Fatal("agent writes must be attributed and cannot claim human confirmation")
		}
	}
}

func postJSON(t *testing.T, client *http.Client, url, cookie string, body any) *http.Response {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode json: %v", err)
		}
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, url, &buf)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("POST %s: %v", url, err)
	}
	return resp
}

func callMCP(t *testing.T, client *http.Client, url, bearer string, body any) *http.Response {
	t.Helper()
	var buf bytes.Buffer
	if err := json.NewEncoder(&buf).Encode(body); err != nil {
		t.Fatalf("encode mcp json: %v", err)
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, url, &buf)
	if err != nil {
		t.Fatalf("new mcp request: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("POST /mcp: %v", err)
	}
	return resp
}

func callMCPTool(t *testing.T, client *http.Client, url, token, toolName string, args map[string]any) (string, bool) {
	t.Helper()
	resp := callMCP(t, client, url, token, map[string]any{
		"jsonrpc": "2.0",
		"id":      42,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      toolName,
			"arguments": args,
		},
	})
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("tool %s http status = %d", toolName, resp.StatusCode)
	}
	var env struct {
		Result struct {
			IsError bool `json:"isError"`
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
		} `json:"result"`
		Error *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	decodeJSONBody(t, resp.Body, &env)
	if env.Error != nil {
		return env.Error.Message, true
	}
	if len(env.Result.Content) == 0 {
		return "", env.Result.IsError
	}
	return env.Result.Content[0].Text, env.Result.IsError
}

func createTestProject(t *testing.T, client *http.Client, baseURL, cookie, wsID, name string) generated.Project {
	t.Helper()
	resp := postJSON(t, client, baseURL+"/api/v1/workspaces/"+wsID+"/projects", cookie, map[string]any{
		"name":  name,
		"stage": "building",
	})
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create project %q status = %d", name, resp.StatusCode)
	}
	var prj generated.Project
	decodeJSONBody(t, resp.Body, &prj)
	return prj
}

func decodeJSONBody(t *testing.T, r io.Reader, dst any) {
	t.Helper()
	if err := json.NewDecoder(r).Decode(dst); err != nil {
		t.Fatalf("decode json: %v", err)
	}
}

func testConfigApproval(t *testing.T, client *http.Client, url, token, ws, cookie, p, denied string) {
	t.Helper()
	run := func(tool string, args map[string]any, wantError bool) string {
		t.Helper()
		text, failed := callMCPTool(t, client, url+"/mcp", token, tool, args)
		if failed != wantError {
			t.Fatal(text)
		}
		return text
	}
	run("solomast_read_configs", map[string]any{"projectId": denied}, true)
	args := map[string]any{"projectId": p, "action": "preview", "name": "LOG_LEVEL", "format": "variable", "content": "info", "baseRevision": 0}
	var plan generated.ConfigPreview
	decodeJSON(t, []byte(run("solomast_change_config", args, false)), &plan)
	if !plan.Approval || plan.Preview == "" {
		t.Fatal(plan)
	}
	args["action"] = "publish"
	args["preview"] = plan.Preview
	decodeJSON(t, []byte(run("solomast_change_config", args, false)), &plan)
	if plan.State != "pending" {
		t.Fatal(plan)
	}
	var idx generated.ConfigIndex
	read := func() {
		decodeJSON(t, []byte(run("solomast_read_configs", map[string]any{"projectId": p}, false)), &idx)
	}
	read()
	if len(idx.Pending) != 1 || len(idx.Entries) != 0 {
		t.Fatal("proposal leaked into published values")
	}
	c := generated.ConfigChange{Action: "preview", Entry: idx.Pending[0].Entry, ReviewId: idx.Pending[0].Id}
	for _, action := range []string{"preview", "publish"} {
		c.Action = action
		resp := postJSON(t, client, url+"/api/v1/workspaces/"+ws+"/configurations", cookie, c)
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != 200 {
			t.Fatal(action, resp.StatusCode)
		}
		decodeJSONBody(t, resp.Body, &plan)
		c.Preview = plan.Preview
	}
	read()
	if len(idx.Pending) != 0 || len(idx.Entries) != 1 || idx.Entries[0].Reviewer == "" {
		t.Fatal(idx)
	}
}
