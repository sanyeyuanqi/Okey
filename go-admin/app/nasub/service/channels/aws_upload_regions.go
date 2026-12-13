package channels

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime"
	"github.com/aws/aws-sdk-go-v2/service/bedrockruntime/types"
	"github.com/aws/smithy-go/auth/bearer"

	"go-admin/app/nasub/service/awsregionauth"
	"go-admin/app/nasub/service/awsregionconfig"
	"go-admin/app/nasub/service/dto"
	"go-admin/app/nasub/service/newapi"
)

// New API stores one credential format and model mapping per channel.
type bedrockKeys struct {
	kind   string
	lines  []string // credentials without a region, in memory for this submission only
	region string   // explicitly provided on every line, or absent on every line
}

func (r CreateRequest) isBedrockCategoryBatch() bool {
	return r.RetryOfSupply == 0 && r.Type == typeAWS && r.CategoryCode != "" && r.Mode == "batch"
}

func (r CreateRequest) usesBedrockCategoryRules() bool {
	if r.RetryOfSupply > 0 {
		return r.autoBedrockRefill
	}
	return r.Type == typeAWS && r.CategoryCode != ""
}

// Older deployments accept an unscoped bearer token (also alongside AK/SK
// pairs in an aggregate). Those submissions retain the template's routing.
func usesLegacyBedrockToken(raw string) bool {
	hasToken := false
	for line := range strings.SplitSeq(raw, "\n") {
		if strings.HasPrefix(line, "ABSK") && !strings.Contains(line, "|") {
			hasToken = true
			continue
		}
		id, secret, ok := strings.Cut(line, "|")
		if !ok || id == "" || secret == "" || strings.Contains(secret, "|") || strings.HasPrefix(id, "ABSK") {
			return false
		}
	}
	return hasToken
}

func parseBedrockKeys(raw string) (bedrockKeys, error) {
	return parseBedrockUploadKeys(raw, false)
}

// Current AK/SK uploads discover signing regions. Registered Bedrock API keys
// can also limit the region search to one explicitly configured region.
func parseBedrockUploadKeys(raw string, categoryRules bool) (bedrockKeys, error) {
	var keys bedrockKeys
	for i, line := range strings.Split(raw, "\n") {
		parts := strings.Split(line, "|")
		kind, size := "ak_sk", 2
		if strings.HasPrefix(parts[0], "ABSK") {
			kind, size = "api_key", 1
		}
		if len(parts) < size || len(parts) > size+1 ||
			slices.ContainsFunc(parts, func(part string) bool { return !isBareToken(part) }) {
			if categoryRules {
				return keys, uploadPrecheckErrf(400, "第 %d 行 Bedrock 密钥格式有误，请填写 AK|SK 或已登记的 ABSK 密钥", i+1)
			}
			return keys, uploadPrecheckErrf(400, "第 %d 行 Bedrock 密钥格式有误，请填写 AK|SK 或 Bedrock API Key，可在末尾追加 |区域", i+1)
		}
		if provider := tokenProvider(parts[0]); provider != 0 && provider != typeAWS {
			return keys, uploadPrecheckErrf(400, "第 %d 行密钥格式与 Bedrock 渠道不符", i+1)
		}
		region := ""
		if len(parts) > size {
			region = parts[size]
			if !bedrockRegion.MatchString(region) {
				return keys, uploadPrecheckErrf(400, "第 %d 行 Bedrock 密钥的区域格式有误，例如 us-east-1", i+1)
			}
			if categoryRules && kind == "ak_sk" {
				region = ""
			}
		}
		if categoryRules {
			if kind == "api_key" && parts[0] == "ABSK" {
				return keys, uploadPrecheckErrf(400, "第 %d 行请填写完整的 ABSK 密钥", i+1)
			}
			if i > 0 && keys.kind != kind {
				return keys, uploadPrecheckErrf(400, "第 %d 行密钥格式与本批次不一致，请分开上传 AK|SK 和 ABSK 密钥", i+1)
			}
		}
		if i > 0 && (keys.kind != kind || keys.region != region) {
			return keys, uploadPrecheckErrf(400, "同一条 Bedrock 渠道的密钥格式和指定区域需要一致")
		}
		keys.kind, keys.region = kind, region
		keys.lines = append(keys.lines, strings.Join(parts[:size], "|"))
	}
	return keys, nil
}

func (k bedrockKeys) forRegion(region string) string {
	lines := make([]string, len(k.lines))
	for i, line := range k.lines {
		lines[i] = line + "|" + region
	}
	return strings.Join(lines, "\n")
}

func awsRegionalKey(raw, region string) (string, error) {
	keys, err := parseBedrockKeys(raw)
	if err != nil {
		return "", err
	}
	if keys.region != "" && keys.region != region {
		return "", errf(400, "新密钥的区域必须与渠道区域 %s 一致", region)
	}
	return keys.forRegion(region), nil
}

type awsBucketRoute struct {
	dto.AWSRegionBucket
	mapping map[string]string
}
type regionModel struct{ region, model string }
type bedrockUpload struct {
	keys      bedrockKeys
	groups    []awsBucketRoute
	confirmed sync.Map // regionModel -> bool, shared by all receivers for these keys
	check     func(context.Context, string, string) (available, timedOut bool)
}

// Each eligible template can place one channel in each enabled bucket.
// Keep receipts in template/bucket order, including earlier template errors.
func expandAWSMatches(ctx context.Context, plan *bedrockUpload, hits []matchedHit, pos []int, matches []MatchOutcome, completed map[int64]map[string]bool) ([]matchedHit, []int, []MatchOutcome, error) {
	var regionalHits []matchedHit
	var regionalPos []int
	var outcomes []MatchOutcome
	next := 0
	for i, original := range matches {
		if next == len(pos) || pos[next] != i {
			outcomes = append(outcomes, original)
			continue
		}
		h := hits[next]
		next++
		done := completed[h.tpl.ID]
		// Each of the three configured groups checks one region and one model at
		// a time. A slow group cannot consume the deadline of the other groups.
		type bucketResult struct {
			hit     matchedHit
			outcome MatchOutcome
			err     error
		}
		results := make([]bucketResult, len(plan.groups))
		var checks sync.WaitGroup
		for j, bucket := range plan.groups {
			if done[""] || done[bucket.Code] {
				continue
			}
			checks.Go(func() {
				results[j].hit, results[j].outcome, results[j].err = plan.route(ctx, h, original, bucket)
			})
		}
		checks.Wait()
		for _, result := range results {
			if result.err != nil {
				return nil, nil, nil, result.err
			}
			if result.outcome.AWSBucket == "" {
				continue // already completed
			}
			if result.hit.region != "" {
				regionalHits = append(regionalHits, result.hit)
				regionalPos = append(regionalPos, len(outcomes))
			}
			outcomes = append(outcomes, result.outcome)
		}
	}
	return regionalHits, regionalPos, outcomes, nil
}

// Regional entries name final upstream models. A category entry may name
// either a final model or an alias with a target in this particular region.
func bedrockRegionMappings(category, regional map[string]string) map[string]string {
	if len(category) == 0 {
		return regional
	}
	effective := maps.Clone(category)
	for public, alias := range category {
		if target := regional[alias]; target != "" {
			effective[public] = target
		}
	}
	maps.Copy(effective, regional)
	return effective
}

func (p *uploadPlanner) prepareBedrockUpload(ctx context.Context, keys bedrockKeys) (*bedrockUpload, error) {
	buckets, err := awsregionconfig.Load(ctx, p.orm)
	if err != nil {
		return nil, err
	}
	plan := &bedrockUpload{keys: keys}
	for _, bucket := range buckets {
		if !bucket.Enabled || len(bucket.Regions) == 0 || (keys.region != "" && !slices.Contains(bucket.Regions, keys.region)) {
			continue
		}
		mapping, err := loadAWSBucketModelMappings(ctx, p.orm, bucket.Code)
		if err != nil {
			return nil, err
		}
		if keys.region != "" {
			bucket.Regions = []string{keys.region}
		}
		plan.groups = append(plan.groups, awsBucketRoute{bucket, bedrockRegionMappings(p.category, mapping)})
	}
	if len(plan.groups) == 0 {
		if keys.region == "" {
			return nil, uploadPrecheckErrf(503, "没有已启用的 AWS 区域组，请在模型配置中启用区域后重试")
		}
		return nil, uploadPrecheckErrf(400, "AWS 区域未启用或指定的区域不在启用列表中")
	}
	categoryRules := p.req.usesBedrockCategoryRules()
	if keys.region != "" && !categoryRules {
		return plan, nil
	}
	owner := p.owner.UserID
	if categoryRules {
		registered, err := awsregionauth.ResolveBedrockConnections(owner, keys.lines)
		switch {
		case err == nil:
			plan.keys.lines = registered
			plan.check = bedrockModelCheck(plan.keys)
			return plan, nil
		case !errors.Is(err, awsregionauth.ErrUnverified):
			return nil, uploadPrecheckErrf(503, "无法读取供应商的 Bedrock 专用连接配置，请联系管理员")
		case keys.kind == "api_key":
			return nil, uploadPrecheckErrf(400, "该供应商尚未配置与本次 ABSK 密钥匹配的 Bedrock 专用连接，请联系管理员")
		}
	}
	if keys.kind != "ak_sk" {
		return nil, uploadPrecheckErrf(400, "Bedrock API Key 请使用 APIKey|区域 指定已启用的区域")
	}
	ids := make([]string, len(keys.lines))
	for i, line := range keys.lines {
		ids[i], _, _ = strings.Cut(line, "|")
	}
	if err := awsregionauth.Verify(ctx, owner, ids); err != nil {
		if errors.Is(err, awsregionauth.ErrUnavailable) {
			if categoryRules {
				return nil, uploadPrecheckErrf(503, "尚未开始区域检测。当前密钥未匹配该供应商已登记的 Bedrock 连接，IAM 绑定也暂不可用。请管理员检查连接配置后重试")
			}
			return nil, uploadPrecheckErrf(503, "AWS 归属验证未配置或暂不可用，请联系管理员检查供应商 IAM 配置")
		}
		return nil, uploadPrecheckErrf(400, "自动检测仅适用于该供应商已绑定的 IAM 用户密钥")
	}
	plan.check = bedrockModelCheck(keys)
	return plan, nil
}

// The AWS SDK chooses the official endpoint. The caller supplies only
// connections from the owner's inventory or independently verified IAM keys.
func bedrockModelCheck(keys bedrockKeys) func(context.Context, string, string) (bool, bool) {
	client := &http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return func(ctx context.Context, region, model string) (bool, bool) {
		for _, line := range keys.lines {
			opts := bedrockruntime.Options{Region: region, RetryMaxAttempts: 1, HTTPClient: client}
			if keys.kind == "api_key" {
				opts.AuthSchemePreference = []string{"httpBearerAuth"}
				opts.BearerAuthTokenProvider = bearer.StaticTokenProvider{Token: bearer.Token{Value: line}}
			} else {
				id, secret, _ := strings.Cut(line, "|")
				opts.Credentials = credentials.NewStaticCredentialsProvider(id, secret, "")
			}
			reply, err := bedrockruntime.New(opts).Converse(ctx, &bedrockruntime.ConverseInput{
				ModelId: aws.String(model), InferenceConfig: &types.InferenceConfiguration{MaxTokens: aws.Int32(1)},
				Messages: []types.Message{{Role: types.ConversationRoleUser, Content: []types.ContentBlock{&types.ContentBlockMemberText{Value: "Hi"}}}},
			})
			if err != nil {
				var networkError net.Error
				return false, errors.Is(err, context.DeadlineExceeded) || errors.As(err, &networkError) && networkError.Timeout()
			}
			if !bedrockModelAnswered(reply) {
				return false, false
			}
		}
		return true, false
	}
}

func bedrockModelAnswered(reply *bedrockruntime.ConverseOutput) bool {
	if reply == nil {
		return false
	}
	message, ok := reply.Output.(*types.ConverseOutputMemberMessage)
	if !ok || message == nil || message.Value.Role != types.ConversationRoleAssistant {
		return false
	}
	switch reply.StopReason {
	case types.StopReasonMaxTokens:
		// The one-token probe may exhaust its budget before producing visible text.
		if reply.Usage != nil && aws.ToInt32(reply.Usage.OutputTokens) > 0 {
			return true
		}
	case types.StopReasonEndTurn, types.StopReasonStopSequence:
	default:
		return false
	}
	for _, block := range message.Value.Content {
		if text, ok := block.(*types.ContentBlockMemberText); ok && text != nil && text.Value != "" {
			return true
		}
	}
	return false
}

func (p *bedrockUpload) route(ctx context.Context, hit matchedHit, match MatchOutcome, bucket awsBucketRoute) (matchedHit, MatchOutcome, error) {
	match.AWSBucket = bucket.Code
	region := p.keys.region
	if p.check != nil {
		candidates := slices.DeleteFunc(ModelList(hit.ch.Models), func(model string) bool {
			return bucket.mapping[model] == ""
		})
		match.Models = ""
		if len(candidates) == 0 {
			match.PrecheckFailed = true
			match.Msg = fmt.Sprintf("AWS %s 分组未给所选模型配置重定向或分类映射", bucket.Code)
			return matchedHit{}, match, nil
		}
		var timedOut bool
		region, hit.verifiedModels, timedOut = p.verifiedRoute(ctx, bucket, candidates)
		if region == "" {
			match.PrecheckFailed = true
			if timedOut {
				match.Msg = fmt.Sprintf("AWS %s 分组的模型验证超时，可重新验证", bucket.Code)
			} else {
				match.Msg = fmt.Sprintf("AWS %s 分组没有验证通过的已配置映射模型", bucket.Code)
			}
			return matchedHit{}, match, nil
		}
		if timedOut {
			match.Msg = "部分模型验证超时，仅上传已验证的模型"
		}
		hit.ch.Models = strings.Join(hit.verifiedModels, ",")
	}
	ch, err := p.channel(hit.ch, bucket)
	if err != nil {
		return matchedHit{}, match, err
	}
	hit.ch, hit.key = ch, p.keys.forRegion(region)
	hit.bucket, hit.region = bucket.Code, region
	match.AWSRegion, match.Models = region, ch.Models
	return hit, match, nil
}

// One channel signs in one physical region. Keep models confirmed there for
// every submitted key. Do not combine successes from different regions.
func (p *bedrockUpload) verifiedRoute(ctx context.Context, bucket awsBucketRoute, candidates []string) (string, []string, bool) {
	anyTimeout := false
	for i, region := range bucket.Regions {
		regional := ctx
		cancel := func() {}
		if deadline, ok := ctx.Deadline(); ok {
			regional, cancel = context.WithTimeout(ctx, time.Until(deadline)/time.Duration(len(bucket.Regions)-i))
		}
		var verified []string
		timedOut := false
		for _, public := range candidates {
			pair := regionModel{region, bucket.mapping[public]}
			cached, ok := p.confirmed.Load(pair)
			if !ok {
				if regional.Err() != nil {
					timedOut = true
					continue
				}
				passed, timeout := p.check(regional, region, pair.model)
				cached = passed
				if timeout || !passed && regional.Err() != nil {
					timedOut = true
				} else {
					p.confirmed.Store(pair, cached)
				}
			}
			if cached.(bool) {
				verified = append(verified, public)
			}
		}
		cancel()
		if len(verified) > 0 {
			return region, verified, timedOut
		}
		anyTimeout = anyTimeout || timedOut
	}
	return "", nil, anyTimeout
}

func (p *bedrockUpload) channel(base newapi.ChannelInput, bucket awsBucketRoute) (newapi.ChannelInput, error) {
	var err error
	base.ModelMapping, err = selectedModelMapping(base.ModelMapping, base.Models, bucket.mapping)
	if err != nil {
		return base, err
	}
	base.Settings, err = applyAWSKeyKind(base.Settings, p.keys.kind)
	return base, err
}

func syncVerifiedBedrockPlacement(ctx context.Context, api newapi.PoolAPI, lookup newapi.NameLookupAPI, id int, name, search, remark string, ch newapi.ChannelInput, checkWriteAllowed func() error) (string, error) {
	// Historical push names can contain a local batch label. Search by the
	// placement suffix, require its ownership remark, then check the full name.
	foundID, found, err := lookup.FindChannelByName(ctx, search, remark)
	if err != nil || !found || foundID != id {
		return "", errors.New("已存在渠道归属无法核对")
	}
	current, err := api.Channel(ctx, id)
	if err != nil {
		return "", errors.New("无法读取站点已存在渠道，请核对后重试")
	}
	if current.ID != id || current.Type != typeAWS || !newapi.HasPushName(current.Name, name) {
		return "", errors.New("已存在渠道身份不符")
	}
	extra := ch.Extra
	extra.Tag = aws.ToString(current.Tag)
	if err := checkWriteAllowed(); err != nil {
		return "", err
	}
	if err := api.SetKey(ctx, id, ch.Key, current.Name, ch.Models, extra); err != nil {
		return "", errors.New("无法同步站点已存在渠道的区域和模型，请核对后重试")
	}
	return extra.Tag, nil
}
