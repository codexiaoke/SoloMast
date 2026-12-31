package artifacts

import (
	"fmt"
	"hash/fnv"
	"sort"
	"strconv"
	"strings"
)

type semver struct {
	major int
	minor int
	patch int
	pre   string
	valid bool
}

func parseSemver(raw string) semver {
	s := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(raw, "v"), "V"))
	if s == "" {
		return semver{}
	}
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		s = s[:idx]
	}
	var pre string
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		pre = s[idx+1:]
		s = s[:idx]
	}
	parts := strings.Split(s, ".")
	if len(parts) < 2 || len(parts) > 3 {
		return semver{}
	}
	maj, err1 := strconv.Atoi(parts[0])
	minV, err2 := strconv.Atoi(parts[1])
	pat := 0
	var err3 error
	if len(parts) == 3 {
		pat, err3 = strconv.Atoi(parts[2])
	}
	if err1 != nil || err2 != nil || err3 != nil || maj < 0 || minV < 0 || pat < 0 {
		return semver{}
	}
	return semver{major: maj, minor: minV, patch: pat, pre: pre, valid: true}
}

// CompareVersions returns >0 if a > b, <0 if a < b, 0 if equal.
func CompareVersions(a, b string) int {
	va, vb := parseSemver(a), parseSemver(b)
	if !va.valid || !vb.valid {
		return strings.Compare(strings.TrimSpace(a), strings.TrimSpace(b))
	}
	if va.major != vb.major {
		return cmpInt(va.major, vb.major)
	}
	if va.minor != vb.minor {
		return cmpInt(va.minor, vb.minor)
	}
	if va.patch != vb.patch {
		return cmpInt(va.patch, vb.patch)
	}
	if va.pre == vb.pre {
		return 0
	}
	if va.pre == "" {
		return 1
	}
	if vb.pre == "" {
		return -1
	}
	return strings.Compare(va.pre, vb.pre)
}

func cmpInt(a, b int) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}

// RolloutBucket maps (releaseID, clientID) deterministically into [0, 99] so an
// installation's eligibility stays stable as rollout percentage expands.
func RolloutBucket(releaseID, clientID string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(releaseID))
	_, _ = h.Write([]byte(":"))
	_, _ = h.Write([]byte(strings.TrimSpace(clientID)))
	return int(h.Sum32() % 100)
}

// EvaluateUpdate selects the highest eligible published release for the client's
// channel, platform, arch, current version, and rollout bucket.
func EvaluateUpdate(app App, releases []Release, in UpdateCheckInput) UpdateCheckResult {
	channel := in.Channel
	if channel == "" {
		channel = app.DefaultChannel
	}
	if channel == "" {
		channel = ChannelStable
	}

	candidates := make([]Release, 0, len(releases))
	for _, r := range releases {
		if r.Status != StatusPublished || r.Channel != channel {
			continue
		}
		candidates = append(candidates, r)
	}
	sort.Slice(candidates, func(i, j int) bool {
		return CompareVersions(candidates[i].Version, candidates[j].Version) > 0
	})

	if len(candidates) == 0 {
		return UpdateCheckResult{
			UpdateAvailable: false,
			Reason:          fmt.Sprintf("渠道 %s 暂无已发布版本", channel),
		}
	}

	current := strings.TrimSpace(in.CurrentVersion)
	var lastSkipReason string
	var lastBucket int

	for i := range candidates {
		rel := candidates[i]
		if current != "" && CompareVersions(rel.Version, current) <= 0 {
			if lastSkipReason == "" {
				lastSkipReason = fmt.Sprintf("当前版本 %s 已是最新（渠道最新为 %s）", current, rel.Version)
			}
			continue
		}
		file := matchReleaseFile(rel.Files, in.Platform, in.Arch)
		if file == nil {
			lastSkipReason = fmt.Sprintf("版本 %s 缺少 %s/%s 对应安装包", rel.Version, in.Platform, in.Arch)
			continue
		}
		bucket := RolloutBucket(rel.ID, in.ClientID)
		lastBucket = bucket
		if rel.RolloutPercent < 100 && bucket >= rel.RolloutPercent {
			lastSkipReason = fmt.Sprintf("版本 %s 当前灰度 %d%%（本客户端哈希桶 %d 未命中）", rel.Version, rel.RolloutPercent, bucket)
			continue
		}

		mandatory := rel.Mandatory
		if !mandatory && current != "" && app.MinVersion != "" && CompareVersions(current, app.MinVersion) < 0 {
			mandatory = true
		}
		if !mandatory && current != "" && rel.MinSupportedVersion != "" && CompareVersions(current, rel.MinSupportedVersion) < 0 {
			mandatory = true
		}

		relCopy := rel
		fileCopy := *file
		return UpdateCheckResult{
			UpdateAvailable: true,
			Mandatory:       mandatory,
			Reason:          fmt.Sprintf("命中渠道 %s 版本 %s（灰度 %d%%，桶 %d）", channel, rel.Version, rel.RolloutPercent, bucket),
			RolloutBucket:   bucket,
			Release:         &relCopy,
			MatchedFile:     &fileCopy,
		}
	}

	if lastSkipReason == "" {
		lastSkipReason = "当前已是最新版本"
	}
	return UpdateCheckResult{
		UpdateAvailable: false,
		Reason:          lastSkipReason,
		RolloutBucket:   lastBucket,
	}
}

func matchReleaseFile(files []File, platform Platform, arch Arch) *File {
	if len(files) == 0 {
		return nil
	}
	// 1. Exact platform + arch match.
	for i := range files {
		if files[i].Platform == platform && files[i].Arch == arch {
			return &files[i]
		}
	}
	// 2. Same platform with universal arch.
	for i := range files {
		if files[i].Platform == platform && files[i].Arch == ArchUniversal {
			return &files[i]
		}
	}
	// 3. Universal platform fallback.
	for i := range files {
		if files[i].Platform == PlatformUniversal {
			return &files[i]
		}
	}
	return nil
}
