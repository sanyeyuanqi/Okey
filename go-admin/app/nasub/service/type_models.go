package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/go-admin-team/go-admin-core/v2/sdk/service"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/audit"
	"go-admin/app/nasub/service/channels"
	"go-admin/app/nasub/service/dto"
)

// TypeModels is the per-supplier-type model whitelist CRUD（配置页为母子表：
// 左边供应商类型，右边该类型的模型清单）。一行一个渠道类型；无行 = 未
// 配置（模板表单该类型可自由填写模型）。清单只增不删：不要的模型停用
// （Disabled 子集），停用即退出可选范围、随时可启用；空清单仍被拒——
// 「解除限制」已下线，无行 = 未配置仍由迁移种子兜底。
type TypeModels struct {
	service.Service
}

// List 全部已配置的行（无分页：行数上限 = AllowedChannelTypes 的长度）。
func (e *TypeModels) List() ([]dto.TypeModelsView, error) {
	var rows []models.TypeModels
	if err := e.Orm.Order("channel_type").Find(&rows).Error; err != nil {
		e.Log.Errorf("nasub type models list: %s", err)
		return nil, err
	}
	out := make([]dto.TypeModelsView, len(rows))
	for i, r := range rows {
		out[i] = dto.TypeModelsView{ChannelType: r.ChannelType, Models: r.Models, Disabled: r.Disabled}
		if r.ChannelType == models.OpenRouterChannelType {
			out[i] = openRouterModelsView(r)
		}
	}
	return out, nil
}

const maxTypeModels = models.MaxTypeModels

// Save 保存一个类型的清单：upsert（trim/去重后落库）。models 为全量名单，
// 空清单被拒；disabled 为其中停用中的部分（不逐名校验即拒绝，不在清单里
// 的名字忽略），全部停用被拒——至少留一个启用中的模型。类型号段共用
// models.AllowedChannelTypes（模板校验与迁移同源，别处不要另抄一份）。
func (e *TypeModels) Save(ctx context.Context, req dto.TypeModelsSaveReq, by int, byName string) error {
	if req.CategoryCode != "" {
		return e.saveCategory(ctx, req, by, byName)
	}
	if req.ChannelType == models.OpenRouterChannelType {
		_, err := e.SaveOpenRouter(ctx, req, by, byName)
		return err
	}
	if !slices.Contains(models.AllowedChannelTypes, req.ChannelType) {
		return ValidationError{errors.New("不支持的供应商类型（仅 OpenAI/Azure/Anthropic/OpenRouter/Gemini/AWS/VertexAI）")}
	}
	names, offList, err := typeModelSelection(req.Models, req.Disabled)
	if err != nil {
		return err
	}
	joined, joinedOff := strings.Join(names, ","), strings.Join(offList, ",")
	var row models.TypeModels
	err = e.Orm.WithContext(ctx).Where("channel_type = ?", req.ChannelType).First(&row).Error
	switch {
	case err == nil:
		row.Models, row.Disabled = joined, joinedOff
		row.UpdateBy = by
		if err := e.Orm.WithContext(ctx).Save(&row).Error; err != nil {
			return err
		}
	case errors.Is(err, gorm.ErrRecordNotFound):
		row = models.TypeModels{ChannelType: req.ChannelType, Models: joined, Disabled: joinedOff}
		row.CreateBy = by
		if err := e.Orm.WithContext(ctx).Create(&row).Error; err != nil {
			return err
		}
	default:
		return err
	}
	_ = audit.Write(ctx, e.Orm, audit.Record{ActorID: by, ActorName: byName, Action: "type_models.save",
		Target: "type_models", TargetID: strconv.Itoa(req.ChannelType), Success: true,
		Detail: audit.Detail{"channel_type": req.ChannelType, "models": joined, "count": len(names),
			"enabled": len(names) - len(offList), "disabled": len(offList)}})
	return nil
}

// Both numeric and supplementary categories share exactly the same model
// validation and disabled-subset rules. Their storage/consumers stay separate.
func typeModelSelection(all, disabled string) ([]string, []string, error) {
	names := channels.ModelList(all)
	for _, n := range names {
		if err := validModelName(n); err != nil {
			return nil, nil, err
		}
	}
	if len(names) > maxTypeModels {
		return nil, nil, ValidationError{fmt.Errorf("模型数超过上限 %d", maxTypeModels)}
	}
	if len(names) == 0 {
		return nil, nil, ValidationError{errors.New("清单不能为空：该类型必须保留可选模型（如需还原名单请重置数据）")}
	}
	// 停用名单 ⊆ 清单：校验过的名字收敛进集合，其余忽略（停用是清单的
	// 子集状态，不是独立名单——保存永远以全量名单为准）
	off := map[string]bool{}
	for _, n := range channels.ModelList(disabled) {
		if err := validModelName(n); err != nil {
			return nil, nil, err
		}
		if slices.Contains(names, n) {
			off[n] = true
		}
	}
	var offList []string
	for _, n := range names {
		if off[n] {
			offList = append(offList, n)
		}
	}
	if len(offList) >= len(names) {
		return nil, nil, ValidationError{errors.New("至少保留一个启用中的模型：清单不允许全部停用")}
	}
	return names, offList, nil
}

func validModelName(name string) error {
	if err := models.ValidateModelName(name); err != nil {
		return ValidationError{err}
	}
	return nil
}
