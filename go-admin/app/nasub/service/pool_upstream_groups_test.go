package service

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/go-admin-team/go-admin-core/v2/sdk/service"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/runtime"
	"go-admin/app/nasub/service/connection"
	"go-admin/app/nasub/service/newapi"
)

func TestUpstreamGroupsUsesSelectedPool(t *testing.T) {
	db := proxyPoolDB(t)
	if err := db.AutoMigrate(&models.Pool{}); err != nil {
		t.Fatal(err)
	}
	site := models.Pool{Name: "selected", BaseUrl: "https://selected.example"}
	if err := db.Create(&site).Error; err != nil {
		t.Fatal(err)
	}
	var refuse atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/group/" {
			t.Errorf("unexpected upstream request: %s %s", r.Method, r.URL.Path)
		}
		if refuse.Load() {
			fmt.Fprint(w, `{"success":false,"message":"internal upstream details"}`)
			return
		}
		fmt.Fprint(w, `{"success":true,"data":["selected-group"]}`)
	}))
	defer server.Close()
	previous := runtime.SwapPools(connection.Fixed(
		&connection.Pool{ID: int64(site.Id) + 10},
		&connection.Pool{ID: int64(site.Id), API: newapi.NewBearerClient(server.URL, "test-token", 1)},
	))
	defer runtime.SwapPools(previous)
	s := Pools{Service: service.Service{Orm: db}}
	groups, err := s.UpstreamGroups(t.Context(), site.Id)
	if err != nil || !slices.Equal(groups, []string{"selected-group"}) {
		t.Fatalf("selected instance groups=%v, err=%v", groups, err)
	}
	checkFailure := func(want int) {
		t.Helper()
		_, err := s.UpstreamGroups(t.Context(), site.Id)
		var safe *connection.Error
		if !errors.As(err, &safe) || safe.Status != want || safe.Msg == "" || strings.Contains(safe.Msg, "internal upstream details") {
			t.Fatalf("want business error %d, got %v", want, err)
		}
	}
	refuse.Store(true)
	checkFailure(http.StatusBadGateway)
	runtime.SwapPools(connection.Fixed(&connection.Pool{ID: int64(site.Id) + 10}))
	checkFailure(http.StatusServiceUnavailable)
}
