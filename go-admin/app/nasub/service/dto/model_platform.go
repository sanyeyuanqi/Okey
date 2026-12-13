package dto

import "go-admin/app/nasub/models"

type UploadPlatformView struct {
	ID         int                  `json:"id"`
	Name       string               `json:"name"`
	Code       string               `json:"code"`
	Categories []UploadCategoryView `json:"categories"`
}

type UploadCategoryView struct {
	models.ModelCategoryDefinition
	Models []string `json:"models"`
}

type ModelPlatformView struct {
	ID            int      `json:"id"`
	Name          string   `json:"name"`
	Code          string   `json:"code"`
	Enabled       bool     `json:"enabled"`
	CategoryCodes []string `json:"categoryCodes"`
}

type ModelPlatformSaveReq struct {
	Name          string   `json:"name"`
	Code          string   `json:"code"`
	CategoryCodes []string `json:"categoryCodes"`
}

type ModelPlatformStatusReq struct {
	Enabled *bool `json:"enabled"`
}

type ModelPlatformCategoryCreateReq struct {
	Name string `json:"name"`
	Code string `json:"code"`
}
