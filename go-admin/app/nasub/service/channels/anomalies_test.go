package channels

import (
	"context"
	"encoding/json"
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/glebarez/sqlite"
	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/connection"
	"go-admin/app/nasub/service/newapi"
	"gorm.io/gorm"
)

// 同步检测覆盖消耗变少、模型超出配置、远端已删，以及重复异常的指纹去重。
var anomalyDBRun atomic.Int64

func anomalyDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:%s-%d?mode=memory&cache=shared", t.Name(), anomalyDBRun.Add(1))), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&models.ChannelAnomaly{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

func anomalyMapping(id int, cachedQuota float64, specModels string) Mapping {
	cached := cachedQuota
	spec := ""
	if specModels != "" {
		spec = `{"type":1,"models":"` + specModels + `","group":"默认分组"}`
	}
	return Mapping{ChannelID: id, Name: "客户A-20260101-000000-abcd", Label: "客户A",
		CachedUsedQuota: &cached, Spec: json.RawMessage(spec),
		OwnerUserID: 7, OwnerUsername: "gys", AdminID: 7, AdminUsername: "staff",
		Placements: []Placement{{PoolID: 9, NewAPIID: 501, State: "created"}}}
}

// 消耗变少：本轮 merged 消耗低于上次落库读数 → 记 quota_drop，证据带
// old/new；持平或上涨不记；从未同步过（cached 为 nil）没有可比对象，不记。
func TestAnomalyWatcherQuotaDrop(t *testing.T) {
	w := NewAnomalyWatcher(&connection.Pool{ID: 9, Name: "本地测试站"}, 9, nil)
	w.Watch(anomalyMapping(1, 100, "m-a"), 50) // 掉了
	w.Watch(anomalyMapping(2, 100, "m-a"), 120)
	w.Watch(anomalyMapping(3, 100, "m-a"), 100)
	none := anomalyMapping(4, 0, "m-a")
	none.CachedUsedQuota = nil
	w.Watch(none, 999)
	if len(w.anoms) != 1 {
		t.Fatalf("candidates = %d; want the single drop", len(w.anoms))
	}
	a := w.anoms[0]
	if a.Kind != AnomalyQuotaDrop || a.ChannelId != 1 || a.PoolName != "本地测试站" {
		t.Fatalf("anomaly = %s channel %d pool %q", a.Kind, a.ChannelId, a.PoolName)
	}
	if a.GroupName != "默认分组" {
		t.Fatalf("quota_drop group = %q; want the spec's frozen group (both kinds snapshot it)", a.GroupName)
	}
	var detail struct {
		Old float64 `json:"old"`
		New int64   `json:"new"`
	}
	if err := json.Unmarshal([]byte(a.Detail), &detail); err != nil || detail.Old != 100 || detail.New != 50 {
		t.Fatalf("detail = %s (%v); want old 100 new 50", a.Detail, err)
	}
	if a.OwnerName != "gys" || a.ChannelLabel != "客户A" {
		t.Fatalf("snapshot columns = %q/%q; want gys/客户A", a.OwnerName, a.ChannelLabel)
	}
}

// 站点模型超出配置：远端 models 多出配置外模型 → 记 models_mismatch，证据
// 带 configured/actual/extra；配置外一个不多则不记；无 spec 也无冻结交集
// （无从比对）不记。
func TestAnomalyWatcherModelsMismatch(t *testing.T) {
	raw := map[int]*newapi.Channel{501: {ID: 501, Models: "m-a,m-b,m-extra"}}
	w := NewAnomalyWatcher(&connection.Pool{ID: 9, Name: "本地测试站"}, 9, raw)
	w.Watch(anomalyMapping(1, 0, "m-a,m-b"), 0)         // 多出 m-extra
	w.Watch(anomalyMapping(2, 0, "m-a,m-b,m-extra"), 0) // 配置里本来就有
	blank := anomalyMapping(3, 0, "")
	blank.Spec = nil
	blank.ModelsUpload = ""
	w.Watch(blank, 0) // 没有口径可比
	if len(w.anoms) != 1 {
		t.Fatalf("candidates = %d; want the single mismatch", len(w.anoms))
	}
	a := w.anoms[0]
	if a.Kind != AnomalyModelsMismatch || a.ChannelId != 1 || a.GroupName != "默认分组" {
		t.Fatalf("anomaly = %s channel %d group %q", a.Kind, a.ChannelId, a.GroupName)
	}
	var detail struct {
		Configured string   `json:"configured"`
		Actual     string   `json:"actual"`
		Extra      []string `json:"extra"`
	}
	if err := json.Unmarshal([]byte(a.Detail), &detail); err != nil {
		t.Fatalf("detail %s: %v", a.Detail, err)
	}
	if len(detail.Extra) != 1 || detail.Extra[0] != "m-extra" {
		t.Fatalf("extra = %v; want [m-extra]", detail.Extra)
	}
}

// 远端已删：本池投放声称站点有行，而本轮点读确认没了（fresh 里该 id 带
// nil 条目）→ 记 remote_deleted，类别 lifecycle，证据带 newapi id；本轮没
// 读过该 id（fresh 无此键）、读到了行、投放不在本池/未在建——都不判。
func TestAnomalyWatcherRemoteDeleted(t *testing.T) {
	m := anomalyMapping(1, 0, "m-a") // placement {pool 9, newapi 501, created}

	gone := NewAnomalyWatcher(&connection.Pool{ID: 9, Name: "本地测试站"}, 9,
		map[int]*newapi.Channel{501: nil})
	gone.Watch(m, 0)
	if len(gone.anoms) != 1 {
		t.Fatalf("candidates = %d; want the single remote_deleted", len(gone.anoms))
	}
	a := gone.anoms[0]
	if a.Kind != AnomalyRemoteDeleted || a.ChannelId != 1 || a.PoolName != "本地测试站" {
		t.Fatalf("anomaly = %s channel %d pool %q", a.Kind, a.ChannelId, a.PoolName)
	}
	var detail struct {
		NewapiChannelId int `json:"newapi_channel_id"`
	}
	if err := json.Unmarshal([]byte(a.Detail), &detail); err != nil || detail.NewapiChannelId != 501 {
		t.Fatalf("detail = %s (%v); want newapi_channel_id 501", a.Detail, err)
	}

	// 本轮没读过该 id（fresh 无此键）→ 不判：缺席要有证据，不能凭页面上没见到
	unread := NewAnomalyWatcher(nil, 9, map[int]*newapi.Channel{})
	unread.Watch(m, 0)
	if len(unread.anoms) != 0 {
		t.Fatalf("unread id must not be judged, got %d candidates", len(unread.anoms))
	}
	// 读到了行（站点还在）→ 不判
	alive := NewAnomalyWatcher(nil, 9, map[int]*newapi.Channel{501: {ID: 501, Models: "m-a"}})
	alive.Watch(m, 0)
	if len(alive.anoms) != 0 {
		t.Fatalf("live row must not be judged, got %d candidates", len(alive.anoms))
	}
	// 投放在别的池（本池没有它的投放）→ 不判
	other := m
	other.Placements = []Placement{{PoolID: 8, NewAPIID: 501, State: "created"}}
	elsewhere := NewAnomalyWatcher(nil, 9, map[int]*newapi.Channel{501: nil})
	elsewhere.Watch(other, 0)
	if len(elsewhere.anoms) != 0 {
		t.Fatalf("another pool's placement must not be judged here, got %d candidates", len(elsewhere.anoms))
	}
}

// 指纹去重：同一问题复现 → 一行，occurrences 涨、last_seen 刷新、first_seen
// 保留；换形态（不同的多出集）另起一行。
func TestAnomalyWatcherRecordDedupsByFingerprint(t *testing.T) {
	db := anomalyDB(t)
	ctx := context.Background()

	w := NewAnomalyWatcher(nil, 9, map[int]*newapi.Channel{501: {ID: 501, Models: "m-a,m-x"}})
	w.Watch(anomalyMapping(1, 0, "m-a"), 0)
	w.Record(ctx, db)
	w2 := NewAnomalyWatcher(nil, 9, map[int]*newapi.Channel{501: {ID: 501, Models: "m-a,m-x"}})
	w2.Watch(anomalyMapping(1, 0, "m-a"), 0)
	w2.Record(ctx, db)
	// 同渠道同站点换了个多出集：新问题实例。
	w3 := NewAnomalyWatcher(nil, 9, map[int]*newapi.Channel{501: {ID: 501, Models: "m-a,m-y"}})
	w3.Watch(anomalyMapping(1, 0, "m-a"), 0)
	w3.Record(ctx, db)

	var rows []models.ChannelAnomaly
	if err := db.Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %d; want one per distinct shape", len(rows))
	}
	if rows[0].Occurrences != 2 {
		t.Fatalf("occurrences = %d; want the repeat bumped to 2", rows[0].Occurrences)
	}
	if rows[0].FirstSeenAt != rows[0].LastSeenAt {
		t.Fatalf("first/last = %d/%d; want same stamp within one watcher", rows[0].FirstSeenAt, rows[0].LastSeenAt)
	}
	if rows[1].Fingerprint == rows[0].Fingerprint {
		t.Fatal("a different extra set must file its own row")
	}
}
