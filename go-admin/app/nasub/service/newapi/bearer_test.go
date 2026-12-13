package newapi

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestBearerClientAuthenticatesManagementAndExport(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/channel/", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"success":true,"data":{"items":[],"total":0}}`)
	})
	mux.HandleFunc("/api/log/export", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintln(w, `{"success":true,"data":{"count":0}}`)
	})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" || r.Header.Get("New-Api-User") != "42" {
			t.Error("missing bearer credentials")
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		mux.ServeHTTP(w, r)
	}))
	defer server.Close()
	client := NewBearerClient(server.URL, "test-token", 42)
	if err := client.Ping(t.Context()); err != nil {
		t.Fatal(err)
	}
	stat, err := client.StreamLogs(t.Context(), 10, 20, func(LogRow) error { return nil })
	if err != nil || stat.Reported != 0 {
		t.Fatalf("stream report = %d, err = %v", stat.Reported, err)
	}
}

func TestBearerClientFollowsOnlySameOriginRedirects(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("credentialed request reached a different origin")
	}))
	defer other.Close()
	mux := http.NewServeMux()
	mux.HandleFunc("/api/channel/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/same-origin", http.StatusTemporaryRedirect)
	})
	mux.HandleFunc("/same-origin", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("New-Api-User") != "42" || r.Header.Get("Authorization") != "Bearer test-token" {
			t.Error("credentials absent after same-origin redirect")
		}
		fmt.Fprint(w, `{"success":true,"data":{}}`)
	})
	mux.HandleFunc("/api/user/self", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusTemporaryRedirect)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	client := NewBearerClient(server.URL, "test-token", 42)
	if err := client.Ping(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := client.WhoAmI(t.Context()); err == nil {
		t.Fatal("cross-origin redirect unexpectedly succeeded")
	}
}
