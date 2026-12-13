package channels

import (
	"context"
	"slices"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
)

// A probe belongs to a credential, a signing region and an upstream model.
// Editing a channel must not transfer that result to a new route.
func verifiedBedrockModelsAfterEdit(before, after Spec, replacedKey bool) []string {
	if len(before.AWSVerifiedModels) == 0 || replacedKey || before.AWSRegion != after.AWSRegion || before.BaseURL != after.BaseURL {
		return nil
	}
	current := ModelList(after.Models)
	var retained []string
	for _, model := range before.AWSVerifiedModels {
		if slices.Contains(current, model) && upstreamTestModel(model, before.ModelMapping) == upstreamTestModel(model, after.ModelMapping) {
			retained = append(retained, model)
		}
	}
	return retained
}

// Only the bucket selected for this channel contributes regional model defaults.
func loadAWSBucketModelMappings(ctx context.Context, orm *gorm.DB, bucket string) (map[string]string, error) {
	if bucket == "" {
		return nil, nil
	}
	var redirect models.AWSModelRedirect
	err := orm.WithContext(ctx).Select("mappings").Where("code = ?", bucket).Limit(1).Find(&redirect).Error
	return redirect.Mappings, err
}
