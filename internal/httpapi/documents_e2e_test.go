package httpapi_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"solomast/internal/httpapi/generated"
)

func testAgentDocuments(t *testing.T, client *http.Client, base, token, cookie, workspace, project, other, task, personal string) {
	t.Helper()
	call := func(tool string, args map[string]any, fail bool) string {
		t.Helper()
		if _, ok := args["projectId"]; !ok {
			args["projectId"] = project
		}
		data, failed := callMCPTool(t, client, base+"/mcp", token, "solomast_"+tool, args)
		if failed != fail {
			t.Fatalf("%s failure=%v: %.300s", tool, failed, data)
		}
		return data
	}
	get := func(path string, out any) {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, base+"/api/v1/workspaces/"+workspace+"/projects/"+project+"/documents"+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Cookie", cookie)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != 200 {
			t.Fatalf("read document: %d", resp.StatusCode)
		}
		decodeJSONBody(t, resp.Body, out)
	}
	create := map[string]any{"path": "docs/refunds.md", "summary": "Initial discussion", "markdown": "# Refunds\n\n## Chargebacks\n\nEarly choice",
		"sections": []map[string]any{{"line": 3, "status": "discussion", "workItemIds": []string{task}}}}
	var row generated.DocumentHeader
	if err := json.Unmarshal([]byte(call("save_document", create, false)), &row); err != nil || row.Version != 1 || row.AgentId == "" {
		t.Fatalf("new document: %+v %v", row, err)
	}
	call("save_document", create, true)
	call("read_documents", map[string]any{"projectId": other}, true)
	call("save_document", map[string]any{"path": "docs/wrong.md", "markdown": "# Wrong", "repository": "invalid.git", "commit": strings.Repeat("a", 40), "summary": "Wrong repo"}, true)
	for _, patch := range []map[string]any{
		{"baseVersion": 0}, {"status": "confirmed"}, {"agentName": "Forged"}, {"workItemIds": []string{personal}},
		{"sections": []map[string]any{{"line": 2, "status": "draft"}}},
	} {
		patch["documentId"] = row.Id
		patch["summary"] = "Invalid"
		if _, ok := patch["baseVersion"]; !ok {
			patch["baseVersion"] = 1
		}
		call("save_document", patch, true)
	}
	var review generated.DocumentReview
	raw := call("review_document", map[string]any{"documentId": row.Id, "version": 1, "line": 3, "body": "Specify grace period"}, false)
	if err := json.Unmarshal([]byte(raw), &review); err != nil || review.Id == "" {
		t.Fatal("missing review")
	}
	call("save_document", map[string]any{"documentId": row.Id, "baseVersion": 1, "summary": "New period", "markdown": "# Refunds\nSeven days", "workItemIds": []string{task}}, false)
	call("save_document", map[string]any{"documentId": row.Id, "baseVersion": 1, "summary": "Stale change", "markdown": "Incorrect"}, true)
	for _, v := range []int{2, 1} {
		call("review_document", map[string]any{"documentId": row.Id, "version": v, "reviewId": review.Id, "status": "accepted", "resolution": "Developer agreed to seven days"}, v != 1)
	}
	var list generated.DocumentList
	get("?q=early", &list)
	if len(list.Items) != 0 {
		t.Fatal("superseded content matched current search")
	}
	get("?q=seven", &list)
	if len(list.Items) != 1 || list.Items[0].Version != 2 {
		t.Fatal("missing current version")
	}
	var detail generated.DocumentDetail
	get("/"+row.Id+"?version=1", &detail)
	if !strings.Contains(detail.Markdown, "Early choice") || len(detail.History) != 2 || len(detail.Sections) != 1 || len(detail.Reviews) != 1 || detail.Reviews[0].Status != "accepted" || detail.Reviews[0].Version != 1 {
		t.Fatalf("incorrect history: %+v", detail)
	}
	get("/"+row.Id, &detail)
	if len(detail.Sections) != 0 || detail.Info.Version != 2 || len(detail.Info.WorkItemIds) != 1 {
		t.Fatal("stale section or missing work link")
	}
}
