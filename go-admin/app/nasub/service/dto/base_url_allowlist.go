package dto

type BaseURLCategory struct {
	Code     string   `json:"code"`
	Patterns []string `json:"patterns"`
}

type BaseURLAllowlistView struct {
	Categories []BaseURLCategory `json:"categories"`
}

type BaseURLAllowlistSaveReq struct {
	Patterns []string `json:"patterns" binding:"required"`
}
