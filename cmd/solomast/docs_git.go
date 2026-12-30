package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"solomast/internal/projects"
)

type gitDocs struct{ origin, head string }
type gitDocFile struct{ path, blob string }

func gitOutput(ctx context.Context, limit int64, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...) //nolint:gosec // G204: fixed Git plumbing commands use locally resolved object IDs without a shell.
	cmd.Env = append(os.Environ(), "GIT_NO_LAZY_FETCH=1", "GIT_TERMINAL_PROMPT=0", "GIT_NO_REPLACE_OBJECTS=1")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	if err = cmd.Start(); err != nil {
		return "", err
	}
	data, readErr := io.ReadAll(io.LimitReader(stdout, limit+1))
	if readErr != nil || int64(len(data)) > limit {
		cancel()
	}
	err = cmd.Wait()
	if readErr != nil {
		return "", readErr
	}
	if int64(len(data)) > limit {
		return "", fmt.Errorf("git output exceeds %d bytes", limit)
	}
	if err != nil {
		return "", fmt.Errorf("git %s: %w", args[0], err)
	}
	if !utf8.Valid(data) {
		return "", errors.New("expected UTF-8 Git content")
	}
	return string(data), nil
}

func gitRepository(ctx context.Context) (gitDocs, error) {
	var repo gitDocs
	raw, err := gitOutput(ctx, 4096, "remote", "get-url", "origin")
	if err != nil {
		return repo, err
	}
	repo.origin = projects.NormalizeLocator(projects.ProjectSourceGitRepo, raw)
	if repo.origin == "" || strings.ContainsAny(repo.origin, "@?#") {
		return repo, errors.New("origin must not contain credentials")
	}
	sha, err := gitOutput(ctx, 128, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return repo, err
	}
	repo.head = strings.TrimSpace(sha)
	return repo, nil
}

func (r gitDocs) registered(repos []string) bool { return slices.Contains(repos, r.origin) }
func (r gitDocs) descendsFrom(ctx context.Context, old string) bool {
	if len(old) != 40 && len(old) != 64 || strings.Trim(old, "0123456789abcdef") != "" {
		return false
	}
	_, err := gitOutput(ctx, 128, "merge-base", "--is-ancestor", old, r.head)
	return err == nil
}

func trackedDoc(name string) bool {
	return name == "README.md" || (strings.HasPrefix(name, "docs/") && strings.EqualFold(path.Ext(name), ".md"))
}

func (r gitDocs) files(ctx context.Context) ([]gitDocFile, error) {
	// Read immutable blobs directly. Symlinks, submodules and uncommitted or untracked files are excluded.
	raw, err := gitOutput(ctx, 16<<20, "ls-tree", "-rz", "--full-tree", r.head)
	if err != nil {
		return nil, err
	}
	var files []gitDocFile
	for entry := range strings.SplitSeq(raw, "\x00") {
		header, name, ok := strings.Cut(entry, "\t")
		if !ok || !trackedDoc(name) {
			continue
		}
		fields := strings.Fields(header)
		if len(fields) != 3 || fields[1] != "blob" || !strings.HasPrefix(fields[0], "100") {
			continue
		}
		files = append(files, gitDocFile{path: name, blob: fields[2]})
	}
	return files, nil
}

func (r gitDocs) change(ctx context.Context, file gitDocFile, old projects.DocumentHeader) (map[string]any, error) {
	args := map[string]any{"path": file.path, "repository": r.origin, "commit": r.head, "summary": "Git " + r.head[:12]}
	if old.ID != "" {
		if old.Commit == r.head {
			return nil, nil
		}
		before, err := gitOutput(ctx, 128, "rev-parse", "--verify", old.Commit+":"+file.path)
		if err != nil && old.Status != "archived" {
			return nil, err
		}
		if strings.TrimSpace(before) == file.blob {
			return nil, nil
		}
		args["documentId"], args["baseVersion"] = old.ID, old.Version
		if old.Status == "archived" {
			args["status"] = "draft"
		}
	} else {
		args["category"] = docCategory(file.path)
	}
	body, err := gitOutput(ctx, 768<<10, "cat-file", "blob", file.blob)
	if err != nil {
		return nil, err
	}
	args["markdown"] = body
	args["title"] = strings.TrimSuffix(path.Base(file.path), path.Ext(file.path))
	for line := range strings.SplitSeq(body, "\n") {
		if strings.HasPrefix(line, "# ") {
			args["title"] = strings.TrimSpace(line[2:])
			break
		}
		if strings.TrimSpace(line) != "" {
			break
		}
	}
	return args, nil
}

func docCategory(name string) string {
	base := strings.ToLower(path.Base(name))
	for _, group := range []struct {
		label string
		keys  []string
	}{
		{"产品需求", []string{"prd", "需求", "产品"}}, {"数据库设计", []string{"数据库", "schema"}},
		{"接口文档", []string{"api", "接口"}}, {"UI 设计", []string{"design.md", "界面"}},
		{"技术设计", []string{"架构", "技术", "设计"}}, {"开发计划", []string{"计划", "plan"}},
		{"测试文档", []string{"测试", "test"}}, {"部署运维", []string{"部署", "运维", "deploy"}},
	} {
		for _, key := range group.keys {
			if strings.Contains(base, key) {
				return group.label
			}
		}
	}
	return "其他文档"
}
