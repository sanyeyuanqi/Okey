package newapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSetChannelPrioritySendsOnlyIDAndPriorityIncludingZero(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut || r.URL.Path != "/api/channel/" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		var body map[string]int
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("read priority body: %v", err)
		}
		if value, ok := body["priority"]; len(body) != 2 || !ok || value != 0 || body["id"] != 123 {
			t.Errorf("priority update modified unexpected fields: %v", body)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer server.Close()
	if err := NewBearerClient(server.URL, "test-token", 1).
		SetChannelPriority(context.Background(), 123, 0); err != nil {
		t.Fatal(err)
	}
}
