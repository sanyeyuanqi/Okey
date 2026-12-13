package channels

import (
	"context"
	"net/http"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
)

// SyncKeyRedirects uses the same fan-out, billing safeguards, and retry flags
// as a normal edit. The browser never supplies the upstream mapping or key.
func (s Service) SyncKeyRedirects(ctx context.Context, c Caller, id int) ([]int64, error) {
	if c.Supplier || c.UserID <= 0 || !c.AllData {
		return nil, errf(http.StatusForbidden, "仅全部数据管理员可同步重定向")
	}
	return s.editChannel(ctx, c, id, "", nil, nil, RelayPolicy{}, int(c.UserID), c.Username, true)
}

func currentKeyRedirects(ctx context.Context, db *gorm.DB, spec Spec) (string, error) {
	channelType := spec.Type
	if spec.UploadCategory != "" {
		code := models.CanonicalModelCategoryCode(spec.UploadCategory)
		channelType = 0
		for _, category := range models.ConfigurableModelCategories() {
			if category.Code == code && category.UploadSupported {
				channelType = category.ChannelType
				break
			}
		}
	}
	mappings, err := loadCategoryModelMappings(ctx, db, channelType)
	if err != nil {
		return "", err
	}
	if channelType == typeAWS && spec.AWSBucket != "" {
		regional, err := loadAWSBucketModelMappings(ctx, db, spec.AWSBucket)
		if err != nil {
			return "", err
		}
		mappings = bedrockRegionMappings(mappings, regional)
	}
	// An unconfigured category must not erase the channel's current overrides.
	mapping, err := selectedModelMapping("", spec.Models, mappings)
	if err != nil {
		return "", err
	}
	if mapping == "" {
		return "", errf(http.StatusConflict, "当前分类或区域没有适用于该渠道的重定向")
	}
	return mapping, nil
}
