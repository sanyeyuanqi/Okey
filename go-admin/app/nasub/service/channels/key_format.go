package channels

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"unicode"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/newapi"
)

const (
	typeOpenAI     = 1
	typeAnthropic  = 14
	typeOpenRouter = 20
	typeAIStudio   = 24
)

var awsAccessKeyID = regexp.MustCompile(`^(AKIA|ASIA)[A-Z0-9]{16}$`)
var bedrockRegion = regexp.MustCompile(`^[a-z]{2}(?:-[a-z0-9]+)+-[0-9]+$`)
var previewableToken = regexp.MustCompile(`^[a-zA-Z0-9_-]{16,}[a-zA-Z0-9]{4}$`)

// Only single opaque tokens get a four-character hint. Structured credentials
// and key lists carry no displayable suffix.
func keyDisplaySuffix(key string) string {
	if !previewableToken.MatchString(key) {
		return ""
	}
	return key[len(key)-4:]
}

func isBareToken(key string) bool {
	if key == "" || strings.ContainsAny(key, "|,{}[]\"") ||
		strings.IndexFunc(key, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return false
	}
	lower := strings.ToLower(key)
	return !strings.HasPrefix(lower, "https://") && !strings.HasPrefix(lower, "http://")
}

// Stable prefixes only identify clear mismatches. Unrecognized values still
// reach the selected adapter, which owns actual credential authentication.
func tokenProvider(key string) int {
	switch {
	case strings.HasPrefix(key, "sk-ant-"):
		return typeAnthropic
	case strings.HasPrefix(key, "sk-or-"):
		return typeOpenRouter
	case vercelGatewayKey.MatchString(key):
		return models.ChannelTypeVercelClaude
	case strings.HasPrefix(key, "AIza"):
		return typeAIStudio
	case strings.HasPrefix(key, "sk-proj-"), strings.HasPrefix(key, "sk-svcacct-"):
		return typeOpenAI
	case strings.HasPrefix(key, "ABSK"), awsAccessKeyID.MatchString(key):
		return typeAWS
	default:
		return 0
	}
}

// Vertex aggregate input has one validated service-account object per line.
// New API expects an array even when the aggregate contains one account.
func vertexWireKey(key, mode string) string {
	if mode == "multi_to_single" {
		return "[" + strings.ReplaceAll(key, "\n", ",") + "]"
	}
	return key
}

func validVertexCredential(key string) bool {
	var account map[string]json.RawMessage
	if json.Unmarshal([]byte(key), &account) != nil {
		return false
	}
	for _, field := range []string{"project_id", "private_key", "client_email"} {
		var value string
		if json.Unmarshal(account[field], &value) != nil || strings.TrimSpace(value) == "" {
			return false
		}
	}
	return true
}

// Claude service accounts are reduced to approved JWT fields before sending.
// API-key mode uses the same opaque Google token format on both Vertex categories.
func normalizeVertexKey(req CreateRequest, extra newapi.Extra, key string) (string, error) {
	apiKey := extra.Public().VertexKeyType == "api_key"
	if req.Type == models.ChannelTypeVertexClaude && !apiKey {
		return normalizeVertexClaudeCredentials(key, req.Mode)
	}
	entries := []string{key}
	if req.Mode == "batch" || req.Mode == "multi_to_single" {
		entries = strings.Split(key, "\n")
	}
	for i, entry := range entries {
		if apiKey {
			if provider := tokenProvider(entry); !isBareToken(entry) || provider != 0 && provider != typeAIStudio {
				return "", uploadPrecheckErrf(http.StatusBadRequest, "第 %d 行须填写一把 Vertex AI 使用的 Google API 密钥", i+1)
			}
		} else if !validVertexCredential(entry) {
			return "", uploadPrecheckErrf(http.StatusBadRequest, "第 %d 个 Vertex AI 服务账号凭据须为包含 project_id、private_key、client_email 的 JSON 对象", i+1)
		}
	}
	return key, nil
}

func validateUploadKeyFormat(req CreateRequest, extra newapi.Extra, key string) error {
	switch req.Type {
	case models.ChannelTypeVercelClaude:
		for i, line := range strings.Split(key, "\n") {
			if !vercelGatewayKey.MatchString(line) {
				return uploadPrecheckErrf(http.StatusBadRequest, "第 %d 行须填写 Vercel AI Gateway API 密钥", i+1)
			}
		}
	case typeVertex, models.ChannelTypeVertexClaude:
		_, err := normalizeVertexKey(req, extra, key)
		return err
	case typeOpenAI, typeAnthropic, typeOpenRouter, typeAIStudio:
		for i, line := range strings.Split(key, "\n") {
			if provider := tokenProvider(line); !isBareToken(line) || provider != 0 && provider != req.Type {
				return uploadPrecheckErrf(http.StatusBadRequest, "第 %d 行密钥格式与所选渠道分类不符，请每行只填写该分类的一把 API 密钥", i+1)
			}
		}
	case typeAWS:
		if req.usesBedrockCategoryRules() {
			if req.KeyMode == "claude_proxy" {
				return uploadPrecheckErrf(http.StatusBadRequest, "AWS Bedrock 分类支持 AK|SK 和 ABSK 密钥，不支持 Claude 代理模式")
			}
			_, err := parseBedrockUploadKeys(key, true)
			return err
		}
		if req.KeyMode == "claude_proxy" {
			return nil // key and allowlisted endpoint are validated together by the proxy parser
		}
		for i, line := range strings.Split(key, "\n") {
			if _, err := parseBedrockKeys(line); err != nil {
				return uploadPrecheckErrf(http.StatusBadRequest, "第 %d 行 Bedrock 密钥格式有误，请填写 AK|SK 或 Bedrock API Key，可在末尾追加 |区域（如 us-east-1）", i+1)
			}
		}
		if req.Mode == "multi_to_single" && !usesLegacyBedrockToken(key) {
			_, err := parseBedrockKeys(key)
			return err
		}
	}
	return nil
}
