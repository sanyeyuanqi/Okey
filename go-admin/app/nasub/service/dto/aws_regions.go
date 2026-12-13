package dto

type AWSRegionBucket struct {
	Code    string   `json:"code"`
	Enabled bool     `json:"enabled"`
	Regions []string `json:"regions"`
}

type AWSRegionSettings struct {
	Buckets []AWSRegionBucket `json:"buckets"`
}

type AWSRegionSettingsSaveReq struct {
	Buckets []AWSRegionBucketInput `json:"buckets"`
}

type AWSRegionBucketInput struct {
	Code    string   `json:"code"`
	Enabled *bool    `json:"enabled"`
	Regions []string `json:"regions"`
}
