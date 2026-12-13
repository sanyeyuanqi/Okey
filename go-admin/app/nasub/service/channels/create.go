package channels

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/runtime"
	"go-admin/app/nasub/service/awsregionconfig"
	"go-admin/app/nasub/service/baseurl"
	"go-admin/app/nasub/service/connection"
	"go-admin/app/nasub/service/intake"
	"go-admin/app/nasub/service/newapi"
)

const (
	maxKeyBytes = 64 << 10
	typeCodex   = 57
	typeAzure   = 3
	typeVertex  = 41
	typeAWS     = 33
)

// 一次提交的推送并发：整体至多 pushMaxParallel 条在途，同一站点至多
// pushPerPoolParallel 条（多命中同站点时排队，不超发）。
const (
	pushMaxParallel     = 4
	pushPerPoolParallel = 2
)

const UploadPausedMessage = "新密钥上传与补传已暂停。"

// New key delivery is a deployment decision, independent of editable site rules.
// A missing or unrecognized value keeps every new delivery paused.
const NewKeyUploadsEnv = "NASUB_ENABLE_NEW_KEY_UPLOADS"

func newKeyUploadsEnabled() bool {
	return os.Getenv(NewKeyUploadsEnv) == "true"
}

// UploadsAvailable gates both public catalogues and both upload APIs.
func UploadsAvailable(ctx context.Context, db *gorm.DB) (bool, error) {
	if !newKeyUploadsEnabled() {
		return false, nil
	}
	if db == nil {
		return false, errors.New("upload destination database unavailable")
	}
	var sites []models.Pool
	if err := db.WithContext(ctx).Select("accepted_categories").
		Where("intake_configured = ? AND accept_new = ?", true, true).Find(&sites).Error; err != nil {
		return false, err
	}
	for _, site := range sites {
		for _, channelType := range models.UploadChannelTypes() {
			if acceptsChannelType(site.AcceptedCategories, channelType) {
				return true, nil
			}
		}
	}
	return false, nil
}

// CreateRequest is the body of a channel submission; anything else in it is
// ignored. UserID counts for admins only (a key on behalf of one of their
// suppliers). The channel always uses its template's base URL — BaseURL in a
// submission is ignored for every caller (an address the operator did not
// choose is an attack surface). Label optionally names the local upload batch.
// Extra holds the new-api fields the type needs — Vertex AI's key format /
// project id (settings) and deployment region (other) — validated by
// ParseExtra. Azure's API version no longer lives here: it rides the
// 三段式 key (资源段|密钥|API版本, parseAzureKey), as does the endpoint.
//
// A submission is routed through enabled templates of the selected channel type.
type CreateRequest struct {
	Type             int    `json:"type"`
	Label            string `json:"label"`
	CategoryCode     string `json:"category_code,omitempty"`
	UploadPlatformID int    `json:"platform_id,omitempty"`
	// Proxy is the supplier's relay egress (socks5/socks5h/http/https), one
	// line per channel: a single line is shared by the whole submission, one
	// line per key maps line to channel. It rides the channel's new-api
	// setting — never the base_url (SSRF 红线不变).
	Proxy          string `json:"proxy"`
	RpmLimit       int    `json:"rpm_limit"`
	RpmRampMinutes int    `json:"rpm_ramp_minutes"`
	Key            string `json:"key"`
	Mode           string `json:"mode" enums:"single,batch,multi_to_single"`
	MultiKeyMode   string `json:"multi_key_mode" enums:"random,polling"`
	UserID         int64  `json:"user_id"`
	Models         string `json:"models"`
	TemplateID     int64  `json:"template_id" swaggerignore:"true"`
	// GroupID preserves the routing scope of older clients and existing batches.
	GroupID int             `json:"group_id" swaggerignore:"true"`
	BaseURL string          `json:"base_url" swaggerignore:"true"`
	Extra   json.RawMessage `json:"extra" swaggertype:"object"`
	// RetryOfSupply 是「补齐失败命中」模式：传批次 id 时不再新建主表行，
	// 命中渠道挂到该批次下（沿用原批次的配置，密钥来自本次提交）。只补批次
	// 还缺的命中——已有正常渠道（或已被删除）的不再建第二份（completedPlacements）。
	// 归属校验不过即 404。密钥不落库（方案 B）是补齐必须重新粘贴密钥的原因。
	RetryOfSupply int `json:"retry_of_supply"`
	// RequestId 是提交幂等键（客户端生成的 UUID）：重复提交（双击/重试）
	// 命中唯一键即返回原批次，不再建出第二份渠道。空 = 不做幂等。
	RequestId string `json:"request_id"`
	// KeyMode 是 AWS 的密钥形态：Bedrock 的 AK/SK 按区域配置上线，
	// 旧式无区域 ABSK 保留模板路由；claude_proxy = 每行
	// 「密钥,BaseURL」，BaseURL 按 AWS 分类的地址白名单校验（parseAwsClaudeProxyKey
	// 拆出渠道级地址，同 Azure 三段式的注入模式）。空 = 类型默认形态。
	KeyMode string `json:"key_mode" enums:"bedrock,claude_proxy"`

	// A current upload task can refill a batch that predates category codes.
	// Keep this execution policy separate from its persisted upload identity.
	autoBedrockRefill bool
	legacyBedrockJob  bool // a retained job accepted when category batches were aggregates
}

func errf(status int, format string, args ...any) error {
	return &connection.Error{Status: status, Msg: fmt.Sprintf(format, args...)}
}

// The job receipt records this classification separately from the client-facing
// message. Unwrap preserves the original HTTP status and retry policy.
type uploadPrecheckError struct{ error }

func (e *uploadPrecheckError) Unwrap() error { return e.error }

func markUploadPrecheckError(err error) error {
	if err == nil {
		return nil
	}
	return &uploadPrecheckError{err}
}

func uploadPrecheckErrf(status int, format string, args ...any) error {
	return markUploadPrecheckError(errf(status, format, args...))
}

func isUploadPrecheckError(err error) bool {
	var precheck *uploadPrecheckError
	return errors.As(err, &precheck)
}

// 站点不可推送的两档原因（定型阶段与推送前复核共用同一文案）：down =
// 瞬态可重试；已禁 = 运营闸门，联系管理员。
const (
	poolDownMsg  = "站点暂时不可用，请稍后再试"
	poolNoNewMsg = "该模板的站点已停止接收新渠道，请联系管理员"
)

// pushablePool answers the pool a hit may push to right now, or a rejection
// reason: 推送前的运行时复核（Reload 换整套原子集，拿到的是新鲜指针）——
// 定型阶段到并行推送之间站点可能已被禁用/失联，不再把渠道推进去。
func pushablePool(pools *connection.Pools, poolID int64) (*connection.Pool, string) {
	if pools == nil {
		return nil, poolDownMsg
	}
	p := pools.Get(poolID)
	if p == nil || p.Reason != "" {
		return nil, poolDownMsg
	}
	if !p.AcceptNew {
		return nil, poolNoNewMsg
	}
	return p, ""
}

// validLabel checks the optional local batch label and supplies a seed when empty.
func validLabel(label string) (string, error) {
	label = strings.TrimSpace(label)
	if label == "" {
		return "auto", nil
	}
	n := utf8.RuneCountInString(label)
	if n > 40 || !utf8.ValidString(label) || strings.ContainsFunc(label, unicode.IsControl) {
		return "", errf(http.StatusBadRequest, "批次名称（标识）须为 1–40 个字符且不含控制字符")
	}
	return label, nil
}

// CleanKey trims every line and drops the empty ones, in every mode: a pasted
// trailing newline would otherwise make a key that always fails upstream.
func CleanKey(raw string) string {
	var lines []string
	for line := range strings.Lines(raw) {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

// azureRegions 是「只填地区」写法认得的 Azure 区域名（小写）：命中才解析成
// {region}.api.cognitive.microsoft.com，其余不带点号的第一段按资源名处理
// （{resource}.openai.azure.com）。资源名恰与某个区域同名的，请粘完整地址。
var azureRegions = map[string]bool{
	"eastus": true, "eastus2": true, "westus": true, "westus2": true, "westus3": true,
	"centralus": true, "northcentralus": true, "southcentralus": true, "westcentralus": true,
	"canadacentral": true, "canadaeast": true, "brazilsouth": true, "brazilsoutheast": true, "mexicocentral": true,
	"northeurope": true, "westeurope": true, "uksouth": true, "ukwest": true,
	"francecentral": true, "francesouth": true, "germanywestcentral": true,
	"switzerlandnorth": true, "switzerlandwest": true, "swedencentral": true, "norwayeast": true,
	"polandcentral": true, "spaincentral": true, "italynorth": true, "austriaeast": true, "denmarkeast": true,
	"japaneast": true, "japanwest": true, "koreacentral": true, "koreasouth": true,
	"southeastasia": true, "eastasia": true,
	"australiaeast": true, "australiasoutheast": true, "australiacentral": true,
	"centralindia": true, "southindia": true, "westindia": true,
	"israelcentral": true, "uaenorth": true, "qatarcentral": true, "southafricanorth": true,
}

// azureEndpoint resolves the first key segment into the channel's upstream
// address, the three accepted spellings of the 三段式 key:
//   - a full address (with or without the scheme) is used as pasted —
//     openai.azure.com / services.ai.azure.com / cognitiveservices.azure.com
//     all work, the supplier knows their own resource;
//   - a dotted host gets https prepended (docs-xxx.openai.azure.com);
//   - a bare word is a region on the list or, failing that, a resource name.
func azureEndpoint(seg string) (string, error) {
	if strings.Contains(seg, "://") {
		if !strings.HasPrefix(seg, "http://") && !strings.HasPrefix(seg, "https://") {
			return "", errors.New("地址只支持 http(s)")
		}
		return strings.TrimRight(seg, "/"), nil
	}
	if strings.Contains(seg, ".") { // 省了协议的主机名，与 extra.base_url 的旧口径一致
		return "https://" + seg, nil
	}
	if azureRegions[strings.ToLower(seg)] {
		return fmt.Sprintf("https://%s.api.cognitive.microsoft.com", strings.ToLower(seg)), nil
	}
	return fmt.Sprintf("https://%s.openai.azure.com", seg), nil
}

// parseAzureKey splits the 三段式 Azure onboarding key 「资源段|密钥|API版本」:
// it returns the bare key text (the middle segment per line, line order kept
// for the aggregated multi-key channel) plus the channel-level upstream
// address and API version. Aggregating lines must agree on both — the
// channel carries exactly one of each. The key segment itself holds no pipe
// (Azure keys are base64-shaped), so anything but exactly three segments is
// a paste gone wrong and is named as such with the line number.
func parseAzureKey(raw string) (key, baseURL, apiVersion string, err error) {
	lines := strings.Split(raw, "\n")
	pure := make([]string, 0, len(lines))
	for i, line := range lines {
		parts := strings.Split(line, "|")
		if len(parts) != 3 {
			return "", "", "", uploadPrecheckErrf(http.StatusBadRequest, "Azure 密钥格式须为 资源|密钥|API版本（第 %d 行）", i+1)
		}
		seg, k, ver := strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]), strings.TrimSpace(parts[2])
		if seg == "" || k == "" || ver == "" {
			return "", "", "", uploadPrecheckErrf(http.StatusBadRequest, "Azure 密钥三段（资源|密钥|API版本）都不能为空（第 %d 行）", i+1)
		}
		if tokenProvider(seg) == typeAWS || tokenProvider(k) != 0 || !isBareToken(k) || !isBareToken(ver) {
			return "", "", "", uploadPrecheckErrf(http.StatusBadRequest, "第 %d 行密钥格式与 Azure 渠道分类不符，请填写 资源|密钥|API版本", i+1)
		}
		base, eerr := azureEndpoint(seg)
		if eerr != nil {
			return "", "", "", uploadPrecheckErrf(http.StatusBadRequest, "Azure 密钥资源段不合法（第 %d 行）：%v", i+1, eerr)
		}
		if i == 0 {
			baseURL, apiVersion = base, ver
		} else if base != baseURL || ver != apiVersion {
			return "", "", "", uploadPrecheckErrf(http.StatusBadRequest, "多密钥聚合的资源段与 API 版本必须一致（第 %d 行与第 1 行不同）", i+1)
		}
		pure = append(pure, k)
	}
	return strings.Join(pure, "\n"), baseURL, apiVersion, nil
}

// parseAwsClaudeProxyKey extracts the common, allowlisted endpoint and the key lines.
func parseAwsClaudeProxyKey(raw string, patterns []string) (key, baseURL string, err error) {
	lines := strings.Split(raw, "\n")
	pure := make([]string, 0, len(lines))
	for i, line := range lines {
		parts := strings.FieldsFunc(line, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' })
		if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
			return "", "", uploadPrecheckErrf(http.StatusBadRequest, "AWS 密钥格式须为 密钥,BaseURL（第 %d 行）", i+1)
		}
		k := strings.TrimSpace(parts[0])
		if provider := tokenProvider(k); !isBareToken(k) || provider != 0 && provider != typeAnthropic && provider != typeAWS {
			return "", "", uploadPrecheckErrf(http.StatusBadRequest, "第 %d 行密钥格式与 AWS Claude 代理不符，请填写 密钥,BaseURL", i+1)
		}
		base, allowed := baseurl.Endpoint(baseurl.AWS, parts[1], patterns)
		if !allowed {
			return "", "", uploadPrecheckErrf(http.StatusBadRequest, "第 %d 行渠道 Base URL 不在白名单内", i+1)
		}
		if i == 0 {
			baseURL = base
		} else if !strings.EqualFold(strings.TrimRight(base, "/"), strings.TrimRight(baseURL, "/")) {
			return "", "", uploadPrecheckErrf(http.StatusBadRequest, "多密钥聚合的 Base URL 必须一致（第 %d 行与第 1 行不同）", i+1)
		}
		pure = append(pure, k)
	}
	return strings.Join(pure, "\n"), baseURL, nil
}

// ValidURL is the format check for a base URL set in a template, which may
// point at http and internal hosts. Credentials are refused: the URL ends up
// in the audit log.
func ValidURL(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.User == nil
}

// checkMode also refuses what new-api would accept but cannot work: several
// plain keys stored as one key, or a Codex JSON key split into lines.
func checkMode(req CreateRequest, key string) error {
	switch req.Mode {
	case "", "single":
		if strings.Contains(key, "\n") && !strings.HasPrefix(key, "{") && !strings.HasPrefix(key, "[") {
			return uploadPrecheckErrf(http.StatusBadRequest, "单个添加只能填一个密钥，多个密钥请选择批量添加或多密钥聚合")
		}
		return nil
	case "batch", "multi_to_single":
		if req.Type == typeCodex {
			return uploadPrecheckErrf(http.StatusBadRequest, "Codex 渠道只支持单个添加")
		}
		if req.Mode == "multi_to_single" && req.MultiKeyMode != "" && req.MultiKeyMode != "random" && req.MultiKeyMode != "polling" {
			return errf(http.StatusBadRequest, "multi_key_mode 只能为 random 或 polling")
		}
		return nil
	}
	return errf(http.StatusBadRequest, "mode 只能为 single、batch 或 multi_to_single")
}

// templatesOfGroup keeps a type's enabled templates bound to one 渠道分组 —
// 分组限定匹配：跨组的模板即使模型有交集也不命中（分组是一次提交的分流
// 边界：结算折扣与模型范围按组计）。模板可绑多个分组：集合含目标分组即
// 命中，同一模板参与其每个绑定分组的匹配。
func templatesOfGroup(tpls []Template, groupID int) []Template {
	return slices.DeleteFunc(slices.Clone(tpls), func(t Template) bool { return !slices.Contains(t.GroupIDs, groupID) })
}

// assignPoolProxy 提交留空代理时的分配器：按「最少分配优先」从可用代理里
// 挑一台并把计数 +1，返回这台的池内 id 与带凭据的地址。挑选与 +1 在同一
// 事务里，候选行先锁后读（FOR UPDATE；sqlite 无行锁，靠它单写者串行）：
// 先读后写时两次并发提交都按旧计数挑中同一台，「差 ≤1」的轮转在并发下
// 失真。池子空/查询失败返回 (0, "")：渠道直连（现行为兜底）。分出去的
// 计数在命中推送/落库失败时由 releasePoolProxy 收回。
func assignPoolProxy(ctx context.Context, orm *gorm.DB) (int, string) {
	var pick models.ProxyPoolItem
	err := orm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		q := tx.Where("status = 1 AND deleted_at = 0").Order("assigned_count ASC, id ASC")
		if tx.Dialector.Name() != "sqlite" {
			q = q.Clauses(clause.Locking{Strength: "UPDATE"})
		}
		if err := q.First(&pick).Error; err != nil {
			return err
		}
		return tx.Model(&models.ProxyPoolItem{}).Where("id = ?", pick.Id).
			UpdateColumn("assigned_count", gorm.Expr("assigned_count + 1")).Error
	})
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			logf("proxy pool assign: %v", err)
		}
		return 0, "" // 池子空或查询失败：渠道直连
	}
	return pick.Id, pick.URL()
}

// releasePoolProxy 把 assignPoolProxy 分出去的计数还回去：那次命中的
// 渠道没建出来（推送失败）或没落库（站点上已补偿删除），没有渠道走这台
// 代理。只增不减会让「最少分配优先」越来越偏向没接过活的机器。减到 0
// 为止——迁移/软删路径不经过这里，计数可能已经低于本地的记法。
func releasePoolProxy(ctx context.Context, orm *gorm.DB, id int) {
	if id <= 0 {
		return
	}
	err := orm.WithContext(ctx).Model(&models.ProxyPoolItem{}).Where("id = ?", id).
		UpdateColumn("assigned_count", gorm.Expr("CASE WHEN assigned_count > 0 THEN assigned_count - 1 ELSE 0 END")).Error
	if err != nil {
		logf("proxy pool release: %v", err)
	}
}

// movePoolProxyCount 让计数跟上编辑：渠道的出口从一台池代理换到别处，它
// 名下的分配随之交回；换到另一台池代理则由那台接手。只认池代理的完整地址
// （含凭据）——用户自己填的地址即使落在池代理的主机上，也不是池子分出去的。
// 掩码地址原样提交的往返前后同值，这里不动。
func movePoolProxyCount(ctx context.Context, orm *gorm.DB, from, to string) {
	if from == to {
		return
	}
	var items []models.ProxyPoolItem
	if err := orm.WithContext(ctx).Where("deleted_at = 0").Find(&items).Error; err != nil {
		logf("proxy pool recount: %v", err)
		return
	}
	for i := range items {
		switch items[i].URL() {
		case from:
			releasePoolProxy(ctx, orm, items[i].Id)
		case to:
			if err := orm.WithContext(ctx).Model(&models.ProxyPoolItem{}).Where("id = ?", items[i].Id).
				UpdateColumn("assigned_count", gorm.Expr("assigned_count + 1")).Error; err != nil {
				logf("proxy pool recount: %v", err)
			}
		}
	}
}

// ModelList splits a comma-separated model list, trimmed and without repeats.
func ModelList(models string) []string {
	var out []string
	for m := range strings.SplitSeq(models, ",") {
		if m = strings.TrimSpace(m); m != "" && !slices.Contains(out, m) {
			out = append(out, m)
		}
	}
	return out
}

// pickModels checks that requested names at least one model of the template and
// no other, and returns them in the template's order.
func pickModels(template, requested string) (string, error) {
	allowed, want := ModelList(template), ModelList(requested)
	if len(want) == 0 {
		return "", errf(http.StatusBadRequest, "至少选择一个模型")
	}
	for _, m := range want {
		if !slices.Contains(allowed, m) {
			return "", errf(http.StatusBadRequest, "模型 %s 不在可选范围内", m)
		}
	}
	allowed = slices.DeleteFunc(allowed, func(m string) bool { return !slices.Contains(want, m) })
	return strings.Join(allowed, ","), nil
}

// intersectModels keeps the requested names that are also in the template's
// own list, in the template's order — pickModels' ordering rule, but names
// the template lacks simply don't match this template instead of failing it.
// Empty answer = this template is not a match.
func intersectModels(templateModels string, want []string) string {
	allowed := ModelList(templateModels)
	kept := slices.DeleteFunc(slices.Clone(allowed), func(m string) bool { return !slices.Contains(want, m) })
	return strings.Join(kept, ",")
}

// matchClaims narrows a template's claimed models to what may actually flow
// at match time: 类型级停用摘除（「可选模型」页只停用不删除，模板保存时刻
// 的 checkTypeModels 约束不回溯存量行）+ 所选分组范围（非空时）交集（分组
// 调小不回溯存量模板）。两条都是保存校验的提交侧镜像——摘完与所选模型无
// 交集的模板自然不命中，而不是带着越界/停用模型建出渠道。
func matchClaims(tplModels string, disabled map[string]bool, scope []string) string {
	kept := make([]string, 0, 8)
	for _, m := range ModelList(tplModels) {
		if disabled[m] {
			continue
		}
		if len(scope) > 0 && !slices.Contains(scope, m) {
			continue
		}
		kept = append(kept, m)
	}
	return strings.Join(kept, ",")
}

// typeDisabledByType answers 类型级停用模型（「可选模型」页的 Disabled 名单）
// 按类型号归集：停用即退出该类型的可选范围——目录候选（Types()）与匹配定
// 型（createMatched）共用同一份，所见即所选。查无行 = 未配置，空表；读失败
// 返回错误——调用方据此拒答（目录不出、提交不受），名单读不到就当没停用
// 等于把停用模型重新放出来。
func typeDisabledByType(ctx context.Context, orm *gorm.DB, channelTypes []int) (map[int]map[string]bool, error) {
	rows, err := intake.ModelSelections(orm.WithContext(ctx), channelTypes)
	if err != nil {
		return nil, fmt.Errorf("read type disabled models: %w", err)
	}
	out := make(map[int]map[string]bool, len(rows))
	for _, r := range rows {
		set := make(map[string]bool)
		for _, m := range ModelList(r.Disabled) {
			set[m] = true
		}
		out[r.ChannelType] = set
	}
	return out, nil
}

// applyTemplateExtra merges the template's new-api passthrough baseline under
// the caller's own extra: the caller's value wins, the template fills what
// the caller left out. The baseline carries no setting/settings/base_url, so
// nothing here can touch the key-format or the address rules.
func applyTemplateExtra(extra newapi.Extra, tpl Template) newapi.Extra {
	if tpl.Extra == nil {
		return extra
	}
	t := tpl.Extra
	if strings.TrimSpace(extra.Other) == "" {
		extra.Other = t.Other
	}
	if extra.ModelMapping == "" {
		extra.ModelMapping = t.ModelMapping
	}
	if extra.StatusCodeMapping == "" {
		extra.StatusCodeMapping = t.StatusCodeMapping
	}
	if extra.HeaderOverride == "" {
		extra.HeaderOverride = t.HeaderOverride
	}
	if extra.ParamOverride == "" {
		extra.ParamOverride = t.ParamOverride
	}
	if extra.AutoBan == nil {
		extra.AutoBan = t.AutoBan
	}
	if extra.Tag == "" {
		extra.Tag = t.Tag
	}
	if extra.OpenAIOrganization == "" {
		extra.OpenAIOrganization = t.OpenAIOrganization
	}
	return extra
}

// Owner resolves whose the new channel is: a supplier owns theirs; an admin
// owns it themselves or gives it to a supplier in their scope. Either way the
// channel lands in the "own chain" of the supplier's admin (A6: AdminId is
// the owner's create_by, or the owner themself).
type Owner struct {
	UserID  int64 // the owner sys_user id
	AdminID int64
	// BySupplier：提交账号自己是供应商（不是管理员代供应商提交）。供应商
	// 上号带不了运营侧的基线字段（见 withoutOperatorExtra）。
	BySupplier bool
}

// withoutOperatorExtra takes the operator-side baseline fields out of a
// supplier's submission: 状态码映射 / header 覆盖 / 参数覆盖 / 自动禁用 / 标签
// 只认模板，模板没配就是没有。修改路径早就这么管（overlayEditExtra：供应商
// 一律保留 spec 冻结值，header_override 可能含上游凭据，不随编辑泄漏），
// 上号却让请求逐字段覆盖模板基线——同一条红线两个口径，重新上一次号就绕
// 过了它。动态字段（other/settings/组织/模型映射/Azure 地址）仍由请求决定。
func withoutOperatorExtra(extra newapi.Extra) newapi.Extra {
	extra.StatusCodeMapping, extra.HeaderOverride = "", ""
	extra.ParamOverride, extra.Tag, extra.AutoBan = "", "", nil
	return extra
}

// extraOutcome is extraRules' answer: the (possibly normalized) extra and the
// effective upstream address that goes with it.
type extraOutcome struct {
	extra   newapi.Extra
	baseURL string
}

// relayPolicy is the caller's per-channel relay configuration: the egress
// proxy lines (one shared, or exactly one per key) and the RPM protection
// values (模板基线已垫底). It becomes the channel's new-api setting at push
// time — relay traffic only, never the management egress (ProxySealed).
type relayPolicy struct {
	proxyLines     []string
	rpmLimit       int
	rpmRampMinutes int
}

// relayPolicyOf validates the submission's proxy/RPM fields and lays the
// template's RPM baseline under them (the caller wins, the template fills).
func relayPolicyOf(req CreateRequest, tpl Template) (relayPolicy, error) {
	p := relayPolicy{
		proxyLines:     splitProxyLines(req.Proxy),
		rpmLimit:       req.RpmLimit,
		rpmRampMinutes: req.RpmRampMinutes,
	}
	for _, line := range p.proxyLines {
		if err := validRelayProxy(line); err != nil {
			return p, err
		}
	}
	if p.rpmLimit <= 0 && tpl.Extra != nil && tpl.Extra.RpmLimit > 0 {
		p.rpmLimit = tpl.Extra.RpmLimit
		if p.rpmRampMinutes <= 0 && tpl.Extra.RpmRampMinutes > 0 {
			p.rpmRampMinutes = tpl.Extra.RpmRampMinutes
		}
	}
	if p.rpmLimit < 0 {
		return p, errf(http.StatusBadRequest, "RPM 上限不能为负数")
	}
	if p.rpmRampMinutes < 0 || p.rpmRampMinutes > 60 {
		return p, errf(http.StatusBadRequest, "RPM 爬坡时间须在 0–60 分钟")
	}
	return p, nil
}

// splitProxyLines trims the proxy textarea into its non-empty lines.
func splitProxyLines(raw string) []string {
	var out []string
	for line := range strings.Lines(raw) {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}

// validRelayProxy checks one supplier proxy line against the schemes new-api's
// relay dials, and against the addresses that must not be dialled at all.
// Credentials are allowed: the proxy is the supplier's own infrastructure, and
// it is echoed back only to that supplier.
func validRelayProxy(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || !slices.Contains([]string{"http", "https", "socks5", "socks5h"}, u.Scheme) {
		return errf(http.StatusBadRequest, "代理只支持 http/https/socks5/socks5h 地址，如 socks5://user:pass@host:1080")
	}
	// SSRF 硬化，与代理池入库同一把尺：出口代理由站点去拨——供应商填一个
	// 内网/回环地址，站点就成了对方手里的内网端口探针（通/不通即开/关）。
	// 池代理早就拒收这类地址，供应商自填的这一路此前绕过了它。
	if runtime.Tune().ProxyAllowPrivate {
		return nil
	}
	if why, bad := ForbiddenProxyHost(u.Host); bad {
		return errf(http.StatusBadRequest, "不允许内网/回环代理地址（%s），请填写公网可达的代理", why)
	}
	return nil
}

// ForbiddenProxyHost is the SSRF hardening both proxy entrances share — the
// pool's batch import and a supplier's relay proxy line. host 是字面 IP 时直接
// 判私网/回环/链路本地/未指定；是「localhost」直接拒。域名形态不做 DNS 解析
// 校验（解析型内网地址由心跳判活兜底——内网域名拨不出公网目标，自然标
// dead），保持校验纯函数、可单测、无网络往返。It answers why when it
// refuses.
func ForbiddenProxyHost(host string) (string, bool) {
	h := host
	if nh, _, err := net.SplitHostPort(host); err == nil {
		h = nh
	}
	if strings.EqualFold(h, "localhost") {
		return "loopback", true
	}
	ip := net.ParseIP(h)
	if ip == nil {
		return "", false
	}
	switch {
	case ip.IsLoopback():
		return "loopback（" + ip.String() + "）", true
	case ip.IsPrivate():
		return "private（" + ip.String() + "）", true
	case ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast():
		return "link-local（" + ip.String() + "）", true
	case ip.IsUnspecified():
		return "unspecified（" + ip.String() + "）", true
	}
	return "", false
}

// composeSetting builds the channel's new-api `setting` JSON — the relay
// egress proxy and RPM protection, keys matching new-api's ChannelSettings
// dto. Empty when nothing is configured, so Extra.Setting stays omitted.
func composeSetting(proxy string, rpmLimit, rpmRampMinutes int) string {
	if proxy == "" && rpmLimit <= 0 && rpmRampMinutes <= 0 {
		return ""
	}
	obj := map[string]any{}
	if proxy != "" {
		obj["proxy"] = proxy
	}
	if rpmLimit > 0 {
		obj["rpm_limit"] = rpmLimit
	}
	if rpmRampMinutes > 0 {
		obj["rpm_ramp_minutes"] = rpmRampMinutes
	}
	raw, err := json.Marshal(obj)
	if err != nil {
		return "" // unreachable: scalars only
	}
	return string(raw)
}

// SettingWithoutProxy clears the proxy out of a setting JSON (channel dials
// direct), keeping rpm_limit / rpm_ramp_minutes as they were; canonical
// re-compose, so a proxy-only setting collapses to "" like a fresh one.
// Only moves when the proxy field is exactly proxyURL — the same full-URL
// match the pool migration uses to leave user-typed addresses alone.
// Returns the new setting and whether it hit.
func SettingWithoutProxy(raw, proxyURL string) (string, bool) {
	st := parseSettingPublic(raw)
	if st.Proxy != proxyURL || st.Proxy == "" {
		return raw, false
	}
	return composeSetting("", st.RpmLimit, st.RpmRampMinutes), true
}

// extraRules validates and normalizes the channel-type rules on extra — the
// one place 上号 and 修改 both run, so the two entries cannot drift:
//   - types that cannot work without other must have it (at submission the
//     template's baseline is already merged in, so other may come from the
//     template when the caller left it out; for Azure it is always the
//     version the 三段式 key carried — parseAzureKey injected it upstream);
//   - Azure's endpoint and AWS claude_proxy's Base URL are channel-level
//     (extra.base_url, required, resolved from the key lines — parseAzureKey /
//     parseAwsClaudeProxyKey); every other type's address stays template-
//     governed, so a base_url there is refused (SSRF: no pointing channels at
//     hosts the operator did not choose) — changing it goes through template
//     editing;
//   - Vertex's region is wrapped into the JSON object new-api demands.
func extraRules(channelType int, extra newapi.Extra, tplBase, keyMode string) (extraOutcome, error) {
	if extra.MissingOther(channelType) {
		return extraOutcome{}, errf(http.StatusBadRequest, "该渠道类型需要填写版本/区域等配置（extra.other）")
	}
	base := tplBase
	switch {
	case channelType == models.ChannelTypeAzureClaude:
		base = extra.BaseURL // resolved from the Foundry resource in the credential
		if base == "" {
			return extraOutcome{}, errf(http.StatusBadRequest, "Azure Claude 渠道缺少 Foundry 资源地址")
		}
	case channelType == models.ChannelTypeVercelClaude:
		const gateway = "https://ai-gateway.vercel.sh"
		if extra.BaseURL != "" && extra.BaseURL != gateway {
			return extraOutcome{}, errf(http.StatusBadRequest, "Vercel Claude 仅支持 Vercel AI Gateway 地址")
		}
		base = gateway
	case channelType == models.ChannelTypeVertexClaude:
		var err error
		extra, err = normalizeVertexClaudeExtra(extra)
		if err != nil {
			return extraOutcome{}, err
		}
		base = "" // the Vertex adapter resolves the Google endpoint for the configured region
	case channelType == typeAzure:
		base = strings.TrimSpace(extra.BaseURL)
		if base == "" {
			return extraOutcome{}, errf(http.StatusBadRequest, "Azure 渠道需要填写资源地址（extra.base_url）")
		}
	case channelType == typeAWS && keyMode == "claude_proxy":
		// 渠道级地址随密钥行下发（白名单已在 parseAwsClaudeProxyKey 把关）
		base = strings.TrimSpace(extra.BaseURL)
		if base == "" {
			return extraOutcome{}, errf(http.StatusBadRequest, "AWS 渠道需要填写 Base URL（extra.base_url）")
		}
	case strings.TrimSpace(extra.BaseURL) != "":
		return extraOutcome{}, errf(http.StatusBadRequest, "该类型地址随模板下发，不接受上号时填写")
	}
	if channelType == typeVertex {
		extra.Other = newapi.NormalizeVertexRegion(extra.Other)
	}
	return extraOutcome{extra: extra, baseURL: base}, nil
}

// resolveOwner checks the caller (a sys_user id) and, for an admin submitting
// on behalf of a supplier, that the supplier is in the caller's chain: their
// own create_by, or anything for a caller that may see all data. AdminID is
// the owner's create_by, or the owner themself when nobody created them.
// 供应商（含总代）一律只能为自己上号：渠道归属自己，总代的家族经营体现在
// 视野/折扣/结算口径上，不在代上号。
func resolveOwner(ctx context.Context, orm *gorm.DB, caller int64, allData bool, requested int64) (Owner, error) {
	var n int64
	if err := orm.WithContext(ctx).Table("sys_user").Where("user_id = ?", caller).Count(&n).Error; err != nil {
		return Owner{}, err
	}
	if n == 0 {
		return Owner{}, errf(http.StatusNotFound, "用户不存在")
	}
	const profileOf = `SELECT u.create_by AS create_by,
		(SELECT COUNT(*) FROM nasub_portal_profile p WHERE p.user_id = u.user_id) AS profile
		FROM sys_user u WHERE u.user_id = ?`
	var me struct {
		CreateBy int
		Profile  int64
	}
	if err := orm.WithContext(ctx).Raw(profileOf, caller).Scan(&me).Error; err != nil {
		return Owner{}, err
	}
	if me.Profile > 0 { // a supplier submits only for themselves
		if requested != 0 && requested != caller {
			return Owner{}, errf(http.StatusForbidden, "供应商只能为自己上号")
		}
		admin := int64(me.CreateBy)
		if admin == 0 {
			admin = caller
		}
		return Owner{UserID: caller, AdminID: admin, BySupplier: true}, nil
	}
	if requested == 0 { // an admin's own key
		return Owner{UserID: caller, AdminID: caller}, nil
	}
	var target struct {
		CreateBy int
		Profile  int64
	}
	if err := orm.WithContext(ctx).Raw(profileOf, requested).Scan(&target).Error; err != nil {
		return Owner{}, err
	}
	if target.Profile == 0 {
		return Owner{}, errf(http.StatusBadRequest, "所选用户不是供应商")
	}
	if !allData && int64(target.CreateBy) != caller {
		return Owner{}, errf(http.StatusNotFound, "用户不存在")
	}
	admin := int64(target.CreateBy)
	if admin == 0 {
		admin = requested
	}
	return Owner{UserID: requested, AdminID: admin}, nil
}

// Only legacy names contain an administrator ID. For a sub-supplier that
// was the administrator who created its master.
func channelNameAdminID(ctx context.Context, orm *gorm.DB, owner Owner) (int64, error) {
	if owner.UserID == owner.AdminID {
		return owner.AdminID, nil
	}
	var adminID int64
	err := orm.WithContext(ctx).Raw(`SELECT parent.create_by FROM nasub_portal_profile child
		JOIN sys_user parent ON parent.user_id = ?
		JOIN nasub_portal_profile master ON master.user_id = parent.user_id
		WHERE child.user_id = ? AND child.level = ? AND master.level = ? AND parent.create_by > 0`,
		owner.AdminID, owner.UserID, models.LevelSub, models.LevelMaster).Scan(&adminID).Error
	if err != nil {
		return 0, err
	}
	if adminID > 0 {
		return adminID, nil
	}
	return owner.AdminID, nil
}

// Created is one channel a submission made: its local id and the new-api id
// it was pushed to the pool as.
type Created struct {
	ID       int
	NewAPIID int
}

// CreateResult is what a submission produced: the channels recorded (one per
// hit template), the generated 批次名称 (「标识-日期-时间-随机码」— what the
// result card shows and the channel list searches by), its 上传主表 row and
// the per-template outcomes (Matches): one channel per hit, the intersection
// as its models.
type CreateResult struct {
	Deduped  int
	Channels []Created
	Label    string
	SupplyID int // 上传主表 (nasub_supply) 行
	Matches  []MatchOutcome
	// Replayed：本次是幂等回放（同 request_id 的重复提交）——Channels/Label/
	// SupplyID 是原批次的，Matches 不可重建。调用方据此如实告知「重复提交，
	// 返回的是原批次」，别把它报成「提交了 0 个渠道」。
	Replayed bool
}

// MatchOutcome is one template a matching submission hit: the intersection
// pushed as the channel's models and where the channel landed — or why this
// template failed while its siblings went through.
type MatchOutcome struct {
	PrecheckFailed bool   `json:"precheck_failed,omitempty"`
	KeyIndex       int    `json:"key_index,omitempty"`
	AWSBucket      string `json:"aws_bucket,omitempty"`
	AWSRegion      string `json:"aws_region,omitempty"`
	TemplateID     int64  `json:"template_id"`
	TemplateName   string `json:"template_name"`
	PoolID         int64  `json:"pool_id"`
	Models         string `json:"models"`
	OK             bool   `json:"ok"`
	ChannelID      int    `json:"channel_id,omitempty"`
	NewAPIID       int    `json:"newapi_channel_id,omitempty"`
	Msg            string `json:"msg,omitempty"`
}

type matchedHit struct {
	verifiedModels []string
	keySlot        int
	tpl            Template
	ch             newapi.ChannelInput
	policy         relayPolicy
	pool           *connection.Pool
	key            string
	bucket         string
	region         string
}

// Read the current configuration after any upstream lookup, immediately
// before creating a channel or updating a recovered verified route.
func (h matchedHit) checkWriteAllowed(ctx context.Context, db *gorm.DB, aliases openRouterAliases) error {
	rule, allowed, err := newChannelRule(ctx, db, h.tpl.PoolID, h.tpl.ChannelType)
	if err != nil {
		return errors.New("读取站点接收规则失败，请稍后重试")
	}
	if !allowed {
		return errors.New("该站点已停止接收此分类的新渠道")
	}
	if excludeModels(h.ch.Models, aliases.names(rule.ExcludedModels)) != h.ch.Models {
		return markUploadPrecheckError(errors.New("站点的不推送模型规则已变更，请重新提交"))
	}
	if len(h.verifiedModels) == 0 {
		return nil
	}
	buckets, err := awsregionconfig.Load(ctx, db)
	if err != nil {
		return errors.New("读取 AWS 区域配置失败，请稍后重试")
	}
	for _, bucket := range buckets {
		if bucket.Code == h.bucket && bucket.Enabled && slices.Contains(bucket.Regions, h.region) {
			return nil
		}
	}
	return markUploadPrecheckError(fmt.Errorf("AWS 分组 %s 已停用或已移除签名区域 %s，请按当前配置重试", h.bucket, h.region))
}

// shapeMatched freezes one hit template's channel shape: the request's extra
// and relay fields laid over that template's baseline, the intersection as
// the channel's models. claims is the template's model list already narrowed
// by matchClaims（类型级停用/分组范围外的名字不得借道重算回流）; A shape
// error fails this template only; its siblings go on.
func shapeMatched(req CreateRequest, tpl Template, reqExtra newapi.Extra, want []string, claims string) (newapi.ChannelInput, relayPolicy, error) {
	policy, err := relayPolicyOf(req, tpl)
	if err != nil {
		return newapi.ChannelInput{}, policy, err
	}
	// 模板基线先垫底再过类型规则：请求覆盖、模板补缺。reqExtra 按值拷贝，
	// 各命中互不串写。
	extra := applyTemplateExtra(reqExtra, tpl)
	base, err := extraRules(tpl.ChannelType, extra, tpl.BaseURL, req.KeyMode)
	if err != nil {
		return newapi.ChannelInput{}, policy, err
	}
	models := claims
	if len(want) > 0 {
		models = intersectModels(claims, want)
	}
	if models == "" { // unreachable: callers only shape intersection hits
		return newapi.ChannelInput{}, policy, errf(http.StatusBadRequest, "该模板没有与所选模型相交的模型")
	}
	ch := newapi.ChannelInput{Type: tpl.ChannelType, BaseURL: base.baseURL, Models: models, Group: tpl.Group,
		Priority: tpl.Priority, Weight: tpl.Weight, Status: 1, Extra: base.extra}
	return ch, policy, nil
}

// createMatched is the matching path of a submission (TemplateID 0): 渠道分类
// and the model list are the caller's choice; every enabled template of the
// type whose model list intersects the submission's models gets one channel —
// its models are the intersection (template order), its site the template's.
// The submission's configuration is recorded once in the 上传主表
// (nasub_supply, keys never stored — 方案 B), the distributed channels hang
// under it (子表, nasub_channel.supply_id). One hit failing to shape, reach
// its pool or push never touches its siblings; the request fails outright
// only when nothing matched or everything pushed failed.
func createMatched(ctx context.Context, orm *gorm.DB, req CreateRequest, label, key string, owner Owner, attachTo int, submittedAt int64) (CreateResult, error) {
	want := ModelList(req.Models)
	enabled, err := EnabledTemplates(ctx, orm, req.Type)
	if err != nil {
		return CreateResult{}, err
	}
	if len(enabled) == 0 {
		return CreateResult{}, errf(http.StatusBadRequest, "该分类未开放")
	}
	// The current form sends no group. Old clients and historical refills
	// retain the exact scope they originally selected.
	var groupScope []string
	if req.GroupID != 0 {
		var group models.ChannelGroup
		if err := orm.WithContext(ctx).First(&group, "id = ? AND enabled = ?", req.GroupID, true).Error; err != nil {
			return CreateResult{}, errf(http.StatusBadRequest, "原渠道分组不存在或已停用")
		}
		if group.ChannelType != req.Type {
			return CreateResult{}, errf(http.StatusBadRequest, "原渠道分组不属于所选分类")
		}
		enabled = templatesOfGroup(enabled, req.GroupID)
		groupScope = ModelList(group.Models)
	}
	var completed completedUploadKeys
	var previous map[uploadPosition]int
	var original Spec
	if attachTo > 0 {
		original, err = firstUploadSpec(ctx, orm, attachTo)
		if err != nil {
			return CreateResult{}, err
		}
		req.CategoryCode = original.UploadCategory
		req.UploadPlatformID = original.UploadPlatformID
		targets := original.UploadTargets
		if targets == nil {
			targets, err = historicalTargets(ctx, orm, attachTo)
			if err != nil {
				return CreateResult{}, err
			}
		} else {
			req.KeyMode = original.UploadKeyMode
		}
		if req.Type == typeAWS && (req.CategoryCode != "" || ctx.Value(uploadJobContextKey{}) != nil) {
			// A refill can use proxy routing only when the original batch
			// recorded that mode, regardless of what the new request contains.
			req.KeyMode = original.UploadKeyMode
			req.autoBedrockRefill = req.KeyMode != "claude_proxy"
		}
		enabled = slices.DeleteFunc(enabled, func(t Template) bool {
			pool, known := targets[t.ID]
			return !known || t.PoolID != pool
		})
		completed, previous, err = completedPlacements(ctx, orm, attachTo)
		if err != nil {
			return CreateResult{}, err
		}
	}
	// 模型口径运行时复核：类型级停用摘除 + 分组范围交集——模板/分组保存时刻
	// 的约束不回溯存量行，这里按当前口径收窄每条命中（所见即所选的兜底：
	// 目录侧行也按同一口径摘，正常流到不了越界名）。
	tdisabled, err := typeDisabledByType(ctx, orm, []int{req.Type})
	if err != nil {
		// 停用名单读不到就不提交：当作没停用会把类型级停用的模型重新放出来。
		return CreateResult{}, errf(http.StatusInternalServerError, "读取停用模型失败，请稍后重试")
	}
	disabled := tdisabled[req.Type]
	reqExtra, err := newapi.ParseExtra(req.Extra)
	if err != nil {
		return CreateResult{}, errf(http.StatusBadRequest, "%s", err) // 客户端的 extra 问题，按 400 报
	}
	if owner.BySupplier {
		reqExtra = withoutOperatorExtra(reqExtra)
	}
	if reqExtra.Setting != "" {
		return CreateResult{}, errf(http.StatusBadRequest, "出口代理与 RPM 保护请用上号表单的专用字段（proxy / rpm），不接受 extra.setting")
	}
	if req.Type == models.ChannelTypeVertexClaude {
		if _, err := normalizeVertexClaudeExtra(reqExtra); err != nil {
			return CreateResult{}, uploadPrecheckErrf(http.StatusBadRequest, "%s", err)
		}
	}
	if err := validateUploadKeyFormat(req, reqExtra, key); err != nil {
		return CreateResult{}, err
	}
	// 代理在匹配口径下只有共用一行：填一行 = 全部命中共用；留空 = 直连
	// （不走代理）。逐行对应的用法留在老的单模板路径。
	proxyLines := splitProxyLines(req.Proxy)
	if len(proxyLines) > 1 {
		return CreateResult{}, errf(http.StatusBadRequest, "匹配上号的代理只支持填一行（全部命中共用），留空则直连")
	}
	// 代理行是整次提交的字段：不合规矩在这里就以 400 直答。放进逐命中的定型
	// 里会被包成「全部命中推送失败」的 502——其实一个站点都没碰。
	for _, line := range proxyLines {
		if err := validRelayProxy(line); err != nil {
			return CreateResult{}, err
		}
	}
	mode := req.Mode
	if mode == "" {
		mode = "single"
	}
	keys := splitUploadKeys(mode, key)
	keyCount := submissionKeyCount(mode, key, keys)
	if keyCount > 500 {
		return CreateResult{}, uploadPrecheckErrf(http.StatusBadRequest, "一次最多上传 500 条密钥")
	}
	batchLabel := label
	placementBatch := label
	var requireOriginalDate bool
	if attachTo == 0 {
		placementBatch, err = requestBatchLabel(req, owner, label, keys)
		if err != nil {
			return CreateResult{}, err
		}
		batchLabel = placementBatch
		if req.CategoryCode != "" {
			when, stamped := requestLabelTime(req.RequestId)
			batchLabel = categoryUploadLabel(req, placementBatch, when)
			label = batchLabel
			requireOriginalDate = !stamped && strings.TrimSpace(req.Label) == ""
		}
	} else if original.UploadIdentity != "" {
		placementBatch = original.UploadIdentity
	}
	var keySet string
	if mode == "batch" || (mode == "multi_to_single" && (attachTo == 0 || original.UploadKeySet != "")) {
		keySet = batchKeySet(batchLabel, keys)
		if keySet == "" {
			return CreateResult{}, errf(http.StatusServiceUnavailable, "暂时无法校验批量密钥，请稍后重试")
		}
		if attachTo > 0 {
			if err := checkBatchKeySet(original.UploadKeySet, keySet); err != nil {
				return CreateResult{}, err
			}
		}
	}
	// 第一遍逐命中定型（含站点可达性），全部完成后才开始推送：定型阶段
	// 不碰站点，推出去的渠道才需要补偿。
	pools := runtime.Pools()
	enabled, err = templatesTakingNew(ctx, orm, enabled)
	if err != nil {
		return CreateResult{}, err
	}
	if len(enabled) == 0 {
		return CreateResult{}, errf(http.StatusBadRequest, "该分类没有接收新渠道的启用模板")
	}
	aliases, err := prepareOpenRouterUpload(ctx, orm, enabled, disabled)
	if err != nil {
		return CreateResult{}, fmt.Errorf("read OpenRouter model aliases: %w", err)
	}
	reqExtra.ModelMapping = aliases.mapping(reqExtra.ModelMapping)
	requested := aliases.names(want)
	var uploadModelScope string
	if req.CategoryCode != "" {
		requested, uploadModelScope, err = categoryUploadModels(ctx, orm, req.Type, requested, aliases)
		if err != nil {
			return CreateResult{}, err
		}
	}
	if attachTo > 0 {
		uploadModelScope = original.UploadModelScope
	} else if req.CategoryCode == "" {
		uploadModelScope = selectionScope(ctx, orm, req.Type, want)
	}
	var categoryMappings map[string]string
	if req.Type != typeAWS || req.usesBedrockCategoryRules() {
		categoryMappings, err = loadCategoryModelMappings(ctx, orm, req.Type)
		if err != nil {
			return CreateResult{}, fmt.Errorf("read category model mappings: %w", err)
		}
	}
	planner := uploadPlanner{orm: orm, req: req, owner: owner, enabled: enabled, want: requested,
		disabled: disabled, groupScope: aliases.names(groupScope), pools: pools, category: categoryMappings, extra: reqExtra}
	var hits []matchedHit
	var pos []int
	var matches []MatchOutcome
	for _, entry := range keys {
		keyHits, keyPos, outcomes, err := planner.planKey(ctx, entry, completed[entry.slot])
		if err != nil {
			return CreateResult{}, err
		}
		for _, index := range keyPos {
			pos = append(pos, len(matches)+index)
		}
		matches = append(matches, outcomes...)
		hits = append(hits, keyHits...)
	}
	if len(matches) == 0 {
		if planner.excluded {
			return CreateResult{}, uploadPrecheckErrf(http.StatusBadRequest, "所选模型均被匹配站点的「不推送模型」规则排除，请重新选择模型")
		}
		if attachTo > 0 {
			return CreateResult{}, errf(http.StatusBadRequest, "该批次没有需要补齐的命中")
		}
		return CreateResult{}, errf(http.StatusBadRequest, "所选分类和模型没有匹配的启用模板")
	}
	var checkedNames map[string]legacyUpload
	resumingReservation := false
	if attachTo == 0 && req.RequestId != "" && req.CategoryCode != "" {
		recovered, err := reservedBatchLabel(ctx, orm, placementBatch, owner, hits)
		if err != nil {
			return CreateResult{}, err
		}
		resumingReservation = recovered != ""
		if recovered == "" {
			recovered, checkedNames, err = recoverCategoryUploadLabel(ctx, placementBatch, batchLabel, owner, hits, requireOriginalDate)
		}
		if err != nil {
			return CreateResult{}, err
		}
		if recovered != batchLabel {
			batchLabel, label = recovered, recovered
			if keySet != "" {
				keySet = batchKeySet(batchLabel, keys)
			}
		}
	}
	if attachTo == 0 && req.CategoryCode != "" {
		// Hold the final label (including a recovered historical label) through
		// the first remote write and local commit. Different owners can reuse it.
		var unlock func()
		orm, unlock, err = acquireUploadLock(ctx, orm, fmt.Sprintf("label:%d:%s", owner.UserID, sourceMarkedName(batchLabel)), true)
		if err != nil {
			return CreateResult{}, err
		}
		defer unlock()
		if err := checkNewUploadLabel(ctx, orm, owner.UserID, batchLabel, ""); err != nil {
			return CreateResult{}, err
		}
		if !resumingReservation {
			if err := checkPendingUploadLabel(ctx, orm, owner.UserID, batchLabel); err != nil {
				return CreateResult{}, err
			}
		}
	}
	// Snapshot failed and successful receivers together before the first push.
	targets := original.UploadTargets
	if targets == nil {
		targets = make(map[int64]int64)
		for _, match := range matches {
			targets[match.TemplateID] = match.PoolID
		}
	}
	// 代理：填一行 = 全部命中共用；留空 = 平台从代理池按最少分配优先分配
	// （全局负载均衡），池子为空则渠道直连（现行为兜底）。每个命中分到的
	// 池代理记在 poolPick（0 = 不是池子分的）：命中没成，计数还回去。
	pushSettings, err := loadPoolPushSettings(ctx, orm, hits)
	if err != nil {
		return CreateResult{}, err
	}
	orm, duplicateChecks, releaseChecks, err := prepareDuplicateChecks(ctx, orm, req.Type, attachTo, pushSettings)
	if err != nil {
		return CreateResult{}, err
	}
	defer releaseChecks()
	category := classifyUpload(req.CategoryCode, req.UploadPlatformID, req.Type).CategoryCode
	if category == "" {
		// A legacy template can still use a numeric New API type outside the format catalog.
		category = strconv.Itoa(req.Type)
	}
	poolPick := make([]int, len(hits))
	proxyForHit := func(i int) string {
		if len(proxyLines) == 1 {
			return proxyLines[0]
		}
		id, url := assignPoolProxy(ctx, orm)
		poolPick[i] = id
		return url
	}

	// 上号（方案 B）：密钥只随请求飞行，逐命中并行推送、逐命中补偿——一个
	// 命中失败只回滚它自己，兄弟命中照常落库。每个命中恰好一条渠道（聚合
	// 模式整把多密钥并成一条），站点上按 remark 幂等。有界并发：整体
	// pushMaxParallel、每站点 ≤ pushPerPoolParallel（多命中同站点时排队，
	// 不超发）——一次提交扇出 N 个平台时，时延从 Σ命中 降到 ≈最慢命中。
	// spec/名字/出口上下文先串行定型（无共享写），只有 CreateChannel 并行；
	// 结果落 results[i] 各自独占一格，汇合后按命中顺序拼装 done/chs。
	// A synchronous request may disconnect after its upstream write. An
	// asynchronous job already has an independent, bounded execution context.
	if ctx.Value(uploadJobContextKey{}) == nil {
		ctx = context.WithoutCancel(ctx)
	}
	type pushedOne struct {
		adopted  bool
		pool     *connection.Pool
		newapiID int
		pos      int
	}
	type preparedPush struct {
		mayHaveWritten bool
		duplicate      string
		billingKeys    json.RawMessage
		chIn           newapi.ChannelInput
		mode           string
		mkm            string
		raw            []byte
		name           string
		lookupName     string
		remark         string
		pctx           context.Context
	}
	prepared := make([]preparedPush, len(hits))
	remarks := make([]string, len(hits))
	poolSlots := map[int64]chan struct{}{}
	for i, h := range hits {
		chIn := h.ch
		if err := pushSettings[h.tpl.PoolID].apply(&chIn, req.CategoryCode); err != nil {
			return CreateResult{}, err
		}
		if req.CategoryCode == "" && h.bucket == "" {
			chIn.ModelMapping = mergeCategoryModelMappings(chIn.ModelMapping, chIn.Models, categoryMappings)
		}
		chIn.Setting = composeSetting(proxyForHit(i), h.policy.rpmLimit, h.policy.rpmRampMinutes)
		pushMode := mode
		if mode == "batch" {
			pushMode = "single"
		}
		sp := Spec{ChannelInput: chIn, Mode: pushMode, UploadTargets: targets, UploadModelScope: uploadModelScope,
			KeySuffix:     keyDisplaySuffix(h.key),
			UploadKeySlot: h.keySlot, UploadKeySet: keySet, UploadKeyMode: req.KeyMode,
			ProxySealed: h.tpl.ProxySealed, AWSBucket: h.bucket, AWSRegion: h.region, AWSVerifiedModels: h.verifiedModels}
		if req.CategoryCode != "" {
			sp.UploadCategory, sp.UploadIdentity = req.CategoryCode, placementBatch
			sp.UploadPlatformID = req.UploadPlatformID
			if req.Type == typeAWS && mode == "multi_to_single" {
				sp.ExplicitAggregate = (attachTo == 0 && !req.legacyBedrockJob) || original.ExplicitAggregate
			}
		}
		if mode == "multi_to_single" {
			sp.MultiKeyMode = req.MultiKeyMode
		}
		raw, err := json.Marshal(sp)
		if err != nil {
			return CreateResult{}, err
		}
		// 模板出口代理（提交时快照进 spec）：创建请求经它发出；解密失败按
		// 未配置处理，直连的创建请求会自己说话。
		pctx := templatePushContext(ctx, h.tpl)
		pos := uploadPosition{template: h.tpl.ID, slot: h.keySlot, bucket: h.bucket}
		lookupName, remark := placementIdentity(placementBatch, owner, h, previous[pos])
		chIn.Remark, remarks[i] = remark, remark
		chIn.Key, chIn.Status = h.key, 1
		chIn.Type = upstreamChannelType(chIn.Type)
		if chIn.Type == typeVertex && chIn.Public().VertexKeyType != "api_key" {
			chIn.Key = vertexWireKey(h.key, sp.Mode)
		}
		slots := billingSlots(h.key, sp.Mode, h.region)
		initialKeys, err := json.Marshal([]models.BillingKeyVersion{{Slots: slots}})
		if err != nil {
			return CreateResult{}, err
		}
		prepared[i] = preparedPush{chIn: chIn, mode: sp.Mode, mkm: sp.MultiKeyMode, raw: raw,
			duplicate:   duplicateChecks[h.pool.ID].check(slots, h.keySlot),
			billingKeys: initialKeys,
			lookupName:  lookupName, remark: remark, pctx: pctx}
		if _, ok := poolSlots[h.pool.ID]; !ok {
			poolSlots[h.pool.ID] = make(chan struct{}, pushPerPoolParallel)
		}
	}
	localIDs, err := reserveUploadIDs(ctx, orm, remarks, batchLabel)
	if err != nil {
		for _, proxyID := range poolPick {
			releasePoolProxy(ctx, orm, proxyID)
		}
		return CreateResult{}, err
	}
	legacyAdminID := sync.OnceValues(func() (int64, error) { return channelNameAdminID(ctx, orm, owner) })
	for i := range prepared {
		name := uploadChannelName(category, localIDs[i].id)
		prepared[i].name, prepared[i].chIn.Name = name, name
	}
	type pushedResult struct {
		precheckFailed bool
		adopted        bool
		ok             bool
		newapiID       int
		msg            string
		recovered      bool             // 推送异常后按名读回确认成功——回执要说明这一点
		pool           *connection.Pool // 实际推送用的站点（推送前复核后可能比定型阶段的新）
	}
	results := make([]pushedResult, len(hits))
	total := make(chan struct{}, pushMaxParallel)
	var wg sync.WaitGroup
	for i, h := range hits {
		wg.Add(1)
		go func(i int, h matchedHit, p preparedPush) {
			defer wg.Done()
			// 先整体后站点，两条等待顺序对所有命中一致（不会互相等死）；
			// 释放按登记逆序（站点 → 整体）。
			total <- struct{}{}
			defer func() { <-total }()
			slot := poolSlots[h.pool.ID]
			slot <- struct{}{}
			defer func() { <-slot }()
			// 推送前复核站点现状（定型阶段到并行推送之间，有界并发会拉开
			// 数秒）：被禁/失联的命中转失败，文案与定型阶段同款，不推送。
			pool, blocked := pushablePool(runtime.Pools(), h.tpl.PoolID)
			if blocked != "" {
				results[i] = pushedResult{msg: blocked}
				return
			}
			if req.RequestId != "" || attachTo > 0 && original.UploadTargets != nil {
				lookup, ok := pool.API.(newapi.NameLookupAPI)
				if !ok {
					results[i] = pushedResult{msg: "站点不支持按名称核对渠道，请核对后重试"}
					return
				}
				id, _, err := lookup.FindChannelByName(p.pctx, p.name, p.remark)
				if err != nil {
					results[i] = pushedResult{msg: "无法核对站点已有渠道，请稍后使用相同请求重试"}
					return
				}
				name, tag, search := p.name, p.chIn.Tag, p.name
				// A pre-upgrade POST may have succeeded before the local commit.
				// Adopt it only for the same reservation and ownership remark.
				if id == 0 && localIDs[i].existing {
					adminID, lookupErr := legacyAdminID()
					if lookupErr != nil {
						results[i] = pushedResult{msg: "无法核对历史渠道归属，请稍后使用相同请求重试"}
						return
					}
					legacyName := legacyReservedChannelName(adminID, category, localIDs[i].id)
					id, _, err = lookup.FindChannelByName(p.pctx, legacyName, p.remark)
					if err != nil {
						results[i] = pushedResult{msg: "无法核对站点历史渠道，请稍后使用相同请求重试"}
						return
					}
					if id > 0 {
						name, search = legacyName, legacyName
					}
				}
				if id == 0 {
					old, checked := checkedNames[p.lookupName]
					if !checked {
						old, err = lookupLegacyUpload(p.pctx, pool, lookup, p.lookupName)
						if err != nil {
							results[i] = pushedResult{msg: "无法核对站点已有渠道，请稍后使用相同请求重试"}
							return
						}
					}
					if old.id > 0 {
						id, name, tag = old.id, old.name, old.tag
						search = name[strings.LastIndexByte(name, '-')+1:]
					}
				}
				if id > 0 {
					if len(h.verifiedModels) > 0 {
						// A previous attempt may have verified a different region or model
						// set. The stored snapshot must match the recovered channel.
						tag, err = syncVerifiedBedrockPlacement(p.pctx, pool.API, lookup, id, name, search, p.remark, p.chIn, func() error {
							return h.checkWriteAllowed(ctx, orm, aliases)
						})
						if err != nil {
							results[i] = pushedResult{msg: err.Error(), precheckFailed: isUploadPrecheckError(err)}
							return
						}
					}
					sp := ParseSpec(p.raw)
					sp.Tag = tag
					raw, err := json.Marshal(sp)
					if err != nil {
						results[i] = pushedResult{msg: "无法记录已恢复的渠道配置"}
						return
					}
					prepared[i].name, prepared[i].raw = name, raw
					results[i] = pushedResult{ok: true, newapiID: id, recovered: true, adopted: true, pool: pool}
					return
				}
			}
			if p.duplicate != "" {
				results[i] = pushedResult{msg: p.duplicate}
				return
			}
			// Idempotency lookup can itself wait on the upstream site. Recheck the
			// committed intake rule after that read, immediately before a new write.
			if err := h.checkWriteAllowed(ctx, orm, aliases); err != nil {
				results[i] = pushedResult{msg: err.Error(), precheckFailed: isUploadPrecheckError(err)}
				return
			}
			prepared[i].mayHaveWritten = true
			newIDs, err := pool.API.CreateChannel(p.pctx, newapi.CreateRequest{Mode: p.mode, MultiKeyMode: p.mkm, Channel: p.chIn})
			if err != nil {
				results[i] = pushedResult{pool: pool, msg: UpstreamErr(err).Error()}
				// 明确拒绝（4xx）= 渠道不可能已建出，直接失败。其余（超时/
				// 5xx/断连）是**未知**——渠道可能已在站点建出（否则成无主
				// 孤儿）：按推送名读回确认，查到 = 按成功处理（取远端 id），
				// 查不到 = 确认失败，读回失败 = 保持未知，回执提示上站点核对。
				if newapi.IsConfirmedRejection(err) {
					prepared[i].mayHaveWritten = false
					return
				}
				looker, canLook := pool.API.(newapi.NameLookupAPI)
				if !canLook {
					results[i] = pushedResult{msg: results[i].msg + "（结果未知，请上站点按名核对）"}
					return
				}
				rid, found, lerr := looker.FindChannelByName(p.pctx, p.name, p.remark)
				switch {
				case lerr != nil:
					results[i] = pushedResult{msg: results[i].msg + "（结果未知，请上站点按名核对）"}
				case found:
					results[i] = pushedResult{ok: true, newapiID: rid, recovered: true, pool: pool}
				}
				return
			}
			if len(newIDs) != 1 || newIDs[0] <= 0 {
				results[i] = pushedResult{msg: "new-api 响应缺少渠道 id，请稍后重试"}
				return
			}
			results[i] = pushedResult{ok: true, newapiID: newIDs[0], pool: pool}
		}(i, h, prepared[i])
	}
	wg.Wait()
	done := make([]pushedOne, 0, len(hits))
	chs := make([]NewChannel, 0, len(hits))
	var unusedIDs []int
	for i, h := range hits {
		m := &matches[pos[i]]
		if !results[i].ok {
			if !prepared[i].mayHaveWritten && !localIDs[i].existing {
				unusedIDs = append(unusedIDs, localIDs[i].id)
			}
			m.Msg, m.PrecheckFailed = results[i].msg, results[i].precheckFailed
			releasePoolProxy(ctx, orm, poolPick[i]) // 没成的命中：池代理计数还回去
			continue
		}
		m.OK, m.NewAPIID = true, results[i].newapiID
		if results[i].recovered {
			m.Msg = "已按渠道名称核对并确认站点记录"
		}
		done = append(done, pushedOne{adopted: results[i].adopted, pool: results[i].pool, newapiID: results[i].newapiID, pos: pos[i]})
		chs = append(chs, NewChannel{LocalID: localIDs[i].id, OwnerUserID: owner.UserID, AdminID: owner.AdminID,
			TemplateID: h.tpl.ID, Label: label, Name: prepared[i].name, Spec: prepared[i].raw,
			BillingKeys:  prepared[i].billingKeys,
			ModelsUpload: h.ch.Models,
			PoolID:       h.tpl.PoolID, NewAPIID: results[i].newapiID, Remark: prepared[i].remark})
	}
	// A fresh reservation for a skipped or explicitly rejected POST can be discarded.
	// A previous or attempted write may still appear upstream after a timeout.
	if len(unusedIDs) > 0 {
		if err := orm.WithContext(ctx).Where("channel_id IN ?", unusedIDs).Delete(&models.ChannelUploadReservation{}).Error; err != nil {
			log.Printf("release unused channel IDs: %v", err)
		}
	}
	deduped := 0
	if mode == "batch" {
		deduped = strings.Count(key, "\n") + 1 - len(keys)
	}
	counts := uploadCounts(keyCount+deduped, deduped, matches)
	if len(done) == 0 {
		if attachTo > 0 {
			if err := writeUploadCounts(orm.WithContext(ctx), attachTo, submittedAt, counts); err != nil {
				return CreateResult{}, err
			}
		}
		msgs := make([]string, 0, len(matches))
		allDuplicate := true
		precheckOnly := true
		for _, m := range matches {
			if m.Msg != duplicateStored && m.Msg != duplicateInUpload {
				allDuplicate = false
				precheckOnly = precheckOnly && m.PrecheckFailed
			}
			msgs = append(msgs, m.TemplateName+"："+m.Msg)
		}
		if allDuplicate {
			return CreateResult{}, errf(http.StatusConflict, "%s", strings.Join(msgs, "；"))
		}
		if len(hits) == 0 && slices.ContainsFunc(matches, func(m MatchOutcome) bool { return m.AWSBucket != "" }) {
			return CreateResult{}, uploadPrecheckErrf(http.StatusBadGateway, "AWS 上传前筛选未找到可提交的区域和模型。%s", strings.Join(msgs, "；"))
		}
		err := errf(http.StatusBadGateway, "全部命中推送失败：%s", strings.Join(msgs, "；"))
		if precheckOnly {
			err = markUploadPrecheckError(err)
		}
		return CreateResult{}, err
	}

	// 落库：主表一行（提交的配置：分类/模型/模式/RPM/代理/模型映射），命中
	// 的渠道挂 supply_id 作子表行。
	var proxyLine string
	if len(proxyLines) == 1 {
		proxyLine = proxyLines[0]
	}
	var mmOf struct {
		ModelMapping string `json:"model_mapping"`
	}
	_ = json.Unmarshal(req.Extra, &mmOf) // 非 JSON 已被 ParseExtra 拒过；映射显式落主表列
	supply := models.Supply{OwnerUserId: int(owner.UserID), AdminId: int(owner.AdminID),
		Label: batchLabel, Type: req.Type, GroupID: req.GroupID, Models: strings.Join(want, ","),
		Mode: mode, MultiKeyMode: req.MultiKeyMode, Proxy: proxyLine,
		RpmLimit: req.RpmLimit, RpmRampMinutes: req.RpmRampMinutes,
		ModelMapping: mmOf.ModelMapping,
		Extra:        req.Extra, KeyCount: keyCount, Status: 1, LatestUpload: counts, LatestUploadAt: submittedAt}
	if req.RequestId != "" {
		rid := req.RequestId
		supply.RequestId = &rid
	}
	ids, err := func() ([]int, error) {
		if attachTo > 0 {
			// 补齐失败命中：挂回原批次，不新建主表行；新渠道沿批次意图
			//（批次停用时新渠道也落停用意图，批次/渠道不分叉）。
			supply.Id = attachTo
			return attachChannels(ctx, orm, chs, &supply)
		}
		return createChannels(ctx, orm, chs, &supply)
	}()
	if err != nil {
		// 落库失败：站点上的渠道成了无主孤儿，逐一补偿删除；推成功的命中
		// 一条都没记下，它们的池代理计数也还回（没成的在上面已还）。
		for _, d := range done {
			if d.adopted {
				continue
			} // leave a pre-existing remote channel available for reconciliation
			if derr := d.pool.API.DeleteChannel(ctx, d.newapiID); derr != nil {
				log.Printf("compensate: delete new-api channel %d after failed record: %v", d.newapiID, derr)
			}
		}
		for i := range hits {
			if results[i].ok {
				releasePoolProxy(ctx, orm, poolPick[i])
			}
		}
		return CreateResult{}, err
	}
	for k := range ids {
		matches[done[k].pos].ChannelID = ids[k]
	}
	// 立刻回填缓存：worker 的定时快照几分钟才跑一趟，没有这份 state_json，
	// 紧跟着的第一次启停会把渠道当成「站点不可读」（t.down）而不推
	// 送。新渠道几乎总在站点列表的最新一页——按远端 id 认领，逐站点处理；
	// 不在页里的按 id 点读兜底。
	byPool := map[int64][]int{}
	for k, d := range done {
		byPool[d.pool.ID] = append(byPool[d.pool.ID], k)
	}
	for poolID, ks := range byPool {
		newIDs := make([]int, 0, len(ks))
		localIDs := make([]int, 0, len(ks))
		for _, k := range ks {
			newIDs = append(newIDs, done[k].newapiID)
			localIDs = append(localIDs, ids[k])
		}
		backfillFreshCache(ctx, orm, pools.Get(poolID), newIDs, localIDs)
	}
	out := make([]Created, len(ids))
	for i, id := range ids {
		out[i] = Created{ID: id}
	}
	supplyID := attachTo
	if supplyID == 0 {
		supplyID = int(supply.Id)
	}
	res := CreateResult{Channels: out, Label: batchLabel, SupplyID: supplyID, Matches: matches, Deduped: deduped}
	return res, nil
}

// backfillFreshCache 回填刚推送成功的渠道：按站点最新一页认领远端 id，把
// 读到的行写进投放缓存（state_json）并把渠道快照置为启用——上号落库后
// 调用。最新一页里没有的（推送后站点上又建了上百条，或列表读失败）按 id
// 点读兜底；读失败只留日志：worker 的下一轮快照会补上。
func backfillFreshCache(ctx context.Context, orm *gorm.DB, pool *connection.Pool, newapiIDs, channelIDs []int) {
	if pool == nil || len(newapiIDs) == 0 {
		return
	}
	cs, _, err := pool.API.RecentChannels(ctx, 1)
	if err != nil {
		log.Printf("list freshly pushed channels of pool %d: %v", pool.ID, err)
	}
	byID := map[int]*newapi.Channel{}
	for i := range cs {
		row := cs[i].Channel
		byID[cs[i].ID] = &row
	}
	cache := map[int]*newapi.Channel{}
	for i, newID := range newapiIDs {
		row := byID[newID]
		if row == nil {
			ch, perr := pool.API.Channel(ctx, newID)
			if perr != nil {
				log.Printf("read back freshly pushed channel %d of pool %d: %v", newID, pool.ID, perr)
				continue
			}
			row = &ch
		}
		cache[newID] = row
		// Models 随首轮回填：上号后 models_synced 与冻结的交集同一起点。
		WriteSnapshot(ctx, orm, channelIDs[i], Snapshot{Status: 1, Models: row.Models})
	}
	if len(cache) > 0 {
		if _, cerr := CacheStates(ctx, orm, pool.ID, cache); cerr != nil {
			log.Printf("cache freshly pushed channels of pool %d: %v", pool.ID, cerr)
		}
	}
}

// Create validates a submission and records it: the matching path (see
// createMatched) is the only one. The push happens inside the request
// (方案 B): the key exists only in flight — it is never stored — so the pools
// are pushed right here and the rows are recorded created with the remote ids
// they got. The generated batch name is used as the main-table name and the
// query key the channel list searches by. The single-template path
// (TemplateID > 0) is retired: it built channels that hang under no 上传主表
// row, and a channel without a batch has no billing or settlement to belong
// to.
func Create(ctx context.Context, orm *gorm.DB, caller int64, allData bool, req CreateRequest) (CreateResult, error) {
	submitted, async := ctx.Value(uploadJobContextKey{}).(time.Time)
	if !async {
		submitted = time.Now()
	}
	if !newKeyUploadsEnabled() {
		return CreateResult{}, errf(http.StatusServiceUnavailable, UploadPausedMessage)
	}
	if len(req.RequestId) > 64 {
		return CreateResult{}, errf(http.StatusBadRequest, "请求标识最多 64 个字节")
	}
	lockName := ""
	if req.RetryOfSupply > 0 {
		lockName = fmt.Sprintf("refill:%d", req.RetryOfSupply)
	} else if req.RequestId != "" {
		lockName = "upload:" + req.RequestId
	}
	if lockName == "" {
		return createSubmission(ctx, orm, caller, allData, req, submitted.UnixNano())
	}
	return withUploadLock(ctx, orm, lockName, func(db *gorm.DB) (CreateResult, error) {
		return createSubmission(ctx, db, caller, allData, req, submitted.UnixNano())
	})
}

func validateUploadPlatform(ctx context.Context, db *gorm.DB, req CreateRequest) error {
	// Refills inherit the original selection, including platforms disabled since upload.
	if req.UploadPlatformID == 0 || req.RetryOfSupply > 0 {
		return nil
	}
	if req.UploadPlatformID < 0 || req.CategoryCode == "" {
		return errf(http.StatusBadRequest, "请选择有效的平台和密钥格式")
	}
	var count int64
	err := db.WithContext(ctx).Model(&models.ModelPlatformCategory{}).
		Joins("JOIN nasub_model_platform p ON p.id = nasub_model_platform_category.platform_id").
		Where("p.id = ? AND p.disabled = ? AND nasub_model_platform_category.code IN ?",
			req.UploadPlatformID, false, models.ModelCategoryCodeAliases(req.CategoryCode)).
		Count(&count).Error
	if err != nil {
		return err
	}
	if count == 0 {
		return errf(http.StatusBadRequest, "所选平台已停用或未配置该密钥格式")
	}
	return nil
}

func createSubmission(ctx context.Context, orm *gorm.DB, caller int64, allData bool, req CreateRequest, submittedAt int64) (CreateResult, error) {
	if req.CategoryCode == "" && req.RetryOfSupply == 0 && upstreamChannelType(req.Type) != req.Type {
		req.CategoryCode = models.ModelCategoryForChannelType(req.Type)
	}
	if req.RetryOfSupply == 0 && req.CategoryCode != "" && req.CategoryCode != models.ModelCategoryForChannelType(req.Type) {
		return CreateResult{}, uploadPrecheckErrf(http.StatusBadRequest, "所选密钥格式与渠道类型不匹配")
	}
	if req.TemplateID != 0 {
		return CreateResult{}, errf(http.StatusBadRequest,
			"单模板上号已下线：请不传 template_id，请选择渠道分类，由启用的站点模板匹配")
	}
	// 提交幂等：同 request_id 的重复提交（双击/网络重试）返回原批次，
	// 不再建出第二份渠道。回放只认「原提交自己的重试」：键落在别人的批次
	// 上、或内容与原提交对不上，都不是重试而是键被复用——表单不重置连贴
	// 下一批曾这样被整批吞掉（返回原批次、站点零推送）。
	var sup *models.Supply
	if req.RequestId != "" {
		var err error
		sup, err = supplyByRequestID(ctx, orm, req.RequestId)
		if err != nil {
			return CreateResult{}, err
		}
	}
	// Earlier category Bedrock batches were saved as aggregates. Replay those
	// using their original request identity and positional key order.
	legacyBedrockBatch := req.isBedrockCategoryBatch() && (req.legacyBedrockJob || (sup != nil && sup.Mode == "multi_to_single"))
	if req.RetryOfSupply == 0 && req.CategoryCode != "" && req.Mode == "batch" && (req.Type != typeAWS || legacyBedrockBatch) {
		req.Mode = "multi_to_single"
	}
	if req.CategoryCode != "" && req.Mode == "multi_to_single" && req.MultiKeyMode == "" {
		req.MultiKeyMode = "random"
	}
	if sup != nil {
		if err := replayAllowed(sup, caller, allData, req); err != nil {
			return CreateResult{}, err
		}
		if req.CategoryCode != "" || sup.Mode == "batch" || sup.Mode == "multi_to_single" {
			keys := splitUploadKeys(sup.Mode, CleanKey(req.Key))
			spec, err := firstUploadSpec(ctx, orm, sup.Id)
			if err != nil {
				return CreateResult{}, err
			}
			if req.CategoryCode != "" {
				label, err := validLabel(req.Label)
				if err != nil {
					return CreateResult{}, err
				}
				identity, err := requestBatchLabel(req, Owner{UserID: int64(sup.OwnerUserId)}, label, keys)
				if err != nil {
					return CreateResult{}, err
				}
				if (legacyBedrockBatch && spec.ExplicitAggregate) || spec.UploadCategory != req.CategoryCode || identity != spec.UploadIdentity ||
					(req.UploadPlatformID != 0 && req.UploadPlatformID != spec.UploadPlatformID) {
					return CreateResult{}, errf(http.StatusConflict, "请求标识已被其他上传使用，请重新提交")
				}
			}
			// Historical aggregates have no digest. New aggregates bind the
			// exact key order because upstream billing slots are positional.
			if sup.Mode == "batch" || spec.UploadKeySet != "" {
				if err := checkBatchKeySet(spec.UploadKeySet, batchKeySet(sup.Label, keys)); err != nil {
					return CreateResult{}, err
				}
			}
		}
		res, err := existingBatchResult(ctx, orm, sup)
		res.Replayed = true
		return res, err
	}
	if err := validateUploadPlatform(ctx, orm, req); err != nil {
		return CreateResult{}, err
	}
	// 补齐失败命中：批次配置以主表为准（分类/分组/模型/模式/代理等），
	// 密钥来自本次提交；命中渠道挂回原批次，不新建主表行。
	attachTo := 0
	retryLabel := ""
	if req.RetryOfSupply > 0 {
		var sup models.Supply
		if err := orm.WithContext(ctx).First(&sup, "id = ?", req.RetryOfSupply).Error; err != nil {
			return CreateResult{}, errf(http.StatusNotFound, "要补齐的批次不存在")
		}
		if !allData && sup.OwnerUserId != int(caller) {
			return CreateResult{}, errf(http.StatusNotFound, "要补齐的批次不存在")
		}
		attachTo = int(sup.Id)
		retryLabel = sup.Label
		req.Type = sup.Type
		req.GroupID = sup.GroupID
		req.Models = sup.Models
		req.Mode = sup.Mode
		if req.Mode == "batch" && len(splitUploadKeys("batch", CleanKey(req.Key))) != sup.KeyCount {
			return CreateResult{}, errf(http.StatusBadRequest, "补齐批量上传时，请重新粘贴原批次的完整密钥列表")
		}
		req.MultiKeyMode = sup.MultiKeyMode
		req.RpmLimit = sup.RpmLimit
		req.RpmRampMinutes = sup.RpmRampMinutes
		req.Proxy = sup.Proxy
		req.Extra = sup.Extra
		// 归属沿用原批次。批次是别人的（供应商的批次由管理员代补）才点名
		// 批次主人；批次就是调用者自己的——供应商补自己的批次、管理员补自己
		// 的号——留 0 按「本人」解析。此前一律填批次主人：管理员自己的批次
		// 因此被当成「代某个供应商上号」，而主人不是供应商，补齐根本走不通。
		batchOwner := int64(sup.OwnerUserId)
		if req.UserID != 0 && req.UserID != batchOwner {
			return CreateResult{}, errf(http.StatusBadRequest, "补传须使用原批次的归属人")
		}
		req.UserID = batchOwner
		if req.UserID == caller {
			req.UserID = 0
		}
	}
	var label string
	var err error
	if attachTo > 0 {
		// 补齐不重述标识：挂回原批次名，渠道家族保持一个可查询单元
		label = retryLabel
	} else {
		label, err = validLabel(req.Label)
		if err != nil {
			return CreateResult{}, err
		}
	}
	key := CleanKey(req.Key)
	if key == "" || len(key) > maxKeyBytes {
		return CreateResult{}, uploadPrecheckErrf(http.StatusBadRequest, "密钥不能为空且不超过 64KB")
	}
	if err := checkMode(req, key); err != nil {
		return CreateResult{}, err
	}
	// AWS 的密钥形态（配置区胶囊二选一）：非法值或挂在非 AWS 类型上一律
	// 400（在分类/分组检查之前——请求形状问题不依赖库内状态）。
	if req.KeyMode != "" {
		if req.Type != typeAWS {
			return CreateResult{}, errf(http.StatusBadRequest, "key_mode 仅 AWS 渠道支持")
		}
		if req.KeyMode != "bedrock" && req.KeyMode != "claude_proxy" {
			return CreateResult{}, errf(http.StatusBadRequest, "key_mode 只能为 bedrock 或 claude_proxy")
		}
	}
	owner, err := resolveOwner(ctx, orm, caller, allData, req.UserID)
	if err != nil {
		return CreateResult{}, err
	}
	return createMatched(ctx, orm, req, label, key, owner, attachTo, submittedAt)
}

func supplyByRequestID(ctx context.Context, orm *gorm.DB, requestID string) (*models.Supply, error) {
	var sup models.Supply
	err := orm.WithContext(ctx).First(&sup, "request_id = ?", requestID).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &sup, err
}

// replayAllowed decides whether a submission carrying an existing request_id
// is that batch's own retry. The batch must be in the caller's reach — its
// owner, or for an admin the chain they created (AdminId) — answered 404-
// shaped otherwise, confirming nothing about scope. What is asked must then
// be the same submission: 分类/分组/模型/模式/代理/RPM/附加配置/标识/密钥条数
// all equal to what the batch row froze. The key itself takes no part (方案 B
// stores no key and nothing derived from it), which is why a same-form second
// batch is told apart by the client's key rotation, not here; anything else
// that differs is a reused request_id, and answering with someone else's batch
// would be wrong twice.
func replayAllowed(sup *models.Supply, caller int64, allData bool, req CreateRequest) error {
	if !allData && int64(sup.OwnerUserId) != caller && int64(sup.AdminId) != caller {
		return errf(http.StatusNotFound, "要重试的提交不存在")
	}
	if !sameSubmission(sup, req) {
		return errf(http.StatusConflict, "该提交标识已被另一次内容不同的提交使用，请重新生成后再提交")
	}
	return nil
}

// sameSubmission reports whether req is the submission sup recorded, read the
// way createMatched writes the batch row (mode defaulted, models joined,
// one proxy line, key count by mode, extra normalized).
func sameSubmission(sup *models.Supply, req CreateRequest) bool {
	mode := req.Mode
	if mode == "" {
		mode = "single"
	}
	key := CleanKey(req.Key)
	keyCount := submissionKeyCount(mode, key, splitUploadKeys(mode, key))
	label, err := validLabel(req.Label)
	if err != nil {
		return false
	}
	proxy := ""
	if lines := splitProxyLines(req.Proxy); len(lines) == 1 {
		proxy = lines[0]
	}
	stored, err := newapi.ParseExtra(sup.Extra)
	if err != nil {
		return false
	}
	sent, err := newapi.ParseExtra(req.Extra)
	if err != nil {
		return false
	}
	// Extra 带指针字段（auto_ban），结构体不能直接 ==：按规范化后的 JSON 比值。
	a, aerr := json.Marshal(stored)
	b, berr := json.Marshal(sent)
	labelMatches := strings.HasPrefix(sup.Label, label+"-")
	if req.CategoryCode != "" {
		if strings.TrimSpace(req.Label) == "" {
			labelMatches = labelMatches || strings.HasPrefix(sup.Label, sourceMarkedName(label)+"-")
		} else {
			labelMatches = sup.Label == label || sup.Label == sourceMarkedName(label)
		}
	}
	return aerr == nil && berr == nil && string(a) == string(b) &&
		sup.Type == req.Type && sup.GroupID == req.GroupID &&
		sup.Models == strings.Join(ModelList(req.Models), ",") &&
		sup.Mode == mode && sup.MultiKeyMode == req.MultiKeyMode &&
		sup.Proxy == proxy && sup.RpmLimit == req.RpmLimit && sup.RpmRampMinutes == req.RpmRampMinutes &&
		sup.KeyCount == keyCount &&
		labelMatches
}

// existingBatchResult rebuilds a CreateResult for an idempotent replay: the
// original batch and its channel ids — matches are not reconstructable (the
// per-template receipts rode the first response only).
func existingBatchResult(ctx context.Context, orm *gorm.DB, sup *models.Supply) (CreateResult, error) {
	var ids []int
	if err := orm.WithContext(ctx).Model(&models.Channel{}).
		Where("supply_id = ? AND deleted_at = 0", sup.Id).Order("id").Pluck("id", &ids).Error; err != nil {
		return CreateResult{}, err
	}
	out := make([]Created, len(ids))
	for i, id := range ids {
		out[i] = Created{ID: id}
	}
	return CreateResult{Channels: out, Label: sup.Label, SupplyID: int(sup.Id)}, nil
}
