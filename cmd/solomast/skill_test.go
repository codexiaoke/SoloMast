package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"solomast/internal/platform/id"
)

func TestSkillGuideAndAutoSymlinkSync(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	cfgDir := filepath.Join(home, ".config", "solomast")
	t.Setenv("SOLOMAST_CONFIG_DIR", cfgDir)
	skillDir := filepath.Join(home, ".local", "share", "solomast", "skill")
	t.Setenv("SOLOMAST_SKILL_DIR", skillDir)

	// Prepare detected agent home roots.
	for _, rel := range []string{".codex", ".claude", ".gemini/config", ".gemini/antigravity-cli"} {
		if err := os.MkdirAll(filepath.Join(home, rel), 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", rel, err)
		}
	}

	var out bytes.Buffer
	if err := syncAgentSkills(&out); err != nil {
		t.Fatalf("syncAgentSkills: %v", err)
	}
	if !strings.Contains(out.String(), "synced to 4 detected agent(s)") {
		t.Fatalf("unexpected sync output: %s", out.String())
	}

	for _, rel := range []string{
		".codex/skills/solomast/SKILL.md",
		".claude/skills/solomast/SKILL.md",
		".gemini/config/skills/solomast/SKILL.md",
		".gemini/antigravity-cli/skills/solomast/SKILL.md",
	} {
		data, err := os.ReadFile(filepath.Join(home, rel))
		if err != nil {
			t.Fatalf("expected linked skill %s: %v", rel, err)
		}
		if !strings.Contains(string(data), "solomast skill") {
			t.Fatalf("skill %s missing bootstrap command", rel)
		}
	}

	// Cursor was not installed, so it must not be created unprompted.
	if _, err := os.Stat(filepath.Join(home, ".cursor")); !os.IsNotExist(err) {
		t.Fatalf("expected uninstalled .cursor dir to remain absent")
	}

	// Bind a project directory and verify `solomast skill` injects the bound project ID.
	projDir := filepath.Join(home, "code", "demo")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatalf("mkdir proj: %v", err)
	}
	projID := id.NewProject().String()
	if err := saveProjectBinding(projectBinding{
		ProjectID:     projID,
		ProjectName:   "DemoProject",
		DirectoryPath: projDir,
	}); err != nil {
		t.Fatalf("saveProjectBinding: %v", err)
	}

	t.Chdir(projDir)
	out.Reset()
	if err := runSkill(&out); err != nil {
		t.Fatalf("runSkill: %v", err)
	}
	text := out.String()
	if !strings.Contains(text, projID) || !strings.Contains(text, "[solomast:skill] end of guide") {
		t.Fatalf("unexpected skill guide output:\n%s", text)
	}
}
