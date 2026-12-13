package models

import (
	"strings"
	"testing"
)

func TestModelPlatformCodeValidationAndLegacyGenerationStayBounded(t *testing.T) {
	for _, code := range []string{"a", "0", "openai_gpt", "a-b_2", strings.Repeat("a", 64)} {
		if !IsValidModelPlatformCode(code) {
			t.Fatalf("valid platform code rejected: %q", code)
		}
	}
	for _, code := range []string{"", "Upper", "_a", "-a", "a b", "a/b", "a.b", "中文", strings.Repeat("a", 65)} {
		if IsValidModelPlatformCode(code) {
			t.Fatalf("invalid platform code accepted: %q", code)
		}
	}
	for _, tc := range []struct{ name, want string }{{"Anthropic", "anthropic"}, {"  Cloud API  ", "cloud_api"}, {"中文平台", "platform_42"}} {
		if got := ModelPlatformCodeBase(tc.name, 42); got != tc.want {
			t.Fatalf("legacy platform %q => %q, want %q", tc.name, got, tc.want)
		}
	}
	for _, n := range []int{1, 2, 10, 1000} {
		if got := ModelPlatformCodeCandidate(strings.Repeat("a", 64), n); !IsValidModelPlatformCode(got) {
			t.Fatalf("collision suffix exceeded the code contract: %q", got)
		}
	}
}
