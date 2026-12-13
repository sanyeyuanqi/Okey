package dto

import (
	"encoding/json"
	"time"

	"go-admin/app/nasub/models"
)

// PoolsGetPageReq 站点列表搜索。
type PoolsGetPageReq struct {
	Pagination `search:"-"`
	Name       string `form:"name" search:"type:contains;column:name;table:nasub_pool"`
	All        string `form:"all"` // ""=仅启用（默认），"disabled"=仅禁用，"all"=全部
}

func (m *PoolsGetPageReq) GetNeedSearch() interface{} { return *m }

// PoolsInsertReq / PoolsUpdateReq 共用的表单体：空值保留已存的密文
// （见 connection.Input）。Dialect 空保留已存（新建即 new-api）。
type PoolsControl struct {
	IntakeRevision       *int                     `json:"intake_revision"`
	CategoryRules        models.PoolCategoryRules `json:"category_rules"`
	Name                 string                   `json:"name"`
	AcceptedCategories   json.RawMessage          `json:"accepted_categories" swaggertype:"array,string"`
	PushPriority         json.RawMessage          `json:"push_priority" swaggertype:"integer"`
	PushWeight           json.RawMessage          `json:"push_weight" swaggertype:"integer"`
	AcceptNew            *bool                    `json:"accept_new"`
	BaseURL              string                   `json:"base_url"`
	PAT                  string                   `json:"pat"`
	AuthMode             string                   `json:"auth_mode"`
	NewAPIUser           *int                     `json:"new_api_user"`
	Dialect              string                   `json:"dialect"`
	ConfirmAddressChange bool                     `json:"confirm_address_change"`
}

type PoolsInsertReq struct {
	PoolsControl
}

type PoolsUpdateReq struct {
	PoolsControl
	Id int `uri:"id" json:"-"`
}

type PoolsGetReq struct {
	Id int `uri:"id"`
}

func (s *PoolsGetReq) GetId() interface{} { return s.Id }

type PoolCategoryOption struct {
	models.ModelCategoryDefinition
	// Only the detail view needs the selectable public model IDs.
	Models []string `json:"models,omitempty"`
}

// PoolView 是站点对外的全部：凭据只以"是否已设置"出现，
// 密文与 PAT 永不回显。
type PoolView struct {
	IntakeRevision     int                      `json:"intake_revision"`
	CategoryRules      models.PoolCategoryRules `json:"category_rules"`
	Id                 int                      `json:"id"`
	Name               string                   `json:"name"`
	BaseUrl            string                   `json:"base_url"`
	Dialect            string                   `json:"dialect"` // newapi / subapi（空 = new-api）
	AcceptNew          bool                     `json:"accept_new"`
	AcceptedCategories []string                 `json:"accepted_categories"`
	PushPriority       *int                     `json:"push_priority"`
	PushWeight         *int                     `json:"push_weight"`
	CategoryOptions    []PoolCategoryOption     `json:"category_options"`
	IntakeConfigured   bool                     `json:"intake_configured"`
	IntakeUpdatedAt    *time.Time               `json:"intake_updated_at"`
	IntakeUpdatedBy    string                   `json:"intake_updated_by"`
	QuotaPerUnit       float64                  `json:"quota_per_unit"`
	Version            int                      `json:"version"`
	PatSet             bool                     `json:"pat_set"`
	AuthMode           string                   `json:"auth_mode"`
	NewAPIUser         int                      `json:"new_api_user,omitempty"`
	LoginMode          bool                     `json:"login_mode"`       // 凭据为 登录用户名:密码（渠道禁用/删除受远端平台管控）
	Reason             string                   `json:"reason,omitempty"` // 空 = 可用
}

type PoolPushRuleHistory = models.PoolPushRuleHistory
