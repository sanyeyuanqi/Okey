package channels

import "testing"

func TestLegacyUploadPrecheckFailed(t *testing.T) {
	const noBinding = "尚未开始区域检测。当前密钥未匹配该供应商已登记的 Bedrock 连接，IAM 绑定也暂不可用。请管理员检查连接配置后重试"
	const noIAM = "AWS 归属验证未配置或暂不可用，请联系管理员检查供应商 IAM 配置"
	const manualRegion = "AWS 归属验证未配置或暂不可用。可填写 AK|SK|区域 手动指定区域"
	const vertexKey = "Vertex AI API 密钥模式请填写一把 Google API 密钥"
	const summary = "AWS 上传前筛选未找到可提交的区域和模型。"
	const aggregate = "全部命中推送失败："
	const unmapped = "模板一：AWS us 分组未给所选模型配置重定向或分类映射"
	const timedOut = "模板一：AWS eu 分组的模型验证超时，可重新验证"
	const unverified = "模板二：AWS global 分组没有验证通过的已配置映射模型"
	for _, tc := range []struct {
		message string
		want    bool
	}{
		{noBinding, true},
		{noIAM, true},
		{manualRegion, true},
		{vertexKey, true},
		{summary + unmapped, true},
		{aggregate + unmapped, true},
		{aggregate + unmapped + "；" + timedOut + "；" + unverified, true},
		{"", false},
		{aggregate, false},
		{aggregate + unmapped + "；", false},
		{"New API: " + noBinding, false},
		{aggregate + "模板一：" + manualRegion, false},
		{manualRegion + "（New API）", false},
		{aggregate + "模板一：" + vertexKey, false},
		{aggregate + "模板一：" + summary + unmapped, false},
		{aggregate + "模板一：New API：" + noIAM, false},
		{aggregate + "模板一：New API：" + unmapped, false},
		{aggregate + unmapped + "；模板二：new-api 响应缺少渠道 id，请稍后重试", false},
		{aggregate + unmapped + "…", false},
		{"HTTP 400 Bad Request", false},
		{"HTTP 502 Bad Gateway", false},
	} {
		if got := legacyUploadPrecheckFailed(tc.message); got != tc.want {
			t.Errorf("legacyUploadPrecheckFailed(%q) = %v, want %v", tc.message, got, tc.want)
		}
	}
}
