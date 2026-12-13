package channels

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/runtime"
	"go-admin/app/nasub/service/audit"
	"go-admin/app/nasub/service/baseurl"
	"go-admin/app/nasub/service/newapi"
)

const directTestTimeout = 30 * time.Second

var errDirectUnsupported = errors.New("该类型暂不支持直接测官方，请使用经 New API 测试")
var errDirectOrigin = errors.New("渠道未配置该平台的官方地址")

type DirectKeyResult struct {
	KeyIndex int     `json:"key_index"`
	Model    string  `json:"model"`
	OK       bool    `json:"ok"`
	Status   string  `json:"status"`
	Secs     float64 `json:"secs"`
	Msg      string  `json:"msg,omitempty"`
}

// Older Claude channels share the Anthropic adapter. Their intake category
// still identifies which provider issued the credential.
func directIntakeType(sp Spec) int {
	if sp.Type == typeAnthropic {
		switch sp.UploadCategory {
		case "azure_claude":
			return models.ChannelTypeAzureClaude
		case "vercel_claude":
			return models.ChannelTypeVercelClaude
		case "google_vt_claude":
			return models.ChannelTypeVertexClaude
		}
	}
	return sp.Type
}

func directOfficialBase(ctype int, raw string) (string, error) {
	var official string
	switch ctype {
	case 1:
		official = "https://api.openai.com"
	case typeAnthropic:
		official = "https://api.anthropic.com"
	case 20:
		official = "https://openrouter.ai/api"
	case 24:
		official = "https://generativelanguage.googleapis.com"
	case models.ChannelTypeVercelClaude:
		official = "https://ai-gateway.vercel.sh"
	case models.ChannelTypeAzureClaude:
		if raw != "" {
			if base, ok := foundryClaudeEndpoint(raw); ok {
				return base, nil
			}
		}
		return "", errDirectOrigin
	case typeAzure:
		address, ok := baseurl.Endpoint(baseurl.Azure, raw, []string{
			"*.openai.azure.com", "*.services.ai.azure.com", "*.cognitiveservices.azure.com", "*.api.cognitive.microsoft.com",
		})
		if !ok {
			return "", errDirectOrigin
		}
		u, err := url.Parse(address)
		if err != nil {
			return "", errDirectOrigin
		}
		return "https://" + u.Host, nil
	default:
		return "", errDirectUnsupported
	}
	// Non-resource providers have one official origin. In particular, never
	// derive the official request's authority or path from a custom relay.
	return official, nil
}

type directReq struct {
	url     string
	headers map[string]string
	body    any
}

func buildDirectRequest(ctype int, chIn newapi.ChannelInput, model, content, key string) (*directReq, error) {
	base, err := directOfficialBase(ctype, chIn.BaseURL)
	if err != nil {
		return nil, err
	}
	model = upstreamTestModel(model, chIn.ModelMapping)
	messages := []map[string]string{{"role": "user", "content": content}}
	switch upstreamChannelType(ctype) {
	case 1, 20:
		tokenLimit := "max_completion_tokens"
		if ctype == 20 {
			tokenLimit = "max_tokens"
		}
		return &directReq{url: base + "/v1/chat/completions",
			headers: map[string]string{"Authorization": "Bearer " + key},
			body:    map[string]any{"model": model, tokenLimit: 16, "stream": false, "messages": messages}}, nil
	case typeAzure:
		apiVer := strings.TrimSpace(chIn.Other)
		if apiVer == "" {
			apiVer = "2024-02-01"
		}
		return &directReq{url: fmt.Sprintf("%s/openai/deployments/%s/chat/completions?api-version=%s",
			base, url.PathEscape(model), url.QueryEscape(apiVer)),
			headers: map[string]string{"api-key": key},
			body:    map[string]any{"max_tokens": 16, "stream": false, "messages": messages}}, nil
	case typeAnthropic:
		return &directReq{url: base + "/v1/messages",
			headers: map[string]string{"x-api-key": key, "anthropic-version": "2023-06-01"},
			body:    map[string]any{"model": model, "max_tokens": 16, "messages": messages}}, nil
	case 24:
		return &directReq{url: fmt.Sprintf("%s/v1beta/models/%s:generateContent", base, url.PathEscape(model)),
			headers: map[string]string{"x-goog-api-key": key},
			body: map[string]any{"contents": []map[string]any{
				{"parts": []map[string]string{{"text": content}}}},
				"generationConfig": map[string]int{"maxOutputTokens": 16}}}, nil
	}
	return nil, errDirectUnsupported
}

// Only return fixed diagnostics and the HTTP status. Upstream bodies and
// transport errors can contain keys, proxy credentials or request content.
func sendDirect(ctx context.Context, client *http.Client, dr *directReq, r *DirectKeyResult) {
	raw, err := json.Marshal(dr.body)
	if err != nil {
		r.Msg = "无法构造官方请求"
		return
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, dr.url, bytes.NewReader(raw))
	if err != nil {
		r.Msg = "无法构造官方请求"
		return
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range dr.headers {
		req.Header.Set(k, v)
	}
	started := time.Now()
	defer func() { r.Secs = time.Since(started).Seconds() }()
	resp, err := client.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			r.Msg = "经代理请求官方超时"
		} else {
			r.Msg = "无法经代理连接官方"
		}
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		switch resp.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusBadRequest,
			http.StatusUnprocessableEntity, http.StatusPaymentRequired:
			r.Status = "failed"
			r.Msg = fmt.Sprintf("官方拒绝了该模型请求（HTTP %d）", resp.StatusCode)
		default:
			r.Msg = fmt.Sprintf("官方或代理暂时无法完成检测（HTTP %d）", resp.StatusCode)
		}
		return
	}
	var probe struct {
		Choices    []json.RawMessage `json:"choices"`
		Content    []json.RawMessage `json:"content"`
		Candidates []json.RawMessage `json:"candidates"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256<<10)).Decode(&probe); err != nil ||
		len(probe.Choices)+len(probe.Content)+len(probe.Candidates) == 0 {
		r.Msg = "官方响应中缺少可识别的模型结果"
		return
	}
	r.OK, r.Status = true, "success"
}

// directProxyOf resolves the channel's egress for official calls: the relay
// proxy frozen in its setting (supplier-filled or pool-assigned) first, the
// template's sealed egress second. Empty = 没有可用代理.
func directProxyOf(sp Spec) string {
	var st struct {
		Proxy string `json:"proxy"`
	}
	if sp.Extra.Setting != "" {
		_ = json.Unmarshal([]byte(sp.Extra.Setting), &st)
	}
	if strings.TrimSpace(st.Proxy) != "" {
		return strings.TrimSpace(st.Proxy)
	}
	if len(sp.ProxySealed) > 0 && runtime.Box() != nil {
		if plain, err := runtime.Box().ChannelKey.Open(ProxyField, sp.ProxySealed); err == nil {
			return strings.TrimSpace(string(plain))
		}
	}
	return ""
}

// directContent picks the friendly probe text when the caller left it empty
// (tokenrio 同款口径：hi! / 你好~ / ping 随机)。
func directContent(raw string) string {
	if s := strings.TrimSpace(raw); s != "" {
		return s
	}
	return []string{"hi!", "你好~", "ping"}[rand.Intn(3)]
}

// TestDirect uses the registered channel, model mapping and egress. Channel
// mode exercises one request with the primary key of the lead placement.
func (s Service) TestDirect(ctx context.Context, c Caller, channelID int, model, content string, by int, byName string) ([]DirectKeyResult, error) {
	t, err := s.operable(ctx, runtime.Orm(), c, channelID)
	if err != nil {
		return nil, err
	}
	sp := parseSpec(t.m.Spec)
	allowed := ModelList(sp.Models)
	if model == "" && len(allowed) > 0 {
		model = allowed[0]
	}
	if !slices.Contains(allowed, model) {
		return nil, errf(http.StatusBadRequest, "所选模型不在该渠道的清单里")
	}
	client := newapi.DirectClient(directTestTimeout)
	defer client.CloseIdleConnections()
	var poolID int64
	result := runDirect(ctx, sp, model, content, client, func() (string, error) {
		l, err := lead(t, 0)
		if err != nil {
			return "", err
		}
		poolID = l.pool.ID
		ck, ok := l.pool.API.(newapi.ChannelKeyAPI)
		if !ok || l.p.NewAPIID == 0 {
			return "", errors.New("站点未提供渠道凭据")
		}
		return ck.ChannelKey(ctx, l.p.NewAPIID)
	})
	s.audit(ctx, by, byName, "channel.test_direct", t.m.ChannelID, audit.Detail{
		"pool_id": poolID, "model": model, "mode": "channel", "status": result.Status, "ok": result.OK})
	return []DirectKeyResult{result}, nil
}

func runDirect(ctx context.Context, sp Spec, model, content string, client *http.Client, readKey func() (string, error)) DirectKeyResult {
	r := DirectKeyResult{Model: model, Status: "unavailable"}
	proxy := directProxyOf(sp)
	if proxy == "" || validRelayProxy(proxy) != nil {
		r.Msg = "渠道没有可用的出口代理"
		return r
	}
	pctx, err := newapi.WithProxy(ctx, proxy)
	if err != nil {
		r.Msg = "渠道没有可用的出口代理"
		return r
	}
	ctype := directIntakeType(sp)
	if _, err := directOfficialBase(ctype, sp.BaseURL); err != nil {
		r.Msg = err.Error()
		return r
	}
	raw, err := readKey()
	if err != nil || strings.TrimSpace(raw) == "" {
		r.Msg = "站点未提供可用的渠道凭据"
		return r
	}
	// No redirect may carry provider-specific authentication headers onward.
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	line, _, _ := strings.Cut(strings.TrimSpace(raw), "\n")
	key := strings.TrimSpace(line)
	if strings.ContainsAny(key, "*•…") || strings.Contains(key, "...") || strings.EqualFold(key, "[redacted]") {
		r.Msg = "站点仅提供了脱敏的渠道凭据"
		return r
	}
	dr, err := buildDirectRequest(ctype, sp.ChannelInput, model, directContent(content), key)
	if err != nil {
		r.Msg = err.Error()
		return r
	}
	sendDirect(pctx, client, dr, &r)
	return r
}
