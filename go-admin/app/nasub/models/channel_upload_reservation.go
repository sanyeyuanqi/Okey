package models

// ChannelUploadReservation binds one pending upstream creation to its local
// channel ID. Only the non-secret placement marker and batch label survive
// a crash between the remote write and the final local commit.
type ChannelUploadReservation struct {
	Remark    string `gorm:"primaryKey;size:64"`
	ChannelID int    `gorm:"uniqueIndex;not null"`
	Label     string `gorm:"size:64;not null"`
}

func (*ChannelUploadReservation) TableName() string { return "nasub_channel_upload_reservation" }
