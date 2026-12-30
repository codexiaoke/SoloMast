package gitlocal

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"solomast/internal/delivery"
	"solomast/internal/platform/id"
)

func TestCrossPRControlIdentities(t *testing.T) {
	t.Parallel()
	target := delivery.Repository{ID: id.NewRepository(), WorkspaceID: id.NewWorkspace().String()}
	actor := id.NewUser().String()
	p := delivery.PullRequest{ID: id.NewPullRequest(), AuthorID: id.NewUser().String(), SourceRepositoryID: id.NewRepository(),
		SourceWorkspaceID: id.NewWorkspace().String(), SourceBranch: "topic", TargetBranch: "main", ConfirmPublicContribution: true}
	client := New("test")
	base := "/v1/repos/" + target.WorkspaceID + "/" + target.ID + "/cross-prs/" + p.ID + "/"
	client.client.Transport = roundTripFunc(func(req *http.Request) *http.Response {
		response := `{"resultOid":"ok"}`
		switch req.URL.Path {
		case base + "merge":
			defer func() { _ = req.Body.Close() }()
			var in CrossPRRequest
			if err := json.NewDecoder(req.Body).Decode(&in); err != nil || in.Merge == nil || in.ActorID != actor || in.AuthorID != p.AuthorID ||
				in.SourceWorkspaceID != p.SourceWorkspaceID || in.SourceRepositoryID != p.SourceRepositoryID || !in.ConfirmPublicContribution {
				t.Fatalf("lost source or actor: %+v %v", in, err)
			}
		case base + "diff":
			if req.Method != "GET" || req.URL.Query().Get("path") != "a + b" || req.URL.Query().Get("base") != "base" || req.URL.Query().Get("head") != "head" {
				t.Fatal(req.URL)
			}
			response = `{"threeDot":true}`
		default:
			t.Fatal(req.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(response))}
	})
	result, err := client.MergeCrossRepoPR(t.Context(), target, p, actor, delivery.MergeRequest{Strategy: delivery.MergeRebase})
	if err != nil || result.ResultOID != "ok" {
		t.Fatal(result, err)
	}
	diff, err := client.CompareCrossRepoPRSnapshot(t.Context(), target, p.ID, delivery.CompareOptions{Base: "base", Head: "head", Path: "a + b"})
	if err != nil || !diff.ThreeDot {
		t.Fatal(diff, err)
	}
}
