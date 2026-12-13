package dto

// AdminSubAccountsGetPageReq uses the bounded nasub pagination contract.
type AdminSubAccountsGetPageReq struct {
	Pagination
	Username string `form:"username"`
	NickName string `form:"nickName"`
	Status   string `form:"status"`
	ParentID int    `form:"parentId"`
}

type AdminSubAccountView struct {
	UserID         int    `json:"userId"`
	Username       string `json:"username"`
	NickName       string `json:"nickName"`
	Status         string `json:"status"`
	ParentID       int    `json:"parentId"`
	ParentUsername string `json:"parentUsername"`
	ParentNickName string `json:"parentNickName"`
	// Channels counts live channel rows, rather than upload batches. UsedUSD
	// includes historical owned channels; nil means conversion/snapshots unknown.
	Channels int64    `json:"channels"`
	UsedUSD  *float64 `json:"usedUsd"`
	MadeAt   int64    `json:"madeAt"`
}

type AdminSubAccountCreateReq struct {
	Username string `json:"username"`
	NickName string `json:"nickName"`
	ParentID int    `json:"parentId"`
}

type AdminSubAccountUpdateReq struct {
	ID       int    `uri:"id" json:"-"`
	NickName string `json:"nickName"`
	Password string `json:"password"`
	Status   string `json:"status"`
}
