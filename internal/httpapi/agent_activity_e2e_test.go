package httpapi_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"solomast/internal/httpapi/generated"
)

func testAgentCollaboration(t *testing.T, client *http.Client, base, token, cookie, workspace, project, other, task, personal string) {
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
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, base+"/api/v1/workspaces/"+workspace+"/projects/"+path+"/agent-activity", nil)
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
			t.Fatalf("read agent activity: %d", resp.StatusCode)
		}
		decodeJSONBody(t, resp.Body, out)
	}
	for _, args := range []map[string]any{
		{"workItemId": personal}, {"dependsOn": []string{personal}}, {"workItemId": task, "dependsOn": []string{task}},
		{"projectId": other}, {"projectId": "", "workItemId": task}, {"files": []string{"../unsafe"}},
		{"files": []string{"/Users/private/file"}}, {"files": []string{"C:\\private\\path"}},
	} {
		args["summary"] = "invalid scope"
		call("report_progress", args, true)
	}
	var dep struct{ ID string }
	if err := json.Unmarshal([]byte(call("create_task", map[string]any{"title": "Prepare interface"}, false)), &dep); err != nil || dep.ID == "" {
		t.Fatal("create dependency")
	}
	call("report_progress", map[string]any{"summary": "Ship report", "workItemId": task, "dependsOn": []string{dep.ID},
		"files": []string{"./src/file.go", "src/file.go"}, "artifacts": "commit 123", "branch": "feature"}, false)
	call("report_progress", map[string]any{"projectId": "", "summary": "Unrelated workspace update"}, false)
	var activity generated.ProjectAgentActivity
	get(project, &activity)
	if len(activity.Agents) != 1 || len(activity.Reports) != 1 || activity.Agents[0].LatestReport == nil || activity.Agents[0].LatestReport.Id != activity.Reports[0].Id {
		t.Fatal("expected one project report, unaffected by newer workspace activity")
	}
	r := activity.Reports[0]
	if r.WorkItemId == nil || *r.WorkItemId != task || r.Files == nil || len(*r.Files) != 1 || (*r.Files)[0] != "src/file.go" ||
		r.DependsOn == nil || len(*r.DependsOn) != 1 || (*r.DependsOn)[0] != dep.ID || r.Artifacts == nil || *r.Artifacts != "commit 123" {
		t.Fatalf("missing task or delivery scope: %+v", r)
	}
	var otherActivity generated.ProjectAgentActivity
	get(other, &otherActivity)
	if len(otherActivity.Reports) != 0 || len(otherActivity.Agents) != 1 || otherActivity.Agents[0].LatestReport != nil {
		t.Fatal("another project's latest report leaked")
	}
	ctx := call("get_project_context", map[string]any{}, false)
	if !strings.Contains(ctx, "recentReports") || !strings.Contains(ctx, "Mac Studio") || !strings.Contains(ctx, "Ship report") || strings.Contains(ctx, "Unrelated workspace update") {
		t.Fatal("project context did not isolate recent reports")
	}
}
