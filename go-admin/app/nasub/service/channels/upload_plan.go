package channels

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/runtime"
	"go-admin/app/nasub/service/connection"
	"go-admin/app/nasub/service/newapi"
)

// The input line is useful in the receipt. A separate stable ordinal identifies
// each distinct key on refill, even when the same list is pasted in a new order.
// Neither the key nor a hash of it is stored in the plan's persisted metadata.
type uploadKey struct {
	value string
	line  int
	slot  int
}

func splitUploadKeys(mode, key string) []uploadKey {
	if mode != "batch" {
		return []uploadKey{{value: key}}
	}
	var keys []uploadKey
	var sorted []string
	slots := make(map[string]int)
	for i, value := range strings.Split(key, "\n") {
		if _, seen := slots[value]; seen {
			continue
		}
		slots[value] = 0
		keys = append(keys, uploadKey{value: value, line: i + 1})
		sorted = append(sorted, value)
	}
	slices.Sort(sorted)
	for i, value := range sorted {
		slots[value] = i + 1
	}
	for i := range keys {
		keys[i].slot = slots[keys[i].value]
	}
	return keys
}

func submissionKeyCount(mode, key string, keys []uploadKey) int {
	if mode == "multi_to_single" {
		return strings.Count(key, "\n") + 1
	}
	return len(keys)
}

type uploadPlanner struct {
	orm        *gorm.DB
	req        CreateRequest
	owner      Owner
	enabled    []Template
	want       []string
	disabled   map[string]bool
	groupScope []string
	pools      *connection.Pools
	category   map[string]string
	extra      newapi.Extra
	excluded   bool // a matching template was skipped by its site's model policy
}

// Provider-specific endpoint fields belong to one key when batch pushes create
// independent channels. A multi-key channel needs one shared endpoint.
func (p *uploadPlanner) keyExtra(ctx context.Context, key string) (string, newapi.Extra, error) {
	extra := p.extra
	switch p.req.Type {
	case models.ChannelTypeAzureClaude:
		pure, base, err := parseConfiguredAzureClaudeKey(ctx, p.orm, key)
		extra.BaseURL = base
		return pure, extra, err
	case models.ChannelTypeVertexClaude:
		pure, err := normalizeVertexKey(p.req, extra, key)
		return pure, extra, err
	}
	if p.req.Type == typeAzure {
		pure, base, version, err := parseAzureKey(key)
		if err != nil {
			return "", extra, err
		}
		base, err = validatedAzureEndpoint(ctx, p.orm, base)
		if err != nil {
			return "", extra, err
		}
		extra.BaseURL, extra.Other = base, version
		return pure, extra, nil
	}
	if p.req.KeyMode == "claude_proxy" {
		pure, base, err := parseConfiguredAWSProxyKey(ctx, p.orm, key)
		extra.BaseURL = base
		return pure, extra, err
	}
	return key, extra, nil
}

func (p *uploadPlanner) planKey(ctx context.Context, entry uploadKey, completed map[int64]map[string]bool) ([]matchedHit, []int, []MatchOutcome, error) {
	key, extra, err := p.keyExtra(ctx, entry.value)
	if err != nil {
		return nil, nil, nil, err
	}
	categoryAWS := p.req.usesBedrockCategoryRules()
	regionalAWS := p.req.Type == typeAWS && p.req.KeyMode != "claude_proxy" && (categoryAWS || !usesLegacyBedrockToken(key))
	var bedrock bedrockKeys
	if regionalAWS {
		bedrock, err = parseBedrockUploadKeys(key, categoryAWS)
		if err != nil {
			return nil, nil, nil, err
		}
	}
	var hits []matchedHit
	var pos []int
	var matches []MatchOutcome
	oneChannel := p.req.CategoryCode != "" && p.req.Mode != "batch"
	receivers := make(map[int64]bool)
	for _, tpl := range p.enabled {
		if completed[tpl.ID][""] || ((!regionalAWS || oneChannel && bedrock.region != "") && len(completed[tpl.ID]) > 0) {
			continue
		}
		claims := matchClaims(tpl.Models, p.disabled, p.groupScope)
		if len(p.want) > 0 {
			claims = intersectModels(claims, p.want)
		}
		if claims == "" {
			continue
		}
		claims = excludeModels(claims, tpl.excludedModels)
		if claims == "" {
			p.excluded = true
			continue
		}
		if oneChannel && receivers[tpl.PoolID] {
			return nil, nil, nil, errf(400, "该站点有多个接收模板匹配所选分类与模型，请先明确一个接收模板")
		}
		receivers[tpl.PoolID] = true
		outcome := MatchOutcome{KeyIndex: entry.line, TemplateID: tpl.ID, TemplateName: tpl.Name, PoolID: tpl.PoolID, Models: claims}
		ch, policy, shapeErr := shapeMatched(p.req, tpl, extra, nil, claims)
		if p.req.CategoryCode != "" && p.req.Type != typeAWS && shapeErr == nil {
			ch.ModelMapping, shapeErr = selectedModelMapping(ch.ModelMapping, ch.Models, p.category)
		} else if shapeErr == nil && !regionalAWS && len(tpl.excludedModels) > 0 {
			// Legacy uploads can carry unfiltered mappings from the template.
			ch.ModelMapping, shapeErr = selectedModelMapping(ch.ModelMapping, ch.Models, nil)
		}
		pool, reason := pushablePool(p.pools, tpl.PoolID)
		switch {
		case shapeErr != nil:
			outcome.Msg, outcome.PrecheckFailed = shapeErr.Error(), isUploadPrecheckError(shapeErr)
		case reason != "":
			outcome.Msg = reason
		default:
			pos = append(pos, len(matches))
			hits = append(hits, matchedHit{tpl: tpl, ch: ch, policy: policy, pool: pool, key: key, keySlot: entry.slot})
		}
		matches = append(matches, outcome)
	}
	if regionalAWS && len(hits) > 0 {
		budget := 40 * time.Second
		if ctx.Value(uploadJobContextKey{}) != nil {
			// Background jobs have a 30 minute overall deadline. A verified
			// multi-model batch can safely use more than the HTTP request budget.
			budget = maxUploadJobRuntime / 3
		}
		ctx, cancel := context.WithTimeout(ctx, budget)
		defer cancel()
		plan, err := p.prepareBedrockUpload(ctx, bedrock)
		if err != nil {
			return nil, nil, nil, err
		}
		return expandAWSMatches(ctx, plan, hits, pos, matches, completed)
	}
	return hits, pos, matches, nil
}

func canonicalUploadKeys(keys []uploadKey) string {
	if len(keys) == 1 {
		return keys[0].value
	}
	ordered := make([]string, len(keys))
	for _, key := range keys {
		ordered[key.slot-1] = key.value
	}
	return strings.Join(ordered, "\n")
}

// The batch-level keyed digest covers missing placements too. Scoping it to the
// generated label avoids linking the same list across different submissions.
func batchKeySet(label string, keys []uploadKey) string {
	box := billingBox()
	if box == nil {
		return ""
	}
	return box.BillingFingerprint("upload-batch-v1\x00" + label + "\x00" + canonicalUploadKeys(keys))
}

// A request-bound name survives response loss or a server restart before the
// local commit. The HMAC binds the owner, canonical credentials and submission
// settings without disclosing them in the name.
func requestBatchLabel(req CreateRequest, owner Owner, label string, keys []uploadKey) (string, error) {
	if req.RequestId == "" {
		return PushName(label), nil
	}
	box := billingBox()
	if box == nil {
		return "", errf(503, "暂时无法校验上传请求，请稍后重试")
	}
	req.Key, req.Label = canonicalUploadKeys(keys), label
	req.Models = strings.Join(ModelList(req.Models), ",")
	req.UserID = owner.UserID
	if req.Mode == "" {
		req.Mode = "single"
	}
	raw, err := json.Marshal(req)
	if err != nil {
		return "", err
	}
	token := box.BillingFingerprint("upload-request-v1\x00" + string(raw))
	return label + "-" + token[:22], nil
}

const uploadSourcePrefix = "Okey-"

// Legacy batches used the channel prefix too. Keep the same comparison and
// locking key for historical labels, without adding it to new batch labels.
func sourceMarkedName(name string) string {
	if strings.HasPrefix(name, uploadSourcePrefix) {
		return name
	}
	return uploadSourcePrefix + name
}

// The request identity remains separate from the human-readable batch label.
func categoryUploadLabel(req CreateRequest, identity string, when time.Time) string {
	if label := strings.TrimSpace(req.Label); label != "" {
		return label
	}
	seed := sha256.Sum256([]byte(identity))
	var suffix [6]byte
	for i := range suffix {
		suffix[i] = nameAlphabet[int(seed[i])%len(nameAlphabet)]
	}
	const letters, digits = "abcdefghjkmnpqrstuvwxyz", "23456789"
	letter := int(seed[6]) % len(suffix)
	digit := (letter + 1 + int(seed[7])%(len(suffix)-1)) % len(suffix)
	suffix[letter] = letters[int(seed[letter])%len(letters)]
	suffix[digit] = digits[int(seed[digit])%len(digits)]
	return "auto-" + when.Format("20060102-150405") + "-" + string(suffix[:])
}

func requestLabelTime(id string) (time.Time, bool) {
	stamp, nonce, _ := strings.Cut(id, "-")
	ms, err := strconv.ParseInt(stamp, 10, 64)
	if len(stamp) == 13 && ms > 0 && err == nil && nonce != "" {
		return time.UnixMilli(ms), true
	}
	return time.Now(), false
}

// Old batches can have unprefixed labels or share a label. Compare the exact
// display text in Go so a case/accent-insensitive DB collation cannot disagree
// with the advisory lock. A historical replay may match one of several rows.
func checkNewUploadLabel(ctx context.Context, db *gorm.DB, owner int64, label, requestID string) error {
	marked := sourceMarkedName(label)
	var rows []struct {
		Label     string
		RequestId *string
	}
	err := db.WithContext(ctx).Unscoped().Model(&models.Supply{}).Select("label, request_id").
		Where("owner_user_id = ? AND label IN ?", owner, []string{marked, strings.TrimPrefix(marked, uploadSourcePrefix)}).
		Find(&rows).Error
	if err != nil {
		return err
	}
	used := false
	for _, row := range rows {
		if sourceMarkedName(row.Label) != marked {
			continue
		}
		if requestID != "" && row.RequestId != nil && *row.RequestId == requestID {
			return nil
		}
		used = true
	}
	if used {
		return uploadPrecheckErrf(400, "该标签已用于其他批次，请填写新标签或留空自动生成")
	}
	return nil
}

func templatePushContext(ctx context.Context, tpl Template) context.Context {
	if box := runtime.Box(); len(tpl.ProxySealed) > 0 && box != nil {
		if plain, err := box.ChannelKey.Open(ProxyField, tpl.ProxySealed); err == nil {
			if routed, err := newapi.WithProxy(ctx, string(plain)); err == nil {
				return routed
			}
		}
	}
	return ctx
}

type legacyUpload struct {
	id   int
	name string
	tag  string
}

func lookupLegacyUpload(ctx context.Context, pool *connection.Pool, lookup newapi.NameLookupAPI, name string) (legacyUpload, error) {
	// Older names contain the local batch label. Search only their placement
	// digest, then verify the full historical name locally before adoption.
	digest := name[strings.LastIndexByte(name, '-')+1:]
	id, found, err := lookup.FindChannelByName(ctx, digest, "")
	if err != nil || !found {
		return legacyUpload{}, err
	}
	ch, err := pool.API.Channel(ctx, id)
	if err != nil {
		return legacyUpload{}, err
	}
	if newapi.HasPushName(ch.Name, sourceMarkedName(name)) {
		name = sourceMarkedName(name)
	} else if !newapi.HasPushName(ch.Name, name) {
		return legacyUpload{}, nil
	}
	old := legacyUpload{id: id, name: name}
	if ch.Tag != nil {
		old.tag = *ch.Tag
	}
	return old, nil
}

// Only uploads made before local name reservations stored their batch label in
// the remote tag. New writes keep the label locally, including across retries.
func recoverCategoryUploadLabel(ctx context.Context, identity, fallback string, owner Owner, hits []matchedHit, requireDate bool) (string, map[string]legacyUpload, error) {
	checked := make(map[string]legacyUpload, len(hits))
	for _, hit := range hits {
		name, _ := placementIdentity(identity, owner, hit, 0)
		lookup, ok := hit.pool.API.(newapi.NameLookupAPI)
		if !ok {
			if requireDate {
				return "", nil, errf(502, "站点不支持按名称核对渠道")
			}
			continue
		}
		pctx := templatePushContext(ctx, hit.tpl)
		old, err := lookupLegacyUpload(pctx, hit.pool, lookup, name)
		if err != nil {
			if requireDate {
				return "", nil, UpstreamErr(err)
			}
			continue
		}
		checked[name] = old
		if old.id > 0 && old.tag != "" {
			return old.tag, checked, nil
		}
	}
	return fallback, checked, nil
}

type uploadPosition struct {
	template int64
	slot     int
	bucket   string
}

// The same attempted placement gets the same upstream name and ownership
// remark. A repair for a recorded lost channel gets its own generation.
func placementIdentity(batchLabel string, owner Owner, hit matchedHit, previous int) (name, remark string) {
	token := sha256.Sum256([]byte(fmt.Sprintf("%s/%d/%d/%d/%d/%s/%d", batchLabel, owner.UserID, hit.tpl.ID, hit.tpl.PoolID, hit.keySlot, hit.bucket, previous)))
	prefix := "admin:a"
	if owner.AdminID != owner.UserID {
		prefix = "portal:u"
	}
	return fmt.Sprintf("%s-%x", batchLabel, token[:10]), fmt.Sprintf("%s%d:%x", prefix, owner.UserID, token[:16])
}

func firstUploadSpec(ctx context.Context, db *gorm.DB, supplyID int) (Spec, error) {
	var row models.Channel
	if err := db.WithContext(ctx).Unscoped().Select("spec").Where("supply_id = ?", supplyID).Order("id").First(&row).Error; err != nil {
		return Spec{}, err
	}
	return ParseSpec(row.Spec), nil
}

func checkBatchKeySet(saved, submitted string) error {
	if submitted == "" || !hmac.Equal([]byte(saved), []byte(submitted)) {
		return errf(400, "密钥列表与原批次不一致，请重新粘贴原批次的完整密钥列表")
	}
	return nil
}

// Older supplies recorded only successful placements. Without an original
// routing snapshot a refill may only target a destination evidenced by a
// stored channel and placement, never a newly added receiver.
func historicalTargets(ctx context.Context, db *gorm.DB, supplyID int) (map[int64]int64, error) {
	var rows []struct{ TemplateID, PoolID int64 }
	if err := db.WithContext(ctx).Raw(`SELECT DISTINCT c.template_id, p.pool_id
		FROM nasub_channel c JOIN nasub_channel_placement p ON p.channel_id = c.id
		WHERE c.supply_id = ? AND c.template_id IS NOT NULL`, supplyID).Scan(&rows).Error; err != nil {
		return nil, err
	}
	targets := make(map[int64]int64, len(rows))
	for _, row := range rows {
		if existing, seen := targets[row.TemplateID]; seen && existing != row.PoolID {
			// A moved legacy template has no unambiguous original destination.
			targets[row.TemplateID] = 0
		} else {
			targets[row.TemplateID] = row.PoolID
		}
	}
	return targets, nil
}
