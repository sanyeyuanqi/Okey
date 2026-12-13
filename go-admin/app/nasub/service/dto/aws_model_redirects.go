package dto

type AWSBucketRedirect struct {
	Code     string            `json:"code"`
	Mappings map[string]string `json:"mappings"`
}

type AWSModelRedirectSettings struct {
	Buckets []AWSBucketRedirect `json:"buckets"`
}
