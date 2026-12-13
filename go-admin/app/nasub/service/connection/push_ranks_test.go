package connection

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"testing"

	"go-admin/app/nasub/models"
)

func TestPoolPushRankValidation(t *testing.T) {
	old := 17
	for _, raw := range []string{"0", "-1", "2147483648", "1.5", `"9"`, "true", "[]", "{}"} {
		t.Run(raw, func(t *testing.T) {
			_, err := mergePushRank(json.RawMessage(raw), &old, "推送权重")
			statusErr(t, err, 400)
		})
	}
	for _, raw := range []string{"1", "2147483647"} {
		if value, err := mergePushRank(json.RawMessage(raw), nil, "推送优先级"); err != nil || value == nil {
			t.Fatalf("valid %s: %v", raw, err)
		}
	}
	if value, err := mergePushRank(nil, &old, "权重"); err != nil || value == nil || *value != old {
		t.Fatal("omitting a rule must preserve it")
	}
	if value, err := mergePushRank(json.RawMessage("null"), &old, "权重"); err != nil || value != nil {
		t.Fatal("explicit null must restore inheritance")
	}
}

func TestPoolPushRanksPersistAndClearWithoutReconnect(t *testing.T) {
	db, box := newTestDB(t), newTestBox(t, 0x21)
	id, _ := mergeSave(t, db, box, 0, Input{Name: "rank-site", BaseURL: "https://rank.example", PAT: "test:password"})
	var before models.Pool
	if err := db.First(&before, id).Error; err != nil {
		t.Fatal(err)
	}

	merged, err := Merge(db, box, id, Input{PushPriority: json.RawMessage("600"), PushWeight: json.RawMessage("30")})
	if err != nil {
		t.Fatal(err)
	}
	if merged.NeedsReload() || merged.Reconnect || !slices.Contains(merged.Fields, "push_priority") || !slices.Contains(merged.Fields, "push_weight") {
		t.Fatalf("rank-only edit incorrectly changes the connection: %+v", merged.Fields)
	}
	merged.ActorName = "rank-editor"
	if _, err := Save(context.Background(), db, box, merged, 7); err != nil {
		t.Fatal(err)
	}
	var saved models.Pool
	if err := db.First(&saved, id).Error; err != nil {
		t.Fatal(err)
	}
	if saved.PushPriority == nil || *saved.PushPriority != 600 || saved.PushWeight == nil || *saved.PushWeight != 30 {
		t.Fatal("rank overrides were not persisted")
	}
	if saved.IntakeUpdatedAt == nil || saved.IntakeUpdatedBy != "rank-editor" || saved.Version != before.Version || !bytes.Equal(saved.Pat, before.Pat) {
		t.Fatal("rank audit/connection preservation failed")
	}
	if saved.IntakeRevision <= before.IntakeRevision {
		t.Fatal("rule update needs an independent revision")
	}
	// A rename request does not carry rank fields and must retain both values.
	_, kept := mergeSave(t, db, box, id, Input{Name: "rank-site-renamed"})
	if kept.PushPriority == nil || *kept.PushPriority != 600 || kept.PushWeight == nil || *kept.PushWeight != 30 {
		t.Fatal("unrelated save cleared overrides")
	}
	mergeSave(t, db, box, id, Input{PushPriority: json.RawMessage("null"), PushWeight: json.RawMessage("null")})
	var cleared models.Pool
	if err := db.First(&cleared, id).Error; err != nil {
		t.Fatal(err)
	}
	if cleared.PushPriority != nil || cleared.PushWeight != nil {
		t.Fatal("null did not clear stored overrides")
	}
}
