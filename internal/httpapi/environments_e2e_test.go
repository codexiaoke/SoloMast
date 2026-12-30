package httpapi_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"solomast/internal/httpapi/generated"
	"solomast/internal/platform/id"
)

func testAgentEnvironments(t *testing.T, client *http.Client, endpoint, cookie string, call func(string, map[string]any, bool) string, other, task, personal, iteration, milestone string) {
	t.Helper()
	read := func(query string) generated.ProjectEnvironments {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, endpoint+query, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Cookie", cookie)
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		if res.StatusCode != http.StatusOK {
			t.Fatalf("environments response: %d", res.StatusCode)
		}
		var data generated.ProjectEnvironments
		decodeJSONBody(t, res.Body, &data)
		return data
	}
	if data := read(""); len(data.Services) != 0 || len(data.Deployments) != 0 || data.HasMore {
		t.Fatal("unexpected initial inventory")
	}
	now := time.Now().UTC().Truncate(time.Second)
	call("read_environments", map[string]any{"projectId": other}, true)
	call("read_environments", map[string]any{"offset": -1}, true)
	create := map[string]any{"environment": "production", "service": "backend", "device": "server", "url": "https://example.org", "port": 8080, "currentVersion": "v1", "commit": "32ab123", "health": "healthy", "checkedAt": now.Add(-time.Hour)}
	for _, patch := range []map[string]any{
		{"projectId": other}, {"agentId": "forged"}, {"health": "unknown"}, {"checkedAt": nil}, {"port": 65536},
		{"url": "https://user:secret@example.org"}, {"url": "javascript:alert(0)"}, {"url": "https://example.org:70000"}, {"url": "https://example.org/?token=secret"}, {"repository": "https://user:secret@host"},
	} {
		data := maps.Clone(create)
		maps.Copy(data, patch)
		call("save_environment", data, true)
	}
	var v generated.EnvironmentService
	if err := json.Unmarshal([]byte(call("save_environment", create, false)), &v); err != nil || v.Revision != 1 || v.AgentId == "" || v.CheckedBy != v.AgentName {
		t.Fatalf("service: %+v %v", v, err)
	}
	call("save_environment", create, true)
	call("save_environment", map[string]any{"serviceId": v.Id, "baseVersion": 1, "health": "healthy", "checkedAt": now.Add(-2 * time.Hour)}, true)
	report := map[string]any{"serviceId": v.Id, "baseVersion": 1, "action": "deploy", "result": "failed", "targetVersion": "v2", "failureReason": "build failed", "occurredAt": now.Add(-3 * time.Minute)}
	for _, patch := range []map[string]any{
		{"source": "solomast"}, {"agentName": "forged"}, {"projectId": other}, {"result": "succeeded"}, {"failureReason": ""}, {"serviceId": id.NewEnvironmentService()},
		{"occurredAt": now.Add(time.Hour)}, {"workItemIds": []string{personal}}, {"workItemIds": []string{task, task}}, {"iterationId": id.NewIteration()}, {"milestoneId": id.NewMilestone()},
	} {
		data := maps.Clone(report)
		maps.Copy(data, patch)
		call("record_deployment", data, true)
	}
	call("record_deployment", report, false)
	call("record_deployment", report, true)
	data := read("")
	if len(data.Deployments) != 1 || len(data.Services) != 1 || data.Services[0].Revision != 2 || data.Services[0].CurrentVersion != "v1" || data.Services[0].Commit != "32ab123" || data.Services[0].LastResult != "failed" || data.Deployments[0].FailureReason != "build failed" {
		t.Fatalf("failed attempt changed running version: %+v", data)
	}
	delete(report, "failureReason")
	report["baseVersion"], report["result"], report["occurredAt"] = 2, "succeeded", now.Add(-4*time.Minute)
	call("record_deployment", report, true)
	report["occurredAt"], report["workItemIds"], report["milestoneId"] = now.Add(-2*time.Minute), []string{task}, milestone
	call("record_deployment", report, false)
	data = read("")
	s := data.Services[0]
	record := data.Deployments[0]
	if s.CurrentVersion != "v2" || s.Commit != "" || s.Health != "unknown" || s.CheckedAt != nil || s.CheckedBy != "" || record.FromVersion != "v1" || record.Source != "agent" || record.AgentId != v.AgentId {
		t.Fatalf("invalid release: %+v", data)
	}
	if record.Snapshot.IterationId != iteration || record.Snapshot.IterationTitle != "First" || record.Snapshot.MilestoneTitle != "Acceptance" || len(record.Snapshot.Items) != 1 || record.Snapshot.Items[0].Title == "" {
		t.Fatalf("snapshot: %+v", record)
	}
	call("record_deployment", map[string]any{"serviceId": v.Id, "baseVersion": 3, "action": "rollback", "result": "succeeded", "targetVersion": "v1", "commit": "32ab123", "occurredAt": now.Add(-time.Minute), "health": "healthy", "checkedAt": now}, false)
	data = read("")
	s = data.Services[0]
	if s.CurrentVersion != "v1" || s.Health != "healthy" || s.CheckedAt == nil || s.LastAction != "rollback" || len(data.Deployments) != 3 || data.Deployments[0].FromVersion != "v2" {
		t.Fatalf("rollback: %+v", data)
	}
	edit := map[string]any{"serviceId": v.Id, "baseVersion": 4, "device": "new server"}
	call("save_environment", edit, false)
	call("save_environment", edit, true)
	data = read("")
	if data.Services[0].Health != "unknown" || data.Services[0].Device != "new server" || data.Deployments[0].Snapshot.Device != "server" || data.Services[0].Port != 8080 {
		t.Fatal("patch damaged snapshot or retained old health")
	}
	var second generated.EnvironmentService
	if err := json.Unmarshal([]byte(call("save_environment", map[string]any{"environment": "test", "service": "backend"}, false)), &second); err != nil {
		t.Fatal(err)
	}
	if filtered := read("?serviceId=" + second.Id); len(filtered.Services) != 2 || len(filtered.Deployments) != 0 {
		t.Fatal("invalid history filter")
	}
	var agent generated.ProjectEnvironments
	if err := json.Unmarshal([]byte(call("read_environments", map[string]any{"serviceId": v.Id, "offset": 1}, false)), &agent); err != nil {
		t.Fatal(err)
	}
	if diff := cmp.Diff(read("?serviceId="+v.Id+"&offset=1"), agent); diff != "" || len(agent.Deployments) != 2 {
		t.Fatalf("agent history mismatch: %s", diff)
	}
}

func testReadOnlyEnvironments(t *testing.T, client *http.Client, base, token, project string) {
	t.Helper()
	data, failed := callMCPTool(t, client, base+"/mcp", token, "solomast_read_environments", map[string]any{"projectId": project})
	var state generated.ProjectEnvironments
	if failed || json.Unmarshal([]byte(data), &state) != nil || len(state.Services) == 0 {
		t.Fatal("read-only agent could not read inventory")
	}
	v := state.Services[0]
	for name, args := range map[string]map[string]any{
		"save_environment":  {"environment": "production", "service": "web"},
		"record_deployment": {"serviceId": v.Id, "baseVersion": v.Revision, "action": "deploy", "result": "succeeded", "occurredAt": time.Now().UTC(), "targetVersion": "v3"},
	} {
		args["projectId"] = project
		if _, denied := callMCPTool(t, client, base+"/mcp", token, "solomast_"+name, args); !denied {
			t.Fatalf("read-only agent could call %s", name)
		}
	}
}
