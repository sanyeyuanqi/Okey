package models

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"go-admin/common/models"
)

// MaxTypeModels is the per-category catalogue limit, including its subsets.
const MaxTypeModels = 200

// ValidateModelName checks public model IDs shared by catalogues and push rules.
// Commas delimit models in New API and whitespace prevents exact route matching.
func ValidateModelName(name string) error {
	if n := utf8.RuneCountInString(name); n < 1 || n > 128 {
		return errors.New("模型名须为 1–128 个字符")
	}
	if strings.ContainsFunc(name, unicode.IsSpace) || strings.ContainsFunc(name, unicode.IsControl) || strings.Contains(name, ",") {
		return fmt.Errorf("模型名 %s 含逗号、空白或控制字符", name)
	}
	return nil
}

// TypeModels is the per-supplier-type model whitelist: one row per channel
// type (供应商类型), listing the models a template of that type may pick
// from（模板表单的可选项，配置页为母子表：左类型右模型）。Models is
// comma-separated, the same shape Template.Models carries. An absent row —
// or an empty one — means the type is unrestricted: templates of that type
// keep free-text models（存量模板兼容，不回填清洗）。Disabled 同口径列出
// 停用中的模型：清单不删行，停用只是把名字从可选范围摘出去（随时可启）。
type TypeModels struct {
	models.Model
	ChannelType int    `gorm:"uniqueIndex"` // new-api 渠道号，见 AllowedChannelTypes
	Models      string `gorm:"type:text"`   // 逗号分隔的模型清单
	Disabled    string `gorm:"type:text"`   // 逗号分隔的停用模型（⊂ Models）
	models.ControlBy
	models.ModelTime
}

func (*TypeModels) TableName() string    { return "nasub_type_models" }
func (e *TypeModels) GetId() interface{} { return e.Id }
