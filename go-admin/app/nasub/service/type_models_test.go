package service

import (
	"context"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/glebarez/sqlite"
	sdkservice "github.com/go-admin-team/go-admin-core/v2/sdk/service"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/dto"
)

var typeModelsDBRun atomic.Uint64

func newTypeModelsDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"-"+strconv.FormatUint(typeModelsDBRun.Add(1), 10)+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := db.AutoMigrate(&models.TypeModels{}, &models.ChannelGroup{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

func typeModelsSvc(db *gorm.DB) *TypeModels {
	return &TypeModels{Service: sdkservice.Service{Orm: db}}
}

// Save 的号段与名称校验、trim/去重、upsert 生命周期，空清单拒绝，以及
// 停用名单的收敛（子集化）与「至少留一个启用」约束。
func TestTypeModelsSaveLifecycle(t *testing.T) {
	db := newTypeModelsDB(t)
	s := typeModelsSvc(db)
	ctx := context.Background()

	// 非白名单渠道类型（号段共用 models.AllowedChannelTypes）
	if err := s.Save(ctx, dtoSave(99, "gpt-4o", ""), 1, "ops"); err == nil || !isValidation(err) {
		t.Fatalf("type 99: want ValidationError, got %v", err)
	}
	// 模型名含空白
	if err := s.Save(ctx, dtoSave(14, "claude opus", ""), 1, "ops"); err == nil || !isValidation(err) {
		t.Fatalf("space in name: want ValidationError, got %v", err)
	}
	// 模型名过长
	if err := s.Save(ctx, dtoSave(14, strings.Repeat("a", 129), ""), 1, "ops"); err == nil || !isValidation(err) {
		t.Fatalf("long name: want ValidationError, got %v", err)
	}

	// trim + 去重 + 逗号切分
	if err := s.Save(ctx, dtoSave(14, "claude-opus-4, claude-sonnet-4 ,claude-opus-4", ""), 1, "ops"); err != nil {
		t.Fatalf("save: %v", err)
	}
	var row models.TypeModels
	if err := db.Where("channel_type = ?", 14).First(&row).Error; err != nil {
		t.Fatalf("load: %v", err)
	}
	if row.Models != "claude-opus-4,claude-sonnet-4" {
		t.Fatalf("stored %q, want trimmed deduped list", row.Models)
	}

	// 停用名单：trim/去重后子集化落库（不在清单里的名字忽略），按清单序保存
	if err := s.Save(ctx, dtoSave(14, "claude-opus-4,claude-sonnet-4", " claude-sonnet-4 , gpt-4o,claude-sonnet-4"), 2, "ops2"); err != nil {
		t.Fatalf("save with disabled: %v", err)
	}
	if err := db.Where("channel_type = ?", 14).First(&row).Error; err != nil {
		t.Fatalf("load: %v", err)
	}
	if row.Disabled != "claude-sonnet-4" {
		t.Fatalf("stored disabled %q, want subset in list order", row.Disabled)
	}
	if row.Models != "claude-opus-4,claude-sonnet-4" {
		t.Fatalf("stored %q, want full list unchanged", row.Models)
	}

	// List 回视图（含停用）
	list, err := s.List()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != 1 || list[0].ChannelType != 14 || list[0].Models != "claude-opus-4,claude-sonnet-4" || list[0].Disabled != "claude-sonnet-4" {
		t.Fatalf("list = %+v, want the one row with disabled", list)
	}

	// 全部停用被拒：至少留一个启用中的模型（清单不删除，停用是唯一「移出」手段）
	if err := s.Save(ctx, dtoSave(14, "claude-opus-4,claude-sonnet-4", "claude-opus-4,claude-sonnet-4"), 1, "ops"); err == nil || !isValidation(err) {
		t.Fatalf("disable-all: want ValidationError, got %v", err)
	}
	// 停用名单里的名字不合法同样被拒（与清单同一条校验）
	if err := s.Save(ctx, dtoSave(14, "claude-opus-4,claude-sonnet-4", "claude opus"), 1, "ops"); err == nil || !isValidation(err) {
		t.Fatalf("invalid disabled name: want ValidationError, got %v", err)
	}

	// 再存 = 更新（不叠行）：启用回来即停用集清空
	if err := s.Save(ctx, dtoSave(14, "claude-haiku", ""), 2, "ops2"); err != nil {
		t.Fatalf("update: %v", err)
	}
	var count int64
	if err := db.Model(&models.TypeModels{}).Where("channel_type = ?", 14).Count(&count).Error; err != nil {
		t.Fatalf("count: %v", err)
	}
	if count != 1 {
		t.Fatalf("rows for type 14: %d, want 1", count)
	}
	if err := db.Where("channel_type = ?", 14).First(&row).Error; err != nil {
		t.Fatalf("load: %v", err)
	}
	if row.Models != "claude-haiku" || row.Disabled != "" {
		t.Fatalf("row not updated in place: models=%q disabled=%q", row.Models, row.Disabled)
	}

	// 空清单被拒：「解除限制」已下线，已配置的类型必须保留可选模型
	if err := s.Save(ctx, dtoSave(14, "  ", ""), 1, "ops"); err == nil || !isValidation(err) {
		t.Fatalf("empty save: want ValidationError, got %v", err)
	}
	// 拒绝不清行：原配置原样保留
	var kept models.TypeModels
	if err := db.Where("channel_type = ?", 14).First(&kept).Error; err != nil {
		t.Fatalf("row vanished after empty save: %v", err)
	}
	if kept.Models != "claude-haiku" {
		t.Fatalf("kept %q, want the prior list", kept.Models)
	}
}

// 超过上限的清单被拒（一条就够造出 201 个名字）。
func TestTypeModelsSaveCap(t *testing.T) {
	db := newTypeModelsDB(t)
	s := typeModelsSvc(db)
	names := make([]string, 201)
	for i := range names {
		names[i] = "m" + strconv.Itoa(i)
	}
	if err := s.Save(context.Background(), dtoSave(1, strings.Join(names, ","), ""), 1, "ops"); err == nil || !isValidation(err) {
		t.Fatalf("201 models: want ValidationError, got %v", err)
	}
}

func dtoSave(channelType int, models, disabled string) dto.TypeModelsSaveReq {
	return dto.TypeModelsSaveReq{ChannelType: channelType, Models: models, Disabled: disabled}
}

func isValidation(err error) bool {
	_, ok := err.(ValidationError)
	return ok
}
