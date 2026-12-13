package newapi

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

func TestUpstreamGroupsUsesInstanceAuthentication(t *testing.T) {
	for _, mode := range []string{"bearer", "login"} {
		t.Run(mode, func(t *testing.T) {
			mux := http.NewServeMux()
			mux.HandleFunc("POST /api/user/login", func(w http.ResponseWriter, r *http.Request) {
				if mode != "login" {
					t.Error("unexpected login request")
				}
				fmt.Fprint(w, `{"success":true,"data":{"access_token":"session","access_expires_at":4102444800}}`)
			})
			mux.HandleFunc("GET /api/group/{$}", func(w http.ResponseWriter, r *http.Request) {
				token, user := "session", ""
				if mode == "bearer" {
					token, user = "test-token", "42"
				}
				if r.Header.Get("Authorization") != "Bearer "+token || r.Header.Get("New-Api-User") != user {
					t.Error("unexpected management credentials")
				}
				fmt.Fprint(w, `{"success":true,"data":["vip"," default ","vip",""]}`)
			})
			server := httptest.NewServer(mux)
			defer server.Close()
			var client *Client
			if mode == "bearer" {
				client = NewBearerClient(server.URL, "test-token", 42)
			} else {
				client = NewClient(server.URL, "operator:test-password")
			}
			groups, err := UpstreamGroups(t.Context(), client)
			if err != nil || !slices.Equal(groups, []string{"default", "vip"}) {
				t.Fatalf("groups %v, error %v", groups, err)
			}
		})
	}
}

func TestUpstreamGroupsDistinguishesEmptyAndUnavailable(t *testing.T) {
	for _, tc := range []struct {
		body string
		ok   bool
	}{
		{`{"success":true,"data":[]}`, true},
		{`{"success":false,"message":"access denied"}`, false},
		{`{"success":true,"data":null}`, false},
		{`{"success":true,"data":{"unexpected":true}}`, false},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			fmt.Fprint(w, tc.body)
		}))
		groups, err := UpstreamGroups(t.Context(), NewBearerClient(server.URL, "test-token", 1))
		server.Close()
		if (err == nil) != tc.ok || tc.ok && (groups == nil || len(groups) != 0) {
			t.Fatalf("response %s: groups %v, error %v", tc.body, groups, err)
		}
	}
}
