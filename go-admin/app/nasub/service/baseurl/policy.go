package baseurl

import (
	"context"
	"errors"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"golang.org/x/net/publicsuffix"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
)

const AWS = "aws_bedrock"
const Azure = "azure_gpt"

var defaults = map[string][]string{
	AWS:   {"bedrock-mantle.{region}.api.aws", "bedrock-runtime.{region}.amazonaws.com", "aws-external-anthropic.{region}.api.aws"},
	Azure: {"*.openai.azure.com", "*.services.ai.azure.com", "*.cognitiveservices.azure.com", "*.api.cognitive.microsoft.com"},
}

var dnsLabel = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
var dnsSuffix = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
var awsRegion = regexp.MustCompile(`^[a-z]{2}(?:-[a-z0-9]+)+-[0-9]+$`)

func Load(ctx context.Context, db *gorm.DB, code string) ([]string, error) {
	fallback, ok := defaults[code]
	if !ok {
		return nil, errors.New("该分类不接受上传时填写的接口地址")
	}
	var row models.BaseURLAllowlist
	res := db.WithContext(ctx).Where("code = ?", code).Limit(1).Find(&row)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return slices.Clone(fallback), nil
	}
	return row.Patterns, nil
}

// Placeholders cover a single DNS label and must have a fixed registrable suffix.
func ValidPattern(pattern string) bool {
	labels := strings.Split(pattern, ".")
	if len(labels) < 2 || len(pattern) > 253 || !dnsSuffix.MatchString(labels[len(labels)-1]) || net.ParseIP(pattern) != nil {
		return false
	}
	wildcard := -1
	for i, label := range labels {
		switch label {
		case "*", "{region}":
			if wildcard >= 0 {
				return false
			}
			wildcard = i
		default:
			if !dnsLabel.MatchString(label) {
				return false
			}
		}
	}
	if wildcard < 0 {
		return true
	}
	suffix := strings.Join(labels[wildcard+1:], ".")
	public, icann := publicsuffix.PublicSuffix(suffix)
	return strings.Contains(suffix, ".") && (!icann || suffix != public)
}

func matches(pattern, host string) bool {
	rule, parts := strings.Split(pattern, "."), strings.Split(host, ".")
	if len(rule) != len(parts) {
		return false
	}
	for i, label := range parts {
		if !dnsLabel.MatchString(label) {
			return false
		}
		switch rule[i] {
		case "*":
		case "{region}":
			if !awsRegion.MatchString(label) {
				return false
			}
		default:
			if rule[i] != label {
				return false
			}
		}
	}
	return true
}

// Endpoint returns the normalized HTTPS address. Validate the parsed authority,
// never a suffix of the unparsed URL. Azure deployments may include a path.
func Endpoint(code, raw string, patterns []string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if strings.ContainsAny(raw, "\\?#") {
		return "", false
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Opaque != "" {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if !strings.EqualFold(u.Host, host) && !strings.EqualFold(u.Host, host+":443") {
		return "", false
	}
	if code == AWS && u.Path != "" && u.Path != "/" {
		return "", false
	}
	for _, pattern := range patterns {
		if matches(pattern, host) {
			u.Host = host
			return strings.TrimRight(u.String(), "/"), true
		}
	}
	return "", false
}
