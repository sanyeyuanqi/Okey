package channels

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"sync/atomic"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/newapi"
)

// intersectModels：交集按模板顺序回排；请求里的重复名与模板外的名字都只是
// 不命中，无交集得到空串（该模板不算命中）。
func TestIntersectModels(t *testing.T) {
	if got := intersectModels("a, b ,c", []string{"c", "b", "b"}); got != "b,c" {
		t.Errorf("intersectModels = %q; want b,c（模板顺序）", got)
	}
	if got := intersectModels("a,b", []string{"d", "e"}); got != "" {
		t.Errorf("无交集 = %q; want 空串", got)
	}
	if got := intersectModels("a,b,c", []string{"c", "a"}); got != "a,c" {
		t.Errorf("部分交集 = %q; want a,c", got)
	}
}

// shapeMatched：命中定型=请求覆盖、模板补缺，交集按模板顺序回排；模板的
// RPM 基线垫底；Azure 缺资源地址只判这一命中。
func TestShapeMatched(t *testing.T) {
	tpl := Template{ID: 3, ChannelType: 1, Models: "gpt-4o,gpt-4o-mini,o3",
		BaseURL: "https://t.example", Group: "default", Priority: 5, Weight: 2,
		Extra: &models.TemplateExtra{ModelMapping: `{"gpt-4o":"up"}`, RpmLimit: 120}}
	ch, policy, err := shapeMatched(CreateRequest{Mode: "single"}, tpl, newapi.Extra{}, []string{"o3", "gpt-4o"}, tpl.Models)
	if err != nil {
		t.Fatalf("shapeMatched: %v", err)
	}
	if ch.Models != "gpt-4o,o3" {
		t.Errorf("models = %q; want gpt-4o,o3（模板顺序）", ch.Models)
	}
	if ch.Type != 1 || ch.BaseURL != "https://t.example" || ch.Group != "default" ||
		ch.Priority != 5 || ch.Weight != 2 || ch.Status != 1 {
		t.Errorf("模板形状丢失: %+v", ch)
	}
	if ch.Extra.ModelMapping != `{"gpt-4o":"up"}` {
		t.Errorf("模板基线应补底: %+v", ch.Extra)
	}
	if policy.rpmLimit != 120 {
		t.Errorf("模板 RPM 基线 = %d; want 120", policy.rpmLimit)
	}
	// 请求 RPM 覆盖模板基线
	_, policy, err = shapeMatched(CreateRequest{Mode: "single", RpmLimit: 60}, tpl, newapi.Extra{}, []string{"gpt-4o"}, tpl.Models)
	if err != nil || policy.rpmLimit != 60 {
		t.Errorf("请求 RPM 应覆盖: %d, %v", policy.rpmLimit, err)
	}
	// Azure 缺资源地址：定型失败（base_url 是 channel-level，模板的不算）
	if _, _, err := shapeMatched(CreateRequest{Mode: "single"},
		Template{ChannelType: typeAzure, Models: "m", BaseURL: "https://t.example"}, newapi.Extra{}, []string{"m"}, "m"); err == nil {
		t.Error("Azure 缺资源地址应定型失败")
	}
}

func TestVertexGeminiSubmissionKeyFormat(t *testing.T) {
	const category = "google_vt_gemini"
	const first = `{"project_id":"project-one","client_email":"first@example.invalid","private_key":"fixture\nline"}`
	const second = `{"project_id":"project-two","client_email":"second@example.invalid","private_key":"fixture-two"}`
	const apiKeys = "AQ.first-fixture\nAQ.second-fixture"
	for _, tc := range []struct {
		name, mode, format, keys, wantMode, want string
	}{
		{"single account", "single", "json", first, "single", first},
		{"aggregate one account", "multi_to_single", "json", first, "multi_to_single", "[" + first + "]"},
		{"batch of two accounts", "batch", "json", first + "\n" + second, "multi_to_single", "[" + first + "," + second + "]"},
		{"single API key", "single", "api_key", "AQ.first-fixture", "single", "AQ.first-fixture"},
		{"batch of API keys", "batch", "api_key", apiKeys, "multi_to_single", apiKeys},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := seedSubmission(t, false, models.Template{Name: "vertex-gemini", ChannelType: typeVertex, Models: "gemini-fixture"})
			if err := env.db.Model(&models.Pool{}).Where("id = ?", 901).UpdateColumn("accepted_categories", `["google_vt_gemini"]`).Error; err != nil {
				t.Fatal(err)
			}
			if err := env.db.Create(&models.TypeModels{ChannelType: typeVertex, Models: "gemini-fixture"}).Error; err != nil {
				t.Fatal(err)
			}
			req := CreateRequest{CategoryCode: category, Type: typeVertex, Mode: tc.mode, Key: tc.keys,
				Extra: json.RawMessage(fmt.Sprintf(`{"other":"global","settings":"{\"vertex_key_type\":\"%s\"}"}`, tc.format))}
			result, err := Create(t.Context(), env.db, 7, false, req)
			if err != nil {
				t.Fatal(err)
			}
			if len(env.home.pushed) != 1 {
				t.Fatalf("sent %d create requests, want 1", len(env.home.pushed))
			}
			wire := env.home.pushed[0]
			if wire.Mode != tc.wantMode || wire.Channel.Type != typeVertex || wire.Channel.Public().VertexKeyType != tc.format {
				t.Fatal("incorrect upstream upload mode, channel type or credential format")
			}
			var row models.Channel
			if err := env.db.First(&row, result.Channels[0].ID).Error; err != nil {
				t.Fatal(err)
			}
			if spec := ParseSpec(row.Spec); spec.Extra.Public().VertexKeyType != tc.format || spec.Key != "" {
				t.Fatal("saved channel must retain the selected format without storing the credential")
			}
			if tc.format == "api_key" {
				if wire.Channel.Key != tc.want {
					t.Fatal("incorrect upstream API key representation")
				}
				return
			}
			var got, want any
			if err := json.Unmarshal([]byte(tc.want), &want); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal([]byte(wire.Channel.Key), &got); err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("incorrect Vertex credential JSON for mode %q, error: %v", tc.mode, err)
			}
		})
	}
}

// createChannels：主表行与子表渠道同事务——主表拿到 id、渠道挂 supply_id、
// placement 按「已同步推送」落 created；supply 为 nil 的老路径 supply_id
// 保持 NULL。
var supplyDBRun atomic.Int64

func supplyDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:%s-%d?mode=memory&cache=shared", t.Name(), supplyDBRun.Add(1))), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&models.Supply{}, &models.Channel{}, &models.ChannelPlacement{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

func TestCreateChannelsRecordsSupplyWithChildren(t *testing.T) {
	db := supplyDB(t)
	ctx := context.Background()
	supply := &models.Supply{OwnerUserId: 7, AdminId: 7, Label: "客户A", Type: 14,
		Models: "claude-3-5-sonnet,claude-3-5-haiku", Mode: "single", KeyCount: 1}
	chs := []NewChannel{
		{OwnerUserID: 7, AdminID: 7, TemplateID: 3, Label: "客户A", Name: "客户A-1", Spec: json.RawMessage(`{}`), ModelsUpload: "m-sonnet,m-haiku", PoolID: 9, NewAPIID: 501},
		{OwnerUserID: 7, AdminID: 7, TemplateID: 4, Label: "客户A", Name: "客户A-2", Spec: json.RawMessage(`{}`), ModelsUpload: "m-sonnet", PoolID: 9, NewAPIID: 502},
	}
	ids, err := createChannels(ctx, db, chs, supply)
	if err != nil {
		t.Fatalf("createChannels: %v", err)
	}
	if len(ids) != 2 || supply.Id == 0 {
		t.Fatalf("ids = %v, supply.Id = %d", ids, supply.Id)
	}
	var rows []models.Channel
	if err := db.Order("id").Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("channel rows = %d; want 2", len(rows))
	}
	for i, r := range rows {
		if r.SupplyId == nil || *r.SupplyId != int(supply.Id) {
			t.Errorf("channel %d supply_id = %v; want %d", r.Id, r.SupplyId, supply.Id)
		}
		if r.WantStatus != 1 {
			t.Errorf("channel %d want_status = %d; want 1", r.Id, r.WantStatus)
		}
		// 上号冻结的交集落 models_upload：逐渠道各带各的，编辑/同步都不改。
		if want := []string{"m-sonnet,m-haiku", "m-sonnet"}[i]; r.ModelsUpload != want {
			t.Errorf("channel %d models_upload = %q; want %q", r.Id, r.ModelsUpload, want)
		}
	}
	var pls []models.ChannelPlacement
	if err := db.Find(&pls).Error; err != nil {
		t.Fatal(err)
	}
	for _, pl := range pls {
		if pl.State != models.PlacementCreated || pl.NewapiChannelId == nil {
			t.Errorf("placement %d/%d = %s; want created+远端id（同步推送已成功）",
				pl.ChannelId, pl.PoolId, pl.State)
		}
	}

	// 不挂批次的提交被拒绝（旧的单模板路径已下线）：渠道必须有主表行。
	var before int64
	db.Model(&models.Channel{}).Count(&before)
	if _, err := createChannels(ctx, db, []NewChannel{{OwnerUserID: 7, AdminID: 7, TemplateID: 3,
		Label: "旧路径", Name: "旧-1", Spec: json.RawMessage(`{}`), PoolID: 9, NewAPIID: 503}}, nil); !errors.Is(err, ErrNoBatch) {
		t.Fatalf("createChannels without a batch = %v; want ErrNoBatch", err)
	}
	var after int64
	db.Model(&models.Channel{}).Count(&after)
	if after != before {
		t.Fatalf("a refused submission still recorded channels: %d -> %d", before, after)
	}
}

// supplyExtraFor：供应商剥 base_url（上游地址不下发），管理员全量；非对象
// 的 extra 原样返回。
func TestSupplyExtraFor(t *testing.T) {
	full := json.RawMessage(`{"base_url":"https://res.example","other":"2024-02-01","model_mapping":"{}"}`)
	if got := supplyExtraFor(true, full); string(got) != `{"model_mapping":"{}","other":"2024-02-01"}` {
		t.Errorf("供应商 extra = %s; base_url 必须被剥掉", got)
	}
	if got := supplyExtraFor(false, full); string(got) != string(full) {
		t.Errorf("管理员 extra 应原样: %s", got)
	}
	if got := supplyExtraFor(true, nil); got != nil {
		t.Errorf("空 extra 应原样: %s", got)
	}
}
