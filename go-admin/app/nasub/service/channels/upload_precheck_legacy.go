package channels

import (
	"regexp"
	"strings"
)

// Older receipts joined template names and messages without escaping separators.
// Accept only complete entries with a known regional precheck failure.
var legacyBucketPrecheck = regexp.MustCompile(`^[^：；\r\n]+：AWS (us|eu|global) 分组(未给所选模型配置重定向或分类映射|的模型验证超时，可重新验证|没有验证通过的已配置映射模型)$`)

// Some retained aggregates recorded that *any* match failed a precheck.
// An explicit site write failure in the same aggregate establishes that the
// batch reached the upload stage. Leave ambiguous messages as recorded.
func legacyAggregateReachedUpload(message string) bool {
	details, ok := strings.CutPrefix(message, "全部命中推送失败：")
	if !ok {
		return false
	}
	for entry := range strings.SplitSeq(details, "；") {
		_, reason, ok := strings.Cut(entry, "：")
		if !ok {
			continue
		}
		switch strings.TrimSuffix(reason, "（结果未知，请上站点按名核对）") {
		case "new-api 暂时不可用", "new-api 限流，请约 3 分钟后再试", "new-api 响应缺少渠道 id，请稍后重试":
			return true
		}
	}
	return false
}

func legacyUploadPrecheckFailed(message string) bool {
	switch message {
	case "尚未开始区域检测。当前密钥未匹配该供应商已登记的 Bedrock 连接，IAM 绑定也暂不可用。请管理员检查连接配置后重试",
		"AWS 归属验证未配置或暂不可用，请联系管理员检查供应商 IAM 配置",
		"AWS 归属验证未配置或暂不可用。可填写 AK|SK|区域 手动指定区域",
		"无法读取供应商的 Bedrock 专用连接配置，请联系管理员",
		"该供应商尚未配置与本次 ABSK 密钥匹配的 Bedrock 专用连接，请联系管理员",
		"自动检测仅适用于该供应商已绑定的 IAM 用户密钥",
		"没有已启用的 AWS 区域组，请在模型配置中启用区域后重试",
		"AWS 区域未启用或指定的区域不在启用列表中",
		"Bedrock API Key 请使用 APIKey|区域 指定已启用的区域",
		"同一条 Bedrock 渠道的密钥格式和指定区域需要一致",
		"AWS Bedrock 分类支持 AK|SK 和 ABSK 密钥，不支持 Claude 代理模式",
		"Vertex AI API 密钥模式请填写一把 Google API 密钥",
		"Vertex AI API 密钥模式只支持单个上号",
		"所选密钥格式与渠道类型不匹配":
		return true
	}
	if strings.HasPrefix(message, "AWS 上传前筛选未找到可提交的区域和模型。") {
		return true
	}
	details, ok := strings.CutPrefix(message, "全部命中推送失败：")
	if !ok {
		return false
	}
	for entry := range strings.SplitSeq(details, "；") {
		if !legacyBucketPrecheck.MatchString(entry) {
			return false
		}
	}
	return true
}
