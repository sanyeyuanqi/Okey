package channels

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/newapi"
)

type officialTestTransport func(*http.Request) (*http.Response, error)

func (f officialTestTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func directTestSpec() Spec {
	sp := Spec{ChannelInput: newapi.ChannelInput{Type: 24, Models: "public", BaseURL: "https://custom-relay.invalid"}}
	sp.Setting = `{"proxy":"socks5h://channel-proxy.invalid:1080"}`
	sp.ModelMapping = `{"public":"gemini-upstream"}`
	return sp
}

func TestOfficialRequestConnectsOnlyToConfiguredProxy(t *testing.T) {
	sp := directTestSpec()
	sp.Setting = `{"proxy":"http://channel-proxy.invalid:3128"}`
	client := newapi.DirectClient(directTestTimeout)
	defer client.CloseIdleConnections()
	requests := make(chan *http.Request, 1)
	client.Transport.(*http.Transport).DialContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		if address != "channel-proxy.invalid:3128" {
			t.Errorf("dialed %q instead of the configured proxy", address)
			return nil, errors.New("unexpected destination")
		}
		local, proxy := net.Pipe()
		go func() {
			defer proxy.Close()
			req, err := http.ReadRequest(bufio.NewReader(proxy))
			if err != nil {
				return
			}
			requests <- req
			_, _ = io.WriteString(proxy, "HTTP/1.1 502 Bad Gateway\r\nContent-Length: 0\r\n\r\n")
		}()
		return local, nil
	}
	result := runDirect(context.Background(), sp, "public", "", client, func() (string, error) {
		return "fixture-primary", nil
	})
	if result.Status != "unavailable" {
		t.Fatalf("proxy refused the tunnel, got %s", result.Status)
	}
	select {
	case req := <-requests:
		if req.Method != http.MethodConnect || req.Host != "generativelanguage.googleapis.com:443" || req.Header.Get("x-goog-api-key") != "" {
			t.Fatal("unexpected proxy CONNECT request")
		}
	default:
		t.Fatal("proxy received no request")
	}
}

func TestDirectChannelRunsOneMappedRequestOverConfiguredProxy(t *testing.T) {
	sp := directTestSpec()
	client := newapi.DirectClient(directTestTimeout)
	proxyFor := client.Transport.(*http.Transport).Proxy
	calls := 0
	client.Transport = officialTestTransport(func(req *http.Request) (*http.Response, error) {
		calls++
		proxy, err := proxyFor(req)
		if err != nil || proxy == nil || proxy.String() != "socks5h://channel-proxy.invalid:1080" {
			t.Fatal("request did not select the channel's configured proxy")
		}
		if req.Method != http.MethodPost || req.URL.String() != "https://generativelanguage.googleapis.com/v1beta/models/gemini-upstream:generateContent" ||
			req.Header.Get("x-goog-api-key") != "fixture-primary" {
			t.Fatal("wrong provider, authentication or mapped model")
		}
		body, err := io.ReadAll(req.Body)
		if err != nil || !strings.Contains(string(body), `"text":"local test"`) {
			t.Fatal("request does not use the supplied content")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"candidates":[{}]}`))}, nil
	})
	result := runDirect(context.Background(), sp, "public", "local test", client, func() (string, error) {
		return "fixture-primary\nfixture-secondary", nil
	})
	if calls != 1 || !result.OK || result.Status != "success" || result.Model != "public" {
		t.Fatalf("calls=%d results=%+v", calls, result)
	}
}

func TestDirectUnavailableWithoutProxyOrOfficialEndpoint(t *testing.T) {
	for _, tc := range []struct {
		name        string
		setting     string
		channelType int
		base        string
	}{
		{"no proxy", "", 1, ""},
		{"bad proxy", `{"proxy":"invalid"}`, 1, ""},
		{"unsupported", directTestSpec().Setting, typeAWS, ""},
		{"foreign Azure", directTestSpec().Setting, typeAzure, "https://tenant.openai.azure.com.foreign.invalid"},
		{"bad Azure authority", directTestSpec().Setting, models.ChannelTypeAzureClaude, "https://user@sample.services.ai.azure.com/anthropic"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sp := directTestSpec()
			sp.Type, sp.Setting, sp.BaseURL = tc.channelType, tc.setting, tc.base
			client := &http.Client{Transport: officialTestTransport(func(*http.Request) (*http.Response, error) {
				t.Fatal("unexpected outgoing request")
				return nil, nil
			})}
			result := runDirect(context.Background(), sp, "public", "", client, func() (string, error) {
				t.Fatal("credential was read before configuration checks")
				return "", nil
			})
			if result.OK || result.Status != "unavailable" {
				t.Fatalf("results=%+v", result)
			}
		})
	}
}

func TestDirectChannelHandlesUpstreamFailuresWithoutDisclosure(t *testing.T) {
	for _, tc := range []struct {
		name         string
		code         int
		body         string
		requestError error
		key          string
		keyError     error
		wantCalls    int
		status       string
	}{
		{"denied", 403, "fixture-sensitive-message", nil, "fixture-key", nil, 1, "failed"},
		{"redirect", 307, "", nil, "fixture-key", nil, 1, "unavailable"},
		{"rate limit", 429, "fixture-sensitive-message", nil, "fixture-key", nil, 1, "unavailable"},
		{"bad response", 200, "fixture-sensitive-message", nil, "fixture-key", nil, 1, "unavailable"},
		{"network failure", 0, "", errors.New("fixture-sensitive-message"), "fixture-key", nil, 1, "unavailable"},
		{"timeout", 0, "", context.DeadlineExceeded, "fixture-key", nil, 1, "unavailable"},
		{"empty key", 0, "", nil, "", nil, 0, "unavailable"},
		{"masked key", 0, "", nil, "abc****xyz\nfixture-secondary", nil, 0, "unavailable"},
		{"key read error", 0, "", nil, "", errors.New("fixture-sensitive-message"), 0, "unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			client := &http.Client{Transport: officialTestTransport(func(req *http.Request) (*http.Response, error) {
				calls++
				if calls > 1 {
					t.Fatal("redirect followed")
				}
				if tc.requestError != nil {
					return nil, tc.requestError
				}
				return &http.Response{StatusCode: tc.code, Header: http.Header{"Location": []string{"https://foreign.invalid/fixture-sensitive-message"}},
					Body: io.NopCloser(strings.NewReader(tc.body))}, nil
			})}
			result := runDirect(context.Background(), directTestSpec(), "public", "", client, func() (string, error) {
				return tc.key, tc.keyError
			})
			data, err := json.Marshal(result)
			if err != nil || calls != tc.wantCalls || result.Status != tc.status || result.OK || result.Msg == "" {
				t.Fatalf("calls=%d results=%+v", calls, result)
			}
			for _, sensitive := range []string{"fixture", "foreign.invalid", "channel-proxy.invalid"} {
				if strings.Contains(string(data), sensitive) {
					t.Fatal("result exposed private diagnostic data")
				}
			}
		})
	}
}

func TestDirectClaudeIntakeUsesItsProvider(t *testing.T) {
	for _, tc := range []struct {
		category      string
		currentType   int
		base, wantURL string
	}{
		{"azure_claude", models.ChannelTypeAzureClaude, "https://demo.services.ai.azure.com/anthropic", "https://demo.services.ai.azure.com/anthropic/v1/messages"},
		{"vercel_claude", models.ChannelTypeVercelClaude, "https://custom-relay.invalid", "https://ai-gateway.vercel.sh/v1/messages"},
		{"anthropic_claude", typeAnthropic, "https://custom-relay.invalid", "https://api.anthropic.com/v1/messages"},
	} {
		for _, intake := range []int{tc.currentType, typeAnthropic} {
			sp := Spec{UploadCategory: tc.category, ChannelInput: newapi.ChannelInput{Type: intake, BaseURL: tc.base}}
			dr, err := buildDirectRequest(directIntakeType(sp), sp.ChannelInput, "public", "hi", "fixture")
			if err != nil || dr.url != tc.wantURL {
				t.Fatalf("category=%s type=%d: %v %v", tc.category, intake, dr, err)
			}
		}
	}
}
