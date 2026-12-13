package channels

import (
	"context"
	"testing"

	"go-admin/app/nasub/models"
)

func TestPoolPushRanksApplyPerSiteOnlyToNewChannels(t *testing.T) {
	env := seedSubmission(t, false,
		models.Template{Name: "home-template", ChannelType: 1, Models: "a", PoolId: 901, Priority: 5, Weight: 2},
		models.Template{Name: "far-template", ChannelType: 1, Models: "a", PoolId: 902, Priority: 8, Weight: 4})
	if err := env.db.Model(&models.Pool{}).Where("id = ?", 901).Updates(map[string]any{"push_priority": 600, "push_weight": 30}).Error; err != nil {
		t.Fatal(err)
	}
	// Independent overrides: the second site overrides weight but inherits priority.
	if err := env.db.Model(&models.Pool{}).Where("id = ?", 902).Update("push_weight", 90).Error; err != nil {
		t.Fatal(err)
	}
	submit := func(key string) CreateResult {
		t.Helper()
		res, err := Create(context.Background(), env.db, 7, false, CreateRequest{Label: "rank-batch", Type: 1,
			GroupID: env.group.Id, Models: "a", Mode: "single", Key: key})
		if err != nil {
			t.Fatal(err)
		}
		if len(res.Matches) != 2 {
			t.Fatalf("matches=%d, want 2", len(res.Matches))
		}
		return res
	}
	first := submit("sk-first")
	old := make(map[int]Spec)
	for _, match := range first.Matches {
		if !match.OK {
			t.Fatalf("push failed: %s", match.Msg)
		}
		sp := env.readSpec(t, match.ChannelID)
		old[match.ChannelID] = sp
		priority, weight := int64(600), 30
		if match.PoolID == 902 {
			priority, weight = 8, 90
		}
		if sp.Priority != priority || sp.Weight != weight {
			t.Fatalf("pool %d spec rank=%d/%d, want %d/%d", match.PoolID, sp.Priority, sp.Weight, priority, weight)
		}
	}
	if env.home.pushed[0].Channel.Priority != 600 || env.home.pushed[0].Channel.Weight != 30 ||
		env.far.pushed[0].Channel.Priority != 8 || env.far.pushed[0].Channel.Weight != 90 {
		t.Fatal("upstream create did not receive the frozen site overrides")
	}

	// No connection reload: clearing SQL rules is picked up by the next submission.
	if err := env.db.Model(&models.Pool{}).Where("id IN ?", []int{901, 902}).Updates(map[string]any{"push_priority": nil, "push_weight": nil}).Error; err != nil {
		t.Fatal(err)
	}
	second := submit("sk-second")
	for _, match := range second.Matches {
		sp := env.readSpec(t, match.ChannelID)
		priority, weight := int64(5), 2
		if match.PoolID == 902 {
			priority, weight = 8, 4
		}
		if sp.Priority != priority || sp.Weight != weight {
			t.Fatalf("pool %d did not restore template inheritance", match.PoolID)
		}
	}
	for id, previous := range old {
		current := env.readSpec(t, id)
		if current.Priority != previous.Priority || current.Weight != previous.Weight {
			t.Fatal("updating a rule rewrote a historical spec")
		}
	}
}
