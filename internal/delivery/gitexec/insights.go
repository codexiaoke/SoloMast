package gitexec

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"math"
	"path"
	"slices"
	"strconv"
	"strings"

	"solomast/internal/delivery"
)

const (
	maxInsightTreeBytes   = 16 << 20
	maxInsightCommitCount = 10000
	maxInsightLogCommits  = 500
	maxInsightTopLangs    = 6
	maxInsightTopAuthors  = 12
	maxLicensePeekBytes   = 4 << 10
)

type langDef struct {
	name    string
	color   string
	nonCode bool
}

var extLanguages = map[string]langDef{
	".go":     {name: "Go", color: "#00ADD8"},
	".ts":     {name: "TypeScript", color: "#3178C6"},
	".tsx":    {name: "TypeScript", color: "#3178C6"},
	".mts":    {name: "TypeScript", color: "#3178C6"},
	".cts":    {name: "TypeScript", color: "#3178C6"},
	".js":     {name: "JavaScript", color: "#F1E05A"},
	".jsx":    {name: "JavaScript", color: "#F1E05A"},
	".mjs":    {name: "JavaScript", color: "#F1E05A"},
	".cjs":    {name: "JavaScript", color: "#F1E05A"},
	".css":    {name: "CSS", color: "#663399"},
	".scss":   {name: "SCSS", color: "#C6538C"},
	".less":   {name: "Less", color: "#1D365D"},
	".html":   {name: "HTML", color: "#E34C26"},
	".htm":    {name: "HTML", color: "#E34C26"},
	".py":     {name: "Python", color: "#3572A5"},
	".rs":     {name: "Rust", color: "#DEA584"},
	".java":   {name: "Java", color: "#B07219"},
	".kt":     {name: "Kotlin", color: "#A97BFF"},
	".kts":    {name: "Kotlin", color: "#A97BFF"},
	".swift":  {name: "Swift", color: "#F05138"},
	".sh":     {name: "Shell", color: "#89E051"},
	".bash":   {name: "Shell", color: "#89E051"},
	".zsh":    {name: "Shell", color: "#89E051"},
	".sql":    {name: "SQL", color: "#E38C00"},
	".c":      {name: "C", color: "#555555"},
	".h":      {name: "C", color: "#555555"},
	".cc":     {name: "C++", color: "#F34B7D"},
	".cpp":    {name: "C++", color: "#F34B7D"},
	".cxx":    {name: "C++", color: "#F34B7D"},
	".hpp":    {name: "C++", color: "#F34B7D"},
	".cs":     {name: "C#", color: "#178600"},
	".rb":     {name: "Ruby", color: "#701516"},
	".php":    {name: "PHP", color: "#4F5D95"},
	".vue":    {name: "Vue", color: "#41B883"},
	".svelte": {name: "Svelte", color: "#FF3E00"},
	".dart":   {name: "Dart", color: "#00B4AB"},
	".zig":    {name: "Zig", color: "#EC915C"},
	".proto":  {name: "Protocol Buffers", color: "#7E57C2"},
	".yaml":   {name: "YAML", color: "#CB171E", nonCode: true},
	".yml":    {name: "YAML", color: "#CB171E", nonCode: true},
	".toml":   {name: "TOML", color: "#9C4221", nonCode: true},
	".json":   {name: "JSON", color: "#292929", nonCode: true},
	".md":     {name: "Markdown", color: "#083FA1", nonCode: true},
}

var baseLanguages = map[string]langDef{
	"dockerfile":     {name: "Dockerfile", color: "#384D54"},
	"makefile":       {name: "Makefile", color: "#427819"},
	"gnumakefile":    {name: "Makefile", color: "#427819"},
	"cmakelists.txt": {name: "CMake", color: "#DA3434"},
}

// Insights computes bounded language shares, contributors, commit count and community files.
func (s *Storage) Insights(ctx context.Context, r delivery.Repository, ref string) (delivery.RepositoryInsights, error) {
	b, err := s.browse(r)
	if err != nil {
		return delivery.RepositoryInsights{}, err
	}
	oid, err := b.resolve(ctx, ref)
	if errors.Is(err, ErrEmptyRepository) {
		return delivery.RepositoryInsights{
			Languages:    []delivery.LanguageStat{},
			Contributors: []delivery.ContributorStat{},
		}, nil
	}
	if err != nil {
		return delivery.RepositoryInsights{}, err
	}

	commitCount, capped, err := b.countCommits(ctx, oid)
	if err != nil {
		return delivery.RepositoryInsights{}, err
	}
	languages, community, err := b.scanTreeInsights(ctx, oid)
	if err != nil {
		return delivery.RepositoryInsights{}, err
	}
	contributors, totalContributors, err := b.scanContributors(ctx, oid)
	if err != nil {
		return delivery.RepositoryInsights{}, err
	}
	return delivery.RepositoryInsights{
		CommitOID:         oid,
		CommitCount:       commitCount,
		CommitCountCapped: capped,
		Languages:         languages,
		Contributors:      contributors,
		ContributorCount:  totalContributors,
		Community:         community,
	}, nil
}

func (b browseRepo) countCommits(ctx context.Context, oid string) (int, bool, error) {
	out, err := b.output(ctx, "rev-list", "--count", "--max-count="+strconv.Itoa(maxInsightCommitCount+1), oid)
	if err != nil {
		return 0, false, err
	}
	n, err := strconv.Atoi(strings.TrimSpace(out))
	if err != nil {
		return 0, false, errMalformed
	}
	if n > maxInsightCommitCount {
		return maxInsightCommitCount, true, nil
	}
	return n, false, nil
}

func (b browseRepo) scanTreeInsights(ctx context.Context, oid string) ([]delivery.LanguageStat, delivery.CommunityProfile, error) {
	raw, truncated, err := b.read(ctx, maxInsightTreeBytes, "ls-tree", "-r", "-l", "-z", oid)
	if err != nil {
		return nil, delivery.CommunityProfile{}, err
	}
	if truncated {
		// Drop any incomplete trailing record when capping huge repositories.
		if idx := bytes.LastIndexByte(raw, 0); idx >= 0 {
			raw = raw[:idx]
		} else {
			raw = nil
		}
	}

	codeBytes := map[string]int64{}
	nonCodeBytes := map[string]int64{}
	langColors := map[string]string{}
	var community delivery.CommunityProfile
	var licenseOID string

	for entry := range bytes.SplitSeq(raw, []byte{0}) {
		if len(entry) == 0 {
			continue
		}
		header, filePathBytes, ok := bytes.Cut(entry, []byte{'\t'})
		if !ok {
			continue
		}
		fields := strings.Fields(string(header))
		if len(fields) < 4 || fields[1] != "blob" || fields[0] == "120000" {
			continue
		}
		filePath := string(filePathBytes)
		blobOID := fields[2]
		size, err := strconv.ParseInt(fields[3], 10, 64)
		if err != nil || size <= 0 {
			detectCommunityFile(filePath, blobOID, &community, &licenseOID)
			continue
		}

		detectCommunityFile(filePath, blobOID, &community, &licenseOID)
		if ignoredForLanguages(filePath) {
			continue
		}
		lang, matched := classifyLanguage(filePath)
		if !matched {
			continue
		}
		langColors[lang.name] = lang.color
		if lang.nonCode {
			nonCodeBytes[lang.name] += size
		} else {
			codeBytes[lang.name] += size
		}
	}

	if community.LicensePath != "" && licenseOID != "" {
		community.LicenseName = b.detectLicenseName(ctx, licenseOID)
	}

	selected := codeBytes
	if len(selected) == 0 {
		selected = nonCodeBytes
	}
	return buildLanguageStats(selected, langColors), community, nil
}

func detectCommunityFile(filePath, blobOID string, community *delivery.CommunityProfile, licenseOID *string) {
	lower := strings.ToLower(filePath)
	isRoot := !strings.Contains(filePath, "/")
	inGitHubDir := strings.HasPrefix(lower, ".github/") && strings.Count(filePath, "/") == 1
	if !isRoot && !inGitHubDir {
		return
	}
	base := path.Base(lower)
	if isRoot {
		switch base {
		case "readme.md", "readme.markdown", "readme", "readme.txt", "readme.rst":
			if community.ReadmePath == "" || base == "readme.md" {
				community.ReadmePath = filePath
			}
			return
		case "license", "license.md", "license.txt", "copying", "copying.md", "copying.txt":
			if community.LicensePath == "" || base == "license" || base == "license.md" {
				community.LicensePath = filePath
				*licenseOID = blobOID
			}
			return
		}
	}
	switch base {
	case "contributing.md", "contributing", "contributing.txt":
		if community.ContributingPath == "" || isRoot {
			community.ContributingPath = filePath
		}
	case "security.md", "security", "security.txt":
		if community.SecurityPath == "" || isRoot {
			community.SecurityPath = filePath
		}
	case "code_of_conduct.md", "code_of_conduct", "code_of_conduct.txt":
		if community.CodeOfConductPath == "" || isRoot {
			community.CodeOfConductPath = filePath
		}
	}
}

func (b browseRepo) detectLicenseName(ctx context.Context, blobOID string) string {
	data, _, err := b.read(ctx, maxLicensePeekBytes, "cat-file", "blob", blobOID)
	if err != nil {
		return "License"
	}
	text := strings.ToLower(string(data))
	switch {
	case strings.Contains(text, "mit license") || strings.Contains(text, "permission is hereby granted, free of charge"):
		return "MIT License"
	case strings.Contains(text, "apache license") && strings.Contains(text, "version 2.0"):
		return "Apache-2.0"
	case strings.Contains(text, "gnu general public license") && strings.Contains(text, "version 3"):
		return "GPL-3.0"
	case strings.Contains(text, "gnu general public license") && strings.Contains(text, "version 2"):
		return "GPL-2.0"
	case strings.Contains(text, "gnu lesser general public license") && strings.Contains(text, "version 3"):
		return "LGPL-3.0"
	case strings.Contains(text, "mozilla public license") && strings.Contains(text, "2.0"):
		return "MPL-2.0"
	case strings.Contains(text, "isc license") || strings.Contains(text, "permission to use, copy, modify, and/or distribute this software for any purpose with or without fee"):
		return "ISC"
	case strings.Contains(text, "redistribution and use in source and binary forms"):
		if strings.Contains(text, "neither the name of") {
			return "BSD-3-Clause"
		}
		return "BSD-2-Clause"
	case strings.Contains(text, "this is free and unencumbered software released into the public domain"):
		return "Unlicense"
	default:
		return "License"
	}
}

func ignoredForLanguages(filePath string) bool {
	lower := strings.ToLower(filePath)
	for seg := range strings.SplitSeq(lower, "/") {
		switch seg {
		case "node_modules", "vendor", "dist", "build", "target", ".git", "__pycache__":
			return true
		}
	}
	base := path.Base(lower)
	switch base {
	case "package-lock.json", "pnpm-lock.yaml", "yarn.lock", "go.sum", "cargo.lock",
		"poetry.lock", "composer.lock", "gemfile.lock", "bun.lock", "bun.lockb":
		return true
	}
	return strings.HasSuffix(base, ".min.js") || strings.HasSuffix(base, ".min.css") ||
		strings.HasSuffix(base, ".pb.go") || strings.HasSuffix(base, ".gen.go") ||
		strings.HasSuffix(base, ".d.ts")
}

func classifyLanguage(filePath string) (langDef, bool) {
	base := strings.ToLower(path.Base(filePath))
	if def, ok := baseLanguages[base]; ok {
		return def, true
	}
	if strings.HasPrefix(base, "dockerfile.") {
		return baseLanguages["dockerfile"], true
	}
	ext := strings.ToLower(path.Ext(base))
	def, ok := extLanguages[ext]
	return def, ok
}

func buildLanguageStats(counts map[string]int64, colors map[string]string) []delivery.LanguageStat {
	if len(counts) == 0 {
		return []delivery.LanguageStat{}
	}
	var total int64
	items := make([]delivery.LanguageStat, 0, len(counts))
	for name, n := range counts {
		total += n
		items = append(items, delivery.LanguageStat{Name: name, Color: colors[name], Bytes: n})
	}
	if total <= 0 {
		return []delivery.LanguageStat{}
	}
	slices.SortFunc(items, func(a, b delivery.LanguageStat) int {
		if c := cmp.Compare(b.Bytes, a.Bytes); c != 0 {
			return c
		}
		return cmp.Compare(a.Name, b.Name)
	})
	if len(items) > maxInsightTopLangs {
		var otherBytes int64
		for _, rest := range items[maxInsightTopLangs:] {
			otherBytes += rest.Bytes
		}
		items = append(items[:maxInsightTopLangs], delivery.LanguageStat{
			Name:  "Other",
			Color: "#8b949e",
			Bytes: otherBytes,
		})
	}
	for i := range items {
		pct := float64(items[i].Bytes) * 100 / float64(total)
		items[i].Percentage = math.Round(pct*10) / 10
		if items[i].Percentage == 0 && items[i].Bytes > 0 {
			items[i].Percentage = 0.1
		}
	}
	return items
}

func (b browseRepo) scanContributors(ctx context.Context, oid string) ([]delivery.ContributorStat, int, error) {
	// Export author names only so public insights never leak commit email addresses.
	out, err := b.output(ctx, "log", "-n", strconv.Itoa(maxInsightLogCommits), "--format=%aN", oid)
	if err != nil {
		return nil, 0, err
	}
	counts := map[string]int{}
	for line := range strings.SplitSeq(out, "\n") {
		name := strings.TrimSpace(line)
		if name == "" {
			continue
		}
		counts[name]++
	}
	if len(counts) == 0 {
		return []delivery.ContributorStat{}, 0, nil
	}
	items := make([]delivery.ContributorStat, 0, len(counts))
	for name, n := range counts {
		items = append(items, delivery.ContributorStat{Name: name, Commits: n})
	}
	slices.SortFunc(items, func(a, b delivery.ContributorStat) int {
		if c := cmp.Compare(b.Commits, a.Commits); c != 0 {
			return c
		}
		return cmp.Compare(a.Name, b.Name)
	})
	total := len(items)
	if len(items) > maxInsightTopAuthors {
		items = items[:maxInsightTopAuthors]
	}
	return items, total, nil
}
