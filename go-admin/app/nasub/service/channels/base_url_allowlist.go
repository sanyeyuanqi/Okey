package channels

import (
	"context"
	"net/http"

	"gorm.io/gorm"

	"go-admin/app/nasub/service/baseurl"
)

func parseConfiguredAWSProxyKey(ctx context.Context, db *gorm.DB, key string) (string, string, error) {
	rules, err := baseurl.Load(ctx, db, baseurl.AWS)
	if err != nil {
		return "", "", err
	}
	return parseAwsClaudeProxyKey(key, rules)
}

func validatedAzureEndpoint(ctx context.Context, db *gorm.DB, raw string) (string, error) {
	rules, err := baseurl.Load(ctx, db, baseurl.Azure)
	if err != nil {
		return "", err
	}
	address, ok := baseurl.Endpoint(baseurl.Azure, raw, rules)
	if !ok {
		return "", uploadPrecheckErrf(http.StatusBadRequest, "Azure 渠道 Base URL 不在白名单内")
	}
	return address, nil
}
