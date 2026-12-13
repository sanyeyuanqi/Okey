package models

import (
	"encoding/json"
	"time"
)

// A receipt can be read from any replica. Credentials, request bodies and
// proxy settings never enter this table or a durable work queue.
type ChannelUploadJob struct {
	ID           int64  `gorm:"primaryKey"`
	OwnerID      int64  `gorm:"not null;uniqueIndex:uidx_nasub_upload_job_owner_request;index:idx_upload_job_recent,priority:1"`
	RequestID    string `gorm:"size:64;not null;uniqueIndex:uidx_nasub_upload_job_owner_request"`
	Fingerprint  string `gorm:"size:64;not null"`
	CategoryCode string `gorm:"size:64"`
	Label        string `gorm:"size:160"`
	KeyCount     int
	Status       string `gorm:"size:12;not null"`
	RunToken     string `gorm:"size:36;not null"`
	LeaseUntil   int64
	SubmittedAt  time.Time       `gorm:"not null;index:idx_upload_job_recent,priority:2;index:idx_upload_job_expiry"`
	Result       json.RawMessage `gorm:"type:json"`
	ErrorCode    int
	ErrorText    string `gorm:"type:text"`
}

func (*ChannelUploadJob) TableName() string { return "nasub_channel_upload_job" }
