package baseurl

import "testing"

func TestAllowedHostPatterns(t *testing.T) {
	for _, rule := range []string{"api.example.com", "*.{region}.example.com", "*.com", "*.co.uk", "https://api.example.com", "api.example.com/path", "127.0.0.1", "*", "bedrock-{region}.example.com", "x.{region}.com"} {
		want := rule == "api.example.com"
		if ValidPattern(rule) != want {
			t.Errorf("ValidPattern(%q) want %v", rule, want)
		}
	}
	rules := []string{"bedrock.{region}.example.com", "*.allowed.example", "fixed.example.com"}
	for _, rule := range rules {
		if !ValidPattern(rule) {
			t.Fatalf("expected valid rule %q", rule)
		}
	}
	for _, tc := range []struct{ input, want string }{
		{"bedrock.us-east-1.example.com/", "https://bedrock.us-east-1.example.com"},
		{"https://FIXED.example.com:443", "https://fixed.example.com"},
		{"https://one.allowed.example", "https://one.allowed.example"},
		{"https://two.one.allowed.example", ""},
		{"https://allowed.example", ""},
		{"https://bedrock.INVALID.example.com", ""},
		{"https://bedrock.eu-west-1.example.com.example.org", ""},
		{"https://fixed.example.com@else.example", ""},
		{"https://other@fixed.example.com", ""},
		{"https://fixed.example.com:8080", ""},
		{"http://fixed.example.com", ""},
		{"https://fixed.example.com/?x=1", ""},
		{"https://fixed.example.com/#other", ""},
		{"https://fixed.example.com/api", ""},
	} {
		got, ok := Endpoint(AWS, tc.input, rules)
		if got != tc.want || ok != (tc.want != "") {
			t.Errorf("Endpoint(%q)=(%q,%v), want %q", tc.input, got, ok, tc.want)
		}
	}
	if got, ok := Endpoint(Azure, "api.allowed.example/openai/v1/", rules); !ok || got != "https://api.allowed.example/openai/v1" {
		t.Fatalf("Azure endpoint with path: %q, %v", got, ok)
	}
}
