package artifacts_test

import (
	"testing"

	"solomast/internal/artifacts"
)

func TestEvaluateUpdateRolloutAndChannels(t *testing.T) {
	t.Parallel()

	app := artifacts.App{
		ID:             "dapp_01",
		Slug:           "linetest",
		DefaultChannel: artifacts.ChannelStable,
		MinVersion:     "1.0.0",
	}

	releases := []artifacts.Release{
		{
			ID:             "drel_stable_110",
			Version:        "1.1.0",
			Channel:        artifacts.ChannelStable,
			Status:         artifacts.StatusPublished,
			RolloutPercent: 100,
			Files: []artifacts.File{
				{ID: "dfil_mac", Filename: "app-1.1.0-arm64.dmg", Platform: artifacts.PlatformMacOS, Arch: artifacts.ArchArm64},
			},
		},
		{
			ID:             "drel_stable_120_paused",
			Version:        "1.2.0",
			Channel:        artifacts.ChannelStable,
			Status:         artifacts.StatusPaused,
			RolloutPercent: 100,
			Files: []artifacts.File{
				{ID: "dfil_mac_120", Filename: "app-1.2.0-arm64.dmg", Platform: artifacts.PlatformMacOS, Arch: artifacts.ArchArm64},
			},
		},
		{
			ID:             "drel_beta_200",
			Version:        "2.0.0-beta.1",
			Channel:        artifacts.ChannelBeta,
			Status:         artifacts.StatusPublished,
			RolloutPercent: 100,
			Files: []artifacts.File{
				{ID: "dfil_beta", Filename: "app-2.0.0-beta.1-arm64.dmg", Platform: artifacts.PlatformMacOS, Arch: artifacts.ArchArm64},
			},
		},
	}

	// Stable client on 0.9.0 gets 1.1.0 (skips paused 1.2.0) and mandatory because < app.MinVersion.
	res := artifacts.EvaluateUpdate(app, releases, artifacts.UpdateCheckInput{
		Channel:        artifacts.ChannelStable,
		Platform:       artifacts.PlatformMacOS,
		Arch:           artifacts.ArchArm64,
		CurrentVersion: "0.9.0",
		ClientID:       "device-1",
	})
	if !res.UpdateAvailable || res.Release == nil || res.Release.Version != "1.1.0" || !res.Mandatory {
		t.Fatalf("unexpected stable update result: %+v", res)
	}

	// Beta client gets 2.0.0-beta.1.
	betaRes := artifacts.EvaluateUpdate(app, releases, artifacts.UpdateCheckInput{
		Channel:        artifacts.ChannelBeta,
		Platform:       artifacts.PlatformMacOS,
		Arch:           artifacts.ArchArm64,
		CurrentVersion: "1.1.0",
		ClientID:       "device-1",
	})
	if !betaRes.UpdateAvailable || betaRes.Release == nil || betaRes.Release.Version != "2.0.0-beta.1" {
		t.Fatalf("unexpected beta update result: %+v", betaRes)
	}

	// Deterministic rollout bucket stability.
	b1 := artifacts.RolloutBucket("drel_x", "client-abc")
	b2 := artifacts.RolloutBucket("drel_x", "client-abc")
	if b1 != b2 || b1 < 0 || b1 >= 100 {
		t.Fatalf("unstable rollout bucket: %d vs %d", b1, b2)
	}
}
