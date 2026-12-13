package service

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/go-admin-team/go-admin-core/v2/sdk/service"
	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/connection"
)

func TestRemovePoolForgetsOnlyItsLocalConfiguration(t *testing.T) {
	db := proxyPoolDB(t)
	if err := db.AutoMigrate(&models.Pool{}, &models.Template{}); err != nil {
		t.Fatal(err)
	}
	pool := models.Pool{Name: "A", BaseUrl: "https://a.example", AcceptNew: true}
	if err := db.Create(&pool).Error; err != nil {
		t.Fatal(err)
	}
	templates := []models.Template{
		{Name: "A intake", PoolId: int64(pool.Id), Enabled: true},
		{Name: "other intake", PoolId: int64(pool.Id + 1), Enabled: true},
	}
	if err := db.Create(&templates).Error; err != nil {
		t.Fatal(err)
	}
	history := models.ChannelPlacement{ChannelId: 31, PoolId: int64(pool.Id), State: models.PlacementCreated}
	if err := db.Create(&history).Error; err != nil {
		t.Fatal(err)
	}
	s := Pools{Service: service.Service{Orm: db}}
	if err := s.Remove(context.Background(), pool.Id, 4, "operator"); err != nil {
		t.Fatal(err)
	}
	var enabled []string
	if err := db.Model(&models.Template{}).Where("enabled = ?", true).Pluck("name", &enabled).Error; err != nil || len(enabled) != 1 || enabled[0] != "other intake" {
		t.Fatalf("remaining destinations %v, err %v", enabled, err)
	}
	if err := db.Where("channel_id = ? AND pool_id = ?", 31, pool.Id).First(&models.ChannelPlacement{}).Error; err != nil {
		t.Fatalf("placement history: %v", err)
	}
	if err := db.Where("action = ? AND actor_id = ?", "pool.delete", 4).First(&models.AuditLog{}).Error; err != nil {
		t.Fatal(err)
	}
	var missing *connection.Error
	if err := s.Remove(context.Background(), pool.Id, 4, "operator"); !errors.As(err, &missing) || missing.Status != http.StatusNotFound {
		t.Fatalf("repeat remove: %v", err)
	}
}
