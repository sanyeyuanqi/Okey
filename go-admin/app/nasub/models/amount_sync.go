package models

// AmountSyncRequest is the singleton queue for extra consumption-log passes.
// Keeping it in the database lets any API replica enqueue for the elected writer.
type AmountSyncRequest struct {
	ID          int    `gorm:"primaryKey;autoIncrement:false"`
	Version     int64  `gorm:"not null;default:0"`
	State       string `gorm:"size:12;not null;default:idle"`
	RequestedAt int64  `gorm:"not null;default:0"`
	FinishedAt  int64  `gorm:"not null;default:0"`
}

func (*AmountSyncRequest) TableName() string { return "nasub_amount_sync_request" }
