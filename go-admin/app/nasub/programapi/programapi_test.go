package programapi

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/go-admin-team/go-admin-core/v2/sdk"
	"gorm.io/gorm"

	"go-admin/app/nasub/middleware"
	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/audit"
	"go-admin/app/nasub/service/channels"
)

func programUploadDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	if err := db.AutoMigrate(&models.Pool{}, &models.PortalProfile{}); err != nil {
		t.Fatal(err)
	}
	previous := sdk.Runtime.GetDbByTenant("*")
	sdk.Runtime.SetDbByTenant("*", db)
	t.Cleanup(func() { sdk.Runtime.SetDbByTenant("*", previous) })
	return db
}

func TestUploadPausedForSupplierToken(t *testing.T) {
	t.Setenv(channels.NewKeyUploadsEnv, "")
	db := programUploadDB(t)
	if err := db.Create(&models.Pool{Name: "configured", BaseUrl: "https://receiver.example", IntakeConfigured: true, AcceptNew: true}).Error; err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	r.POST("/api/channel", func(c *gin.Context) { channelsCreate(c, Identity{UserID: 8}) })
	r.GET("/api/channel/models", func(c *gin.Context) { channelModels(c, Identity{UserID: 8}) })

	for _, body := range []string{`{"mode":"single","key":"sample"}`, `{"retry_of_supply":42}`, "invalid json"} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/api/channel", strings.NewReader(body)))
		var res struct {
			Success bool
			Message string
		}
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil || w.Code != http.StatusServiceUnavailable || res.Success || res.Message != channels.UploadPausedMessage {
			t.Fatalf("paused upload: HTTP %d %s", w.Code, w.Body.String())
		}
	}

	w := httptest.NewRecorder()
	r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/channel/models", nil))
	var catalog struct {
		Success bool
		Data    []any
	}
	if err := json.Unmarshal(w.Body.Bytes(), &catalog); err != nil || !catalog.Success || catalog.Data == nil || len(catalog.Data) != 0 {
		t.Fatalf("paused model list: %s", w.Body.String())
	}
}

func seedProgramToken(t *testing.T, db *gorm.DB) string {
	t.Helper()
	if err := db.Exec("CREATE TABLE sys_role (role_id INTEGER PRIMARY KEY, role_key TEXT, deleted_at INTEGER)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO sys_role VALUES (1, ?, 0), (2, ?, 0), (3, 'retired', 1)", models.RoleKeyPortal, models.RoleKeyPortalSub).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE TABLE sys_user (user_id INTEGER PRIMARY KEY, username TEXT, status TEXT, role_id INTEGER)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE TABLE nasub_api_token (id INTEGER PRIMARY KEY, user_id INTEGER, token_hash TEXT, expires_at INTEGER, last_used_at INTEGER)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO sys_user VALUES (8, 'supplier-test', '2', 1)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.PortalProfile{UserId: 8, Level: models.LevelSupplier}).Error; err != nil {
		t.Fatal(err)
	}
	const token = "ptl_test-only-program-upload"
	hash := sha256.Sum256([]byte(token))
	if err := db.Exec("INSERT INTO nasub_api_token VALUES (1, 8, ?, 0, 0)", hex.EncodeToString(hash[:])).Error; err != nil {
		t.Fatal(err)
	}
	return token
}

func TestProgramWriteAuditSnapshotsTokenOwnerRoleKey(t *testing.T) {
	t.Setenv(channels.NewKeyUploadsEnv, "")
	db := programUploadDB(t)
	if err := db.AutoMigrate(&models.AuditLog{}); err != nil {
		t.Fatal(err)
	}
	token := seedProgramToken(t, db)
	r := gin.New()
	r.Use(middleware.Audit())
	Register(r)
	// A missing or retired role must not turn an authenticated request into a 401.
	want := []string{models.RoleKeyPortal, models.RoleKeyPortalSub, "", ""}
	for i := range want {
		if err := db.Exec("UPDATE sys_user SET role_id = ? WHERE user_id = 8", i+1).Error; err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/channel", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusServiceUnavailable {
			t.Fatalf("role %d: expected paused upload, got HTTP %d", i+1, w.Code)
		}
	}
	var events []models.AuditLog
	if err := db.Order("id").Find(&events).Error; err != nil {
		t.Fatal(err)
	}
	if len(events) != len(want) {
		t.Fatalf("got %d events, want %d", len(events), len(want))
	}
	for i, event := range events {
		var detail struct{ Role string }
		if err := json.Unmarshal(event.Detail, &detail); err != nil {
			t.Fatal(err)
		}
		if event.ActorId != 8 || detail.Role != want[i] {
			t.Fatalf("event %d: got actor %d role %q, want actor 8 role %q", i, event.ActorId, detail.Role, want[i])
		}
	}
}

func TestConfiguredSupplierUploadKeepsTokenAuthorizationAndValidation(t *testing.T) {
	t.Setenv(channels.NewKeyUploadsEnv, "true")
	db := programUploadDB(t)
	site := models.Pool{Name: "receiver", BaseUrl: "https://receiver.example", IntakeConfigured: true, AcceptNew: true, AcceptedCategories: []string{"openai_gpt"}}
	if err := db.Create(&site).Error; err != nil {
		t.Fatal(err)
	}
	token := seedProgramToken(t, db)
	r := gin.New()
	Register(r)
	request := func(header, body string, wantStatus int) {
		t.Helper()
		w := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/channel", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", header)
		r.ServeHTTP(w, req)
		var res struct {
			Success bool
			Message string
		}
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil || w.Code != wantStatus || res.Success || res.Message == channels.UploadPausedMessage {
			t.Fatalf("active token upload: HTTP %d %s", w.Code, w.Body.String())
		}
	}
	request("", "invalid json", http.StatusUnauthorized)
	request("Bearer ptl_wrong-token", "invalid json", http.StatusUnauthorized)
	request("Bearer "+token, "invalid json", http.StatusBadRequest)
	request("Bearer "+token, `{"template_id":123}`, http.StatusBadRequest)
	if err := db.AutoMigrate(&models.Template{}, &models.TypeModels{}, &models.AuditLog{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.Template{Name: "receiver-template", ChannelType: 1, PoolId: int64(site.Id), Models: "test-model", BaseUrl: "https://private-upstream.example", Enabled: true}).Error; err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	if err := db.Exec("UPDATE nasub_api_token SET last_used_at = 0").Error; err != nil {
		t.Fatal(err)
	}
	modelRequest := httptest.NewRequest(http.MethodGet, "/api/channel/models", nil)
	modelRequest.Header.Set("Authorization", "Bearer "+token)
	r.ServeHTTP(w, modelRequest)
	rows, count, err := audit.Page(db, audit.PageQuery{WritesOnly: true, Method: "GET"})
	if err != nil || count != 1 || len(rows) != 1 || rows[0].Action != "token.used" || rows[0].ActorId != 8 ||
		strings.Contains(string(rows[0].Detail), token) || !strings.Contains(string(rows[0].Detail), "/api/channel/models") {
		t.Fatalf("missing or unsafe usage audit: count=%d err=%v", count, err)
	}
	var detail struct{ Role string }
	if err := json.Unmarshal(rows[0].Detail, &detail); err != nil || detail.Role != models.RoleKeyPortal {
		t.Fatalf("unexpected token.used role %q, err=%v", detail.Role, err)
	}
	var catalog struct {
		Success bool
		Data    []map[string]any
	}
	if err := json.Unmarshal(w.Body.Bytes(), &catalog); err != nil || w.Code != http.StatusOK || !catalog.Success || len(catalog.Data) != 1 || catalog.Data[0]["models"] != "test-model" {
		t.Fatalf("active program catalogue: HTTP %d %s", w.Code, w.Body.String())
	}
	if _, exposed := catalog.Data[0]["base_url"]; exposed {
		t.Fatal("supplier model catalogue exposed the upstream baseline address")
	}
	if err := db.Exec("UPDATE sys_user SET status = '1' WHERE user_id = 8").Error; err != nil {
		t.Fatal(err)
	}
	request("Bearer "+token, "invalid json", http.StatusUnauthorized)
}

func TestProgramUploadPolicyFailureIsOpaque(t *testing.T) {
	t.Setenv(channels.NewKeyUploadsEnv, "true")
	db := programUploadDB(t)
	if err := db.Migrator().DropTable(&models.Pool{}); err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	r.POST("/api/channel", func(c *gin.Context) { channelsCreate(c, Identity{UserID: 8}) })
	r.GET("/api/channel/models", func(c *gin.Context) { channelModels(c, Identity{UserID: 8}) })
	for _, tc := range []struct{ method, path string }{{http.MethodPost, "/api/channel"}, {http.MethodGet, "/api/channel/models"}} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(tc.method, tc.path, nil))
		var res struct {
			Success bool
			Message string
		}
		if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil || w.Code != http.StatusInternalServerError || res.Success || strings.Contains(res.Message, "nasub_pool") {
			t.Fatalf("failed gate leaked details or succeeded: HTTP %d %s", w.Code, w.Body.String())
		}
	}
}

func TestProgramChannelReadsExposeTheSameClassification(t *testing.T) {
	db := programUploadDB(t)
	if err := db.AutoMigrate(&models.Supply{}, &models.Channel{}, &models.ChannelPlacement{}, &models.Template{}); err != nil {
		t.Fatal(err)
	}
	r := gin.New()
	self := Identity{UserID: 8}
	r.GET("/api/channel", func(c *gin.Context) { channelsList(c, self) })
	r.GET("/api/channel/:id", func(c *gin.Context) { channelGet(c, self) })
	request := func(path string, dst any) {
		t.Helper()
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		var response struct {
			Success bool
			Data    json.RawMessage
		}
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || !response.Success || w.Code != http.StatusOK {
			t.Fatalf("%s: %s", path, w.Body.String())
		}
		if err := json.Unmarshal(response.Data, dst); err != nil {
			t.Fatal(err)
		}
	}
	var list struct {
		Items []channels.Classification
		Total int
	}
	request("/api/channel", &list)
	if list.Items == nil || list.Total != 0 || len(list.Items) != 0 {
		t.Fatalf("empty list %+v", list)
	}
	if err := db.AutoMigrate(&models.ModelPlatform{}, &models.ModelPlatformCategory{}, &models.CustomModelCategory{}, &models.ModelCategoryDisplayName{}); err != nil {
		t.Fatal(err)
	}
	for _, row := range []any{
		&models.ModelPlatform{ID: 5, Name: "Sample platform"},
		&models.ModelCategoryDisplayName{Code: "azure_claude", Name: "Sample format"},
		&models.Channel{Id: 201, OwnerUserId: 8, Spec: json.RawMessage(`{"upload_category":"azure_claude","upload_platform_id":5}`)},
		&models.Channel{Id: 202, OwnerUserId: 9, Spec: json.RawMessage(`{}`)},
	} {
		if err := db.Create(row).Error; err != nil {
			t.Fatal(err)
		}
	}
	request("/api/channel", &list)
	var item channels.Classification
	request("/api/channel/201", &item)
	if list.Total != 1 || len(list.Items) != 1 || list.Items[0] != item || item.CategoryName != "Sample format" || item.PlatformName != "Sample platform" {
		t.Fatalf("list %+v, detail %+v", list, item)
	}
}
