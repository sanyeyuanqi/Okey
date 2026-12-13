package channels

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"strings"

	"gorm.io/gorm"

	"go-admin/app/nasub/service/baseurl"
	"go-admin/app/nasub/service/newapi"
)

var foundryResource = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
var vertexRegion = regexp.MustCompile(`^(?:global|[a-z]+(?:-[a-z0-9]+)*-[a-z]+[0-9]+)$`)
var vertexProjectID = regexp.MustCompile(`^(?:[a-z][a-z0-9-]{4,28}[a-z0-9]|[1-9][0-9]{0,18})$`)
var vercelGatewayKey = regexp.MustCompile(`^(?:vck_|gw_)[A-Za-z0-9_-]+$`)

func foundryClaudeEndpoint(resource string) (string, bool) {
	if foundryResource.MatchString(strings.ToLower(resource)) {
		resource += ".services.ai.azure.com"
	}
	address, ok := baseurl.Endpoint(baseurl.Azure, resource, []string{"*.services.ai.azure.com"})
	if !ok {
		return "", false
	}
	u, err := url.Parse(address)
	if err != nil {
		return "", false
	}
	switch u.EscapedPath() {
	case "", "/anthropic", "/anthropic/v1", "/anthropic/v1/messages":
		return "https://" + u.Host + "/anthropic", true
	default:
		return "", false
	}
}

func parseConfiguredAzureClaudeKey(ctx context.Context, db *gorm.DB, raw string) (string, string, error) {
	lines := strings.Split(raw, "\n")
	keys := make([]string, 0, len(lines))
	var baseURL string
	for i, line := range lines {
		parts := strings.Split(line, "|")
		if len(parts) != 2 && len(parts) != 3 || len(parts) == 3 && !isBareToken(strings.TrimSpace(parts[2])) {
			return "", "", uploadPrecheckErrf(400, "第 %d 行 Azure Claude 密钥格式须为 资源|密钥，也可在末尾附加版本", i+1)
		}
		key := strings.TrimSpace(parts[1])
		if !isBareToken(key) || tokenProvider(key) != 0 {
			return "", "", uploadPrecheckErrf(400, "第 %d 行须填写 Azure Foundry 部署的 API 密钥", i+1)
		}
		endpoint, ok := foundryClaudeEndpoint(strings.TrimSpace(parts[0]))
		if !ok {
			return "", "", uploadPrecheckErrf(400, "第 %d 行请填写 Azure Foundry 资源名或官方 Claude 部署地址", i+1)
		}
		if i > 0 && endpoint != baseURL {
			return "", "", uploadPrecheckErrf(400, "Azure Claude 多密钥须属于同一个 Foundry 资源（第 %d 行）", i+1)
		}
		baseURL = endpoint
		keys = append(keys, key)
	}
	address, err := validatedAzureEndpoint(ctx, db, baseURL)
	if err != nil {
		return "", "", err
	}
	return strings.Join(keys, "\n"), address, nil
}

// Only service-account fields used for JWT authentication are forwarded.
// In particular, a pasted credential cannot choose the token exchange host.
func normalizeVertexClaudeCredentials(key, mode string) (string, error) {
	entries := []string{key}
	if mode == "multi_to_single" || mode == "batch" {
		entries = strings.Split(key, "\n")
	}
	for i, entry := range entries {
		var fields map[string]json.RawMessage
		if json.Unmarshal([]byte(entry), &fields) != nil {
			return "", uploadPrecheckErrf(400, "第 %d 个 Vertex AI Claude 凭据须为服务账号 JSON", i+1)
		}
		credential := make(map[string]string)
		for _, name := range []string{"type", "project_id", "private_key_id", "private_key", "client_email", "client_id", "token_uri"} {
			if raw, exists := fields[name]; exists {
				var value string
				if json.Unmarshal(raw, &value) != nil {
					return "", uploadPrecheckErrf(400, "第 %d 个 Vertex AI Claude 凭据的 %s 无效", i+1, name)
				}
				credential[name] = value
			}
		}
		for _, name := range []string{"project_id", "private_key", "client_email"} {
			if strings.TrimSpace(credential[name]) == "" {
				return "", uploadPrecheckErrf(400, "第 %d 个 Vertex AI Claude 凭据缺少 %s", i+1, name)
			}
		}
		if kind, set := credential["type"]; set && kind != "service_account" {
			return "", uploadPrecheckErrf(400, "第 %d 个 Vertex AI Claude 凭据须为 service_account 类型", i+1)
		}
		switch credential["token_uri"] {
		case "", "https://oauth2.googleapis.com/token", "https://accounts.google.com/o/oauth2/token", "https://www.googleapis.com/oauth2/v4/token":
			credential["type"] = "service_account"
			credential["token_uri"] = "https://oauth2.googleapis.com/token"
		default:
			return "", uploadPrecheckErrf(400, "第 %d 个 Vertex AI Claude 凭据的 token_uri 须为 Google 官方地址", i+1)
		}
		compact, _ := json.Marshal(credential)
		entries[i] = string(compact)
	}
	return strings.Join(entries, "\n"), nil
}

func normalizeVertexClaudeExtra(extra newapi.Extra) (newapi.Extra, error) {
	if extra.BaseURL != "" {
		return extra, errf(400, "Vertex AI Claude 使用 Google 官方地址")
	}
	var settings map[string]json.RawMessage
	if extra.Settings != "" {
		if err := json.Unmarshal([]byte(extra.Settings), &settings); err != nil || settings == nil {
			return extra, errf(400, "Vertex AI Claude 设置须为 JSON 对象")
		}
	}
	if settings == nil {
		settings = make(map[string]json.RawMessage)
	}
	if kind, set := settings["vertex_key_type"]; !set {
		settings["vertex_key_type"] = json.RawMessage(`"json"`)
	} else if string(kind) != `"json"` && string(kind) != `"api_key"` {
		return extra, errf(400, "Vertex AI Claude 密钥格式须为服务账号 JSON 或 API Key")
	}
	if raw, set := settings["vertex_project_id"]; set {
		var id *string
		if json.Unmarshal(raw, &id) != nil || id == nil || (*id != "" && !vertexProjectID.MatchString(*id)) {
			return extra, errf(400, "请填写有效的 Google Cloud 项目 ID 或数字项目编号")
		}
	}
	canonical, _ := json.Marshal(settings)
	extra.Settings = string(canonical)

	region := strings.TrimSpace(extra.Other)
	regions := map[string]string{}
	if strings.HasPrefix(region, "{") {
		if err := json.Unmarshal([]byte(region), &regions); err != nil {
			return extra, errf(400, "Vertex AI Claude 部署区域须为区域名或模型到区域的映射")
		}
	} else if region != "" {
		regions["default"] = region
	}
	if _, ok := regions["default"]; !ok {
		regions["default"] = "us-east5"
	}
	for _, value := range regions {
		if !vertexRegion.MatchString(value) {
			return extra, errf(400, "Vertex AI Claude 部署区域格式无效")
		}
	}
	canonical, _ = json.Marshal(regions)
	extra.Other = string(canonical)
	return extra, nil
}
