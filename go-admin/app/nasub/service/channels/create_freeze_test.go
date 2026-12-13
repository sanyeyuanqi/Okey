package channels

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/runtime"
	"go-admin/app/nasub/service/connection"
	"go-admin/app/nasub/service/newapi"
)

// 上号冻结的模型清单，端到端：一次匹配上号命中模型范围不同的两个模板，
// 每个渠道行冻结的是它与**自己**模板的交集（模板顺序）——不是整份请求，
// 两个渠道各带各的；实际推给那个站点的就是这份清单。辅助函数与存储层
// 各有测试，这一条钉的是把它们接起来的那一步。

var createFreezeDBRun atomic.Int64

// createFreezeAPI 是一个站点的替身：建渠道时记下请求里的模型清单，按次
// 序发远端 id。读回（回填缓存用：列表读不到就按 id 点读）让它失败——那里
// 只记日志，不碰落库。
type createFreezeAPI struct {
	newapi.PoolAPI
	pushed [][2]string // Models and ModelMapping as received by the site.
	next   int
}

func (f *createFreezeAPI) CreateChannel(_ context.Context, req newapi.CreateRequest) ([]int, error) {
	f.pushed = append(f.pushed, [2]string{req.Channel.Models, req.Channel.ModelMapping})
	f.next++
	return []int{f.next}, nil
}

func (f *createFreezeAPI) RecentChannels(context.Context, int) ([]newapi.ListedChannel, int, error) {
	return nil, 0, errors.New("reading the fresh list back is not part of this test")
}

func (f *createFreezeAPI) Channel(context.Context, int) (newapi.Channel, error) {
	return newapi.Channel{}, errors.New("reading the fresh channel back is not part of this test")
}

func TestCreateFreezesEachChannelsOwnIntersectionAndMapping(t *testing.T) {
	home, far := &createFreezeAPI{next: 1000}, &createFreezeAPI{next: 2000}
	previous := runtime.SwapPools(connection.Fixed(
		&connection.Pool{ID: 901, Name: "home", QuotaPerUnit: 500000, AcceptNew: true, API: home},
		&connection.Pool{ID: 902, Name: "far", QuotaPerUnit: 500000, AcceptNew: true, API: far},
	))
	t.Cleanup(func() { runtime.SwapPools(previous) })

	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:%s-%d?mode=memory&cache=shared", t.Name(), createFreezeDBRun.Add(1))), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	// 停用模型名单读不到就不提交（fail-closed）：基座带上这张表。
	for _, m := range []any{&models.Supply{}, &models.Channel{}, &models.ChannelPlacement{}, &models.ChannelUploadReservation{}, &models.Template{},
		&models.ChannelGroup{}, &models.Pool{}, &models.ProxyPoolItem{}, &models.PortalProfile{}, &models.TypeModels{}, &models.CategoryModelMappings{}} {
		if err := db.AutoMigrate(m); err != nil {
			t.Fatalf("migrate %T: %v", m, err)
		}
	}
	// An admin submitting their own key: no supplier profile, no requested owner.
	if err := db.Exec(`CREATE TABLE sys_user (user_id INTEGER PRIMARY KEY, create_by BIGINT)`).Error; err != nil {
		t.Fatalf("create sys_user: %v", err)
	}
	if err := db.Exec(`INSERT INTO sys_user (user_id, create_by) VALUES (7, 0)`).Error; err != nil {
		t.Fatalf("seed the caller: %v", err)
	}
	for _, p := range []models.Pool{
		{Id: 901, Name: "home", BaseUrl: "https://home.example"},
		{Id: 902, Name: "far", BaseUrl: "https://far.example"},
	} {
		p.AcceptNew = true
		p.IntakeConfigured = true
		if err := db.Create(&p).Error; err != nil {
			t.Fatalf("seed pool %d: %v", p.Id, err)
		}
	}
	group := models.ChannelGroup{Name: "g-freeze", ChannelType: 1, SettleRate: 1, Enabled: true}
	if err := db.Create(&group).Error; err != nil {
		t.Fatalf("seed the group: %v", err)
	}
	if err := db.Create(&models.CategoryModelMappings{CategoryCode: "openai_gpt", Mappings: `{"a":"up-a","b":"up-b","c":"up-c","d":"up-d"}`}).Error; err != nil {
		t.Fatalf("seed category mapping: %v", err)
	}
	// Three templates of the group, listed by name: A's range covers the whole
	// request on the home site, B's covers part of it on the far site, C's has
	// nothing in common with it (not a hit).
	for _, tpl := range []models.Template{
		{Name: "A-wide", GroupIds: fmt.Sprint(group.Id), ChannelType: 1, BaseUrl: "https://a.example", Models: "a,b,c", GroupName: "default", PoolId: 901, Enabled: true,
			Extra: &models.TemplateExtra{ModelMapping: `{"a":"tpl-a"}`}},
		{Name: "B-narrow", GroupIds: fmt.Sprint(group.Id), ChannelType: 1, BaseUrl: "https://b.example", Models: "a,c,d", GroupName: "default", PoolId: 902, Enabled: true},
		{Name: "C-disjoint", GroupIds: fmt.Sprint(group.Id), ChannelType: 1, BaseUrl: "https://a.example", Models: "x,y", GroupName: "default", PoolId: 901, Enabled: true},
	} {
		if err := db.Create(&tpl).Error; err != nil {
			t.Fatalf("seed template %s: %v", tpl.Name, err)
		}
	}

	// The request names its models in neither template's order.
	res, err := Create(context.Background(), db, 7, false, CreateRequest{
		Label: "freeze", Type: 1, GroupID: group.Id, Models: "c,a,b", Mode: "single", Key: "sk-test",
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if len(res.Channels) != 2 || len(res.Matches) != 2 {
		t.Fatalf("%d channels and %d matches, want 2 and 2 (the disjoint template is no hit)", len(res.Channels), len(res.Matches))
	}

	var rows []models.Channel
	if err := db.Order("id").Find(&rows).Error; err != nil {
		t.Fatalf("read the channels: %v", err)
	}
	for i, want := range [][2]string{
		{"a,b,c", `{"a":"tpl-a","b":"up-b","c":"up-c"}`},
		{"a,c", `{"a":"up-a","c":"up-c"}`},
	} {
		row := rows[i]
		if row.ModelsUpload != want[0] {
			t.Errorf("channel %d froze models_upload = %q, want %q", row.Id, row.ModelsUpload, want[0])
		}
		spec := ParseSpec(row.Spec)
		if got := [2]string{spec.Models, spec.ModelMapping}; got != want {
			t.Errorf("channel %d recorded models and mapping = %q, want %q", row.Id, got, want)
		}
		pushed := []*createFreezeAPI{home, far}[i].pushed
		if len(pushed) != 1 || pushed[0] != want {
			t.Errorf("channel %d pushed models and mapping = %q, want %q", row.Id, pushed, want)
		}
		request, err := buildDirectRequest(spec.Type, spec.ChannelInput, "c", "test", "sk-test")
		if err != nil || request.body.(map[string]any)["model"] != "up-c" {
			t.Errorf("channel %d direct test did not use the mapped model: %v", row.Id, err)
		}
	}
	// The batch keeps the request as it was submitted.
	var supply models.Supply
	if err := db.First(&supply, "id = ?", res.SupplyID).Error; err != nil {
		t.Fatalf("read the supply: %v", err)
	}
	if supply.Models != "c,a,b" {
		t.Errorf("the batch's models = %q, want the request as submitted (c,a,b)", supply.Models)
	}
	if supply.ModelMapping != "" {
		t.Errorf("the batch picked up a generated mapping %q", supply.ModelMapping)
	}
}
