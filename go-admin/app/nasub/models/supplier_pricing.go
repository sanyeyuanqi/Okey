package models

import "time"

type SupplierGroup struct {
	Id        int       `gorm:"primaryKey" json:"id"`
	Name      string    `gorm:"size:80;not null;uniqueIndex" json:"name"`
	CreatedAt time.Time `json:"-"`
}

func (SupplierGroup) TableName() string { return "nasub_supplier_group" }

type SupplierGroupMember struct {
	UserID  int `gorm:"primaryKey;autoIncrement:false"`
	GroupID int `gorm:"index;not null"`
}

func (SupplierGroupMember) TableName() string { return "nasub_supplier_group_member" }

// SupplierGroupChange keeps the affiliation in effect at the time of usage.
// GroupID 0 records the removal of an affiliation.
type SupplierGroupChange struct {
	Id       int   `gorm:"primaryKey"`
	UserID   int   `gorm:"index:idx_supplier_group_effective,priority:1;not null"`
	GroupID  int   `gorm:"not null"`
	StartsAt int64 `gorm:"index:idx_supplier_group_effective,priority:2;not null"`
}

func (SupplierGroupChange) TableName() string { return "nasub_supplier_group_change" }

const (
	QuoteUnitDiscount  = "discount"
	QuoteUnitCNYPerUSD = "cny_per_usd"
	QuoteModeFlat      = "flat"
	QuoteModeTiered    = "tiered"
)

type QuoteTier struct {
	FromAmount float64 `json:"fromAmount"`
	Rate       float64 `json:"rate"`
}

type ModelQuote struct {
	BatchID       string      `gorm:"size:36;not null;default:''" json:"batchId,omitempty"`
	Actor         string      `gorm:"size:128;not null;default:''" json:"actor,omitempty"`
	PriceUnit     string      `gorm:"size:16;not null;default:discount" json:"priceUnit"`
	PriceMode     string      `gorm:"size:12;not null;default:flat" json:"priceMode"`
	Tiers         []QuoteTier `gorm:"serializer:json;type:text" json:"tiers,omitempty"`
	Id            int         `gorm:"primaryKey" json:"id"`
	GroupID       int         `gorm:"index:idx_nasub_quote_scope,priority:1;not null" json:"groupId"`
	ChannelType   int         `gorm:"index:idx_nasub_quote_scope,priority:2;not null" json:"channelType"`
	Model         string      `gorm:"size:64;index:idx_nasub_quote_scope,priority:3;not null" json:"model"`
	Rate          float64     `gorm:"type:decimal(7,4);not null" json:"rate"`
	EffectiveFrom string      `gorm:"size:10;index:idx_nasub_quote_scope,priority:4;not null" json:"effectiveFrom"`
	EffectiveTo   *string     `gorm:"size:10" json:"effectiveTo"`
	Note          string      `gorm:"size:300;not null" json:"note"`
	UpdatedAt     time.Time   `json:"updatedAt"`
}

func (ModelQuote) TableName() string { return "nasub_model_quote" }

type ModelQuoteHistory struct {
	BatchID       string      `gorm:"size:36;not null;default:''" json:"batchId,omitempty"`
	PriceUnit     string      `gorm:"size:16;not null;default:discount" json:"priceUnit"`
	PriceMode     string      `gorm:"size:12;not null;default:flat" json:"priceMode"`
	Tiers         []QuoteTier `gorm:"serializer:json;type:text" json:"tiers,omitempty"`
	Id            int         `gorm:"primaryKey" json:"id"`
	QuoteID       int         `gorm:"index;not null" json:"quoteId"`
	GroupID       int         `gorm:"index;not null" json:"groupId"`
	ChannelType   int         `json:"channelType"`
	Model         string      `gorm:"size:64" json:"model"`
	Rate          float64     `gorm:"type:decimal(7,4);not null" json:"rate"`
	EffectiveFrom string      `gorm:"size:10" json:"effectiveFrom"`
	EffectiveTo   *string     `gorm:"size:10" json:"effectiveTo"`
	OldEndDate    *string     `gorm:"size:10" json:"oldEndDate"`
	Action        string      `gorm:"size:12" json:"action"`
	Note          string      `gorm:"size:300" json:"note"`
	Actor         string      `gorm:"size:128" json:"actor"`
	CreatedAt     time.Time   `json:"createdAt"`
}

func (ModelQuoteHistory) TableName() string { return "nasub_model_quote_history" }
