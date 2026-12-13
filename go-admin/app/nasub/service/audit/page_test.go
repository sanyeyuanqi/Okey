package audit

import (
	"fmt"
	"net/url"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"go-admin/app/nasub/models"
)

// Page 是审计表唯一的读侧：按人/动作/目标/结果/时间过滤，时间倒序分页。

// go test -count=N 会在同一进程里重跑同一测试，共享内存库按名字复用会让
// 第二遍撞上第一遍的数据——每次开库给一份全新的（序号递增）。
var pageDBRun atomic.Int64

func newAuditPageDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:%s-%d?mode=memory&cache=shared", t.Name(), pageDBRun.Add(1))), &gorm.Config{})
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := db.AutoMigrate(&models.AuditLog{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return db
}

func TestPageFiltersAndOrder(t *testing.T) {
	db := newAuditPageDB(t)
	seed := []models.AuditLog{
		{ActorId: 1, ActorName: "admin", Action: "channel.create", TargetType: "channel", TargetId: "9", Success: true, Detail: []byte(`{"count":2}`)},
		{ActorId: 2, ActorName: "supplier-a", Action: "channel.create", TargetType: "channel", TargetId: "10", Success: false},
		{ActorId: 1, ActorName: "admin", Action: "pool.test", TargetType: "pool", TargetId: "", Success: true},
	}
	// created_at 错开：倒序断言才有意义
	base := time.Now()
	for i := range seed {
		seed[i].CreatedAt = base.Add(-time.Duration(3-i) * time.Minute)
		if err := db.Create(&seed[i]).Error; err != nil {
			t.Fatalf("seed row %d: %v", i, err)
		}
	}

	all, n, err := Page(db, PageQuery{})
	if err != nil || int(n) != 3 || len(all) != 3 {
		t.Fatalf("Page() = %d rows, count %d, err %v; want 3/3/nil", len(all), n, err)
	}
	if all[0].Action != "pool.test" {
		t.Errorf("newest row = %s, want pool.test (时间倒序)", all[0].Action)
	}
	if all[2].Detail == nil {
		t.Error("detail column lost in scan")
	}

	byName, n, err := Page(db, PageQuery{ActorName: "supp"})
	if err != nil || int(n) != 1 || len(byName) != 1 || byName[0].ActorName != "supplier-a" {
		t.Fatalf("actor filter = %v/%d/%v, want supplier-a/1/nil", byName, n, err)
	}
	byFail, n, err := Page(db, PageQuery{Success: "0"})
	if err != nil || int(n) != 1 || byFail[0].Success {
		t.Fatalf("success=0 filter = %v/%d/%v, want the failed row", byFail, n, err)
	}
	byTarget, n, err := Page(db, PageQuery{Target: "pool"})
	if err != nil || int(n) != 1 || byTarget[0].TargetType != "pool" {
		t.Fatalf("target filter = %v/%d/%v", byTarget, n, err)
	}
	window, n, err := Page(db, PageQuery{Start: base.Add(-2 * time.Minute).Unix()})
	if err != nil || int(n) != 2 {
		t.Fatalf("start filter = %d rows/%d/%v, want the 2 newest", len(window), n, err)
	}

	paged, n, err := Page(db, PageQuery{PageIndex: 2, PageSize: 2})
	if err != nil || int(n) != 3 || len(paged) != 1 {
		t.Fatalf("page 2 of size 2 = %d rows, count %d, err %v; want 1/3/nil", len(paged), n, err)
	}
}

func TestPageSeparatesLegacyHintsFromRecordedFacts(t *testing.T) {
	db := newAuditPageDB(t)
	for _, stmt := range []string{
		"CREATE TABLE sys_user (user_id INTEGER PRIMARY KEY, username TEXT, role_id INTEGER, deleted_at INTEGER)",
		"CREATE TABLE sys_role (role_id INTEGER PRIMARY KEY, role_key TEXT, deleted_at INTEGER)",
		"INSERT INTO sys_user VALUES (1, 'tester', 3, 0), (2, 'deleted', 3, 1)",
		"INSERT INTO sys_role VALUES (3, 'ops', 0)",
	} {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatal(err)
		}
	}
	seed := []models.AuditLog{
		{ActorId: 1, ActorName: "tester", Action: "channel.create", TargetType: "channel", Success: true, Detail: []byte(`{"type":1}`)},
		{ActorId: 1, ActorName: "tester", Action: "channel.create", TargetType: "channel", Detail: []byte(`{"type":2}`)},
		{ActorId: 1, ActorName: "tester", Action: "channel.create", TargetType: "channel", TargetId: "token", Detail: []byte(`{"type":3}`)},
		{ActorId: 1, ActorName: "tester", Action: "pool.update", TargetType: "pool", Detail: []byte(`{"http_method":"PATCH","http_route":"/actual","role":"admin","http_status":403}`)},
		{ActorId: 2, ActorName: "deleted", Action: "pool.update", TargetType: "pool"},
		{ActorId: 1, ActorName: "former-name", Action: "channel.test", TargetType: "channel"},
		{ActorName: "system", Action: "pool.update", TargetType: "pool"},
	}
	if err := db.Create(&seed).Error; err != nil {
		t.Fatal(err)
	}
	q := PageQuery{WritesOnly: true, IncludeCurrentRole: true}
	rows, n, err := Page(db, q)
	if err != nil || n != 7 || len(rows) != 7 {
		t.Fatalf("page = %+v count=%d err=%v", rows, n, err)
	}
	if rows[6].CurrentRole != "ops" || rows[6].ReferenceRoute != "/api/v1/nasub/channels" || rows[6].ReferenceMethod != "POST" ||
		string(rows[6].Detail) != `{"type":1}` || rows[4].ReferenceRoute != "/api/channel" ||
		rows[2].ReferenceMethod != "PUT" || rows[2].ReferenceRoute != "/api/v1/nasub/pools/:id" {
		t.Fatalf("missing legacy context: %+v", rows)
	}
	for _, i := range []int{0, 1, 2, 3} {
		if rows[i].CurrentRole != "" || (i != 2 && (rows[i].ReferenceRoute != "" || rows[i].ReferenceMethod != "")) {
			t.Fatalf("misleading fallback on row %d: %+v", i, rows[i])
		}
	}
	q.Route, q.Method, q.PageIndex, q.PageSize = "NASUB/channels", "post", 2, 1
	rows, n, err = Page(db, q)
	if err != nil || n != 2 || len(rows) != 1 || rows[0].Id != seed[0].Id {
		t.Fatalf("filtered legacy page = %+v count=%d err=%v", rows, n, err)
	}
	q.Status = "200"
	if _, n, err = Page(db, q); err != nil || n != 0 {
		t.Fatalf("inferred an HTTP status from success: count=%d err=%v", n, err)
	}
}

func TestPageResolvesAccountRoleIdentifiers(t *testing.T) {
	db := newAuditPageDB(t)
	for _, stmt := range []string{
		"CREATE TABLE sys_user (user_id INTEGER PRIMARY KEY, username TEXT, role_id INTEGER, deleted_at INTEGER)",
		"CREATE TABLE sys_role (role_id INTEGER PRIMARY KEY, role_key TEXT, role_name TEXT, deleted_at INTEGER)",
		"INSERT INTO sys_role VALUES (1, 'nasub_custom_abc', '审核员', 0), (2, 'nasub_portal_sub', '子账户', 0)",
		"INSERT INTO sys_user VALUES (1, 'tester', 1, 0), (2, 'child', 2, 0)",
	} {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatal(err)
		}
	}
	seed := []models.AuditLog{
		{ActorId: 1, ActorName: "tester", Action: "user.admin_create_sub_account", Detail: []byte(`{"role":"nasub_portal_sub"}`)},
		{ActorId: 2, ActorName: "child", Action: "channel.create", Detail: []byte(`{"role":"supplier"}`)},
		{ActorId: 2, ActorName: "child", Action: "pool.update", Detail: []byte(`{"role":"nasub_custom_abc"}`)},
		{ActorId: 1, ActorName: "tester", Action: "pool.update", Detail: []byte(`{"role":"nasub_custom_removed"}`)},
	}
	if err := db.Create(&seed).Error; err != nil {
		t.Fatal(err)
	}
	rows, count, err := Page(db, PageQuery{IncludeCurrentRole: true, WritesOnly: true})
	if err != nil || count != 4 || len(rows) != 4 {
		t.Fatalf("page: count=%d rows=%v err=%v", count, rows, err)
	}
	if rows[0].RoleName != "" || rows[0].CurrentRole != "" || string(rows[0].Detail) != string(seed[3].Detail) ||
		rows[1].RoleName != "审核员" || rows[1].CurrentRole != "" || string(rows[1].Detail) != string(seed[2].Detail) {
		t.Fatalf("changed the recorded assignment: %+v", rows[:2])
	}
	if rows[2].CurrentRole != "nasub_portal_sub" || string(rows[2].Detail) != `{"legacy_role":"supplier"}` ||
		rows[3].CurrentRole != "nasub_custom_abc" || rows[3].RoleName != "审核员" || string(rows[3].Detail) != `{"target_role":"nasub_portal_sub"}` {
		t.Fatalf("legacy client type or subaccount confused with actor role: %+v", rows[2:])
	}
}

func TestHTTPFiltersBeforeCountAndPagination(t *testing.T) {
	db := newAuditPageDB(t)
	seed := []models.AuditLog{
		{Action: "pool.update", ActorName: "admin", Detail: []byte(`{"http_method":"PUT","http_route":"/api/v1/nasub/pools/:id","http_status":200}`)},
		{Action: "pool.update", ActorName: "admin", Detail: []byte(`{"http_method":"PUT","http_route":"/api/v1/nasub/pools/:id","http_status":"200"}`)},
		{Action: "pool.update", ActorName: "admin", Detail: []byte(`{"http_method":"PUT","http_route":"/api/v1/nasub/pools/:id","http_status":400}`)},
		{Action: "pool.update", ActorName: "operator", Detail: []byte(`{"http_method":"PUT","http_route":"/api/v1/nasub/pools/:id","http_status":200}`)},
		{Action: "pool.create", ActorName: "admin", Detail: []byte(`{"http_method":"POST","http_route":"/api/v1/nasub/pools","http_status":200}`)},
		{Action: "http.put", ActorName: "admin", Detail: []byte(`{"http_method":"PUT","http_route":"/api/v1/nasub/types/:channel_type","http_status":200,"query":"pools"}`)},
		{Action: "pool.update", ActorName: "admin", Detail: []byte(`{"http_method":"PUT","http_route":"/api/v1/nasub/pools/:id","http_status":200}`)},
	}
	for i := range seed {
		seed[i].CreatedAt = time.Unix(100+int64(i), 500000000)
	}
	if err := db.Create(&seed).Error; err != nil {
		t.Fatal(err)
	}
	params := url.Values{
		"actor_name": {"adm"}, "method": {"put"}, "route": {"POOLS"}, "status": {"200"},
		"writes_only": {"1"}, "start": {"100"}, "end": {"105"}, "pageIndex": {"2"}, "pageSize": {"1"},
	}
	rows, total, err := Page(db, PageQueryFromForm(params.Get))
	if err != nil || total != 2 || len(rows) != 1 || rows[0].Id != seed[0].Id {
		t.Fatalf("filtered page 2 = %+v, total %d, err %v", rows, total, err)
	}
	rows, total, err = Page(db, PageQuery{Start: 101, End: 101})
	if err != nil || total != 1 || len(rows) != 1 || rows[0].Id != seed[1].Id {
		t.Fatalf("inclusive final second = %+v, total %d, err %v", rows, total, err)
	}
	for route, want := range map[string]int64{"_": 1, "%": 0, "pools": 6, "' OR 1=1 --": 0} {
		_, n, err := Page(db, PageQuery{Route: route})
		if err != nil || n != want {
			t.Errorf("route %q: count %d, err %v, want %d", route, n, err, want)
		}
	}
}

func TestHTTPFiltersWithTextJSON(t *testing.T) {
	db := newAuditPageDB(t)
	const detail = `{"http_method":"PATCH","http_status":201}`
	if err := db.Exec("INSERT INTO nasub_audit_log (action, detail, deleted_at) VALUES (?, ?, 0), (?, ?, 0), (?, ?, 0)",
		"http.patch", detail, "pool.update", "", "pool.create", "{").Error; err != nil {
		t.Fatal(err)
	}
	rows, total, err := Page(db, PageQuery{Method: "patch", Status: "201"})
	if err != nil || total != 1 || len(rows) != 1 || string(rows[0].Detail) != detail {
		t.Fatalf("text JSON = %+v, total %d, err %v", rows, total, err)
	}
	rows, total, err = Page(db, PageQuery{WritesOnly: true})
	if err != nil || total != 3 || len(rows) != 3 || rows[0].Detail != nil || rows[1].Detail != nil {
		t.Fatalf("legacy empty or invalid detail = %+v, total %d, err %v", rows, total, err)
	}
}

func TestWritesOnlyKeepsLegacyActionsWithoutInventingHTTPFields(t *testing.T) {
	db := newAuditPageDB(t)
	seed := []models.AuditLog{
		{Action: "channel.create", TargetType: "channel", TargetId: "/pools", Success: true, Detail: []byte(`{"count":2}`)},
		{Action: "channel.push", ActorName: "system"},
		{Action: "settlement.statement"},
		{Action: "http.get", Detail: []byte("null")},
		{Action: "user.backend_forbidden", TargetType: "route", TargetId: "/api/v1/nasub/pools", Detail: []byte(`{"http_method":"GET"}`)},
		{Action: "user.workspace_disabled", TargetType: "route", TargetId: "/api/v1/nasub/pools/:id", Detail: []byte(`{"http_method":"DELETE"}`)},
		{Action: "http.head", Detail: []byte(`{"http_method":"HEAD"}`)},
		{Action: "http.patch", Success: false, Detail: []byte(`{"http_method":"PATCH","http_route":"/api/v1/nasub/models","http_status":200}`)},
	}
	if err := db.Create(&seed).Error; err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		query string
		want  []int
	}{
		{"", []int{8, 7, 6, 5, 4, 3, 2, 1}},
		{"writes_only=1", []int{8, 6, 2, 1}},
		{"writes_only=0&method=get", []int{5}},
		{"writes_only=1&method=get", nil},
		{"route=pools", []int{6, 5}},
		{"route=pools&writes_only=1", []int{6}},
		{"status=200&success=0", []int{8}},
		{"status=200&success=1", nil},
		{"status=403", nil},
	} {
		params, err := url.ParseQuery(tc.query)
		if err != nil {
			t.Fatal(err)
		}
		rows, total, err := Page(db, PageQueryFromForm(params.Get))
		got := make([]int, 0, len(rows))
		for _, row := range rows {
			got = append(got, row.Id)
		}
		if err != nil || total != int64(len(tc.want)) || !slices.Equal(got, tc.want) {
			t.Errorf("%q: got %v, total %d, err %v, want %v", tc.query, got, total, err, tc.want)
		}
	}
}
