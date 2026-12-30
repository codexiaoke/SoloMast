package httpapi_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/go-cmp/cmp"

	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/id"
)

func testAgentPlan(t *testing.T, client *http.Client, base, token, cookie, workspace, project, other, task, personal string) {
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
	read := func() generated.ProjectPlan {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, base+"/api/v1/workspaces/"+workspace+"/projects/"+project+"/iterations", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Cookie", cookie)
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("plan response: %d", resp.StatusCode)
		}
		var plan generated.ProjectPlan
		decodeJSONBody(t, resp.Body, &plan)
		return plan
	}
	if p := read(); len(p.Iterations) != 0 || len(p.Milestones) != 0 {
		t.Fatal("unexpected seed data")
	}
	call("read_iterations", map[string]any{"projectId": other}, true)
	call("save_iteration", map[string]any{"projectId": other, "title": "Secret"}, true)
	call("save_milestone", map[string]any{"title": "Foreign", "iterationId": id.NewIteration()}, true)
	for _, args := range []map[string]any{
		{"agentName": "Forged"}, {"status": "fake"}, {"workItemIds": []string{personal}}, {"workItemIds": []string{task, task}},
		{"startDate": "2026-05-05", "targetDate": "2026-04-15"}, {"targetDate": "2026-02-29"},
	} {
		args["title"] = "Invalid"
		call("save_iteration", args, true)
	}
	create := map[string]any{"title": "First", "goal": "Ship API", "status": "active", "workItemIds": []string{task}, "blocker": "Pending review"}
	var iteration generated.ProjectIteration
	if err := json.Unmarshal([]byte(call("save_iteration", create, false)), &iteration); err != nil || iteration.Version != 1 || iteration.AgentId == "" {
		t.Fatalf("create: %+v %v", iteration, err)
	}
	call("save_iteration", create, true)
	call("save_iteration", map[string]any{"title": "Parallel", "status": "active"}, false)
	call("save_milestone", map[string]any{"title": "Global"}, false)
	var checkpoint generated.ProjectMilestone
	if err := json.Unmarshal([]byte(call("save_milestone", map[string]any{"iterationId": iteration.Id, "title": "Acceptance", "status": "active", "targetDate": "2026-04-01"}, false)), &checkpoint); err != nil {
		t.Fatal(err)
	}
	update := map[string]any{"milestoneId": checkpoint.Id, "baseVersion": 1, "status": "reached", "result": "Verified"}
	call("save_milestone", update, true)
	update["reachedOn"] = "2026-03-30"
	call("save_milestone", update, false)
	call("save_milestone", update, true)
	patch := map[string]any{"iterationId": iteration.Id, "baseVersion": 1, "blocker": "", "delivery": "API complete"}
	call("save_iteration", patch, false)
	call("save_iteration", patch, true)
	p := read()
	if len(p.Iterations) != 2 || len(p.Milestones) != 2 || p.Milestones[0].IterationId != iteration.Id || p.Milestones[0].Version != 2 || p.Milestones[0].Result != "Verified" {
		t.Fatalf("plan: %+v", p)
	}
	first := p.Iterations[0]
	if first.Goal != "Ship API" || first.Blocker != "" || first.Delivery == "" || first.Acceptance != "" || len(first.Releases) != 0 || first.Version != 2 {
		t.Fatalf("unintended changes: %+v", first)
	}
	report := map[string]any{"iterationId": iteration.Id, "baseVersion": 2, "release": map[string]any{"version": "v1", "channel": "Web", "publishedOn": "2026-04-01", "workItemIds": []string{task}}}
	call("save_iteration", report, true)
	if _, fail := callMCPTool(t, client, base+"/mcp", token, "solomast_update_task_status", map[string]any{"workItemId": task, "status": "done"}); fail {
		t.Fatal("complete task")
	}
	call("save_iteration", report, false)
	report["baseVersion"] = 3
	call("save_iteration", report, true)
	call("save_iteration", map[string]any{"iterationId": iteration.Id, "baseVersion": 3, "workItemIds": []string{}, "acceptance": "Accepted"}, false)
	p = read()
	if len(p.Iterations[0].Releases) != 1 || len(p.Iterations[0].Releases[0].Items) != 1 || p.Iterations[0].Releases[0].Items[0].Id != task || len(p.Iterations[0].WorkItemIds) != 0 {
		t.Fatal("lost released task snapshot")
	}
	var agentPlan generated.ProjectPlan
	if err := json.Unmarshal([]byte(call("read_iterations", map[string]any{}, false)), &agentPlan); err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(p, agentPlan); diff != "" {
		t.Fatalf("panel / MCP mismatch: %s", diff)
	}
	testAgentEnvironments(t, client, base+"/api/v1/workspaces/"+workspace+"/projects/"+project+"/environments", cookie, call, other, task, personal, first.Id, checkpoint.Id)
}
