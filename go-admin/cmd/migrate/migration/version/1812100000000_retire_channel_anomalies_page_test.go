package version

import (
	"testing"

	adminmodels "go-admin/app/admin/models"
	"go-admin/app/nasub/models"
	common "go-admin/common/models"
)

func TestRetireChannelAnomaliesPageKeepsLedgerAndOtherGrants(t *testing.T) {
	db := openGenMenuDB(t)
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := db.AutoMigrate(&common.Migration{}); err != nil {
		t.Fatal(err)
	}
	addRole(t, db, 1, "admin", 2, 9531)
	// 先执行建表迁移，验证存量菜单、接口和真实台账结构都能正确升级。
	if err := _1805900000000NasubChannelAnomaly(db, "1805900000000"); err != nil {
		t.Fatal(err)
	}
	entry := models.ChannelAnomaly{ChannelId: 17, Fingerprint: "preserve", Occurrences: 3, Detail: `{"old":2,"new":1}`}
	if err := db.Create(&entry).Error; err != nil {
		t.Fatal(err)
	}
	menus := []adminmodels.SysMenu{
		{MenuId: 2, MenuType: "M", MenuName: "Admin"},
		{MenuId: 9531, MenuType: "C", ParentId: 2, MenuName: "NaSubAdminAuditLogs"},
		{MenuId: 9910, MenuType: "C", ParentId: 2, Component: "/nasub/admin/anomalies/index"},
		{MenuId: 9911, MenuType: "F", ParentId: 9910},
	}
	if err := db.Create(&menus).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Delete(&adminmodels.SysMenu{}, 9910).Error; err != nil {
		t.Fatal(err)
	}
	addRole(t, db, 2, "ops", 2, 9531, 9543, 9910, 9911)
	const path = "/api/v1/nasub/channel-anomalies"
	const logs = "/api/v1/nasub/auditlogs"
	apis := []adminmodels.SysApi{{Id: 12, Path: path, Action: "POST"}, {Id: 13, Path: logs, Action: "GET"}}
	if err := db.Create(&apis).Error; err != nil {
		t.Fatal(err)
	}
	// 同时覆盖其他菜单上的旧接口关联和旧菜单上的其他接口关联。
	if err := db.Exec("INSERT INTO sys_menu_api_rule (sys_menu_menu_id,sys_api_id) SELECT 9531,id FROM sys_api").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO sys_menu_api_rule (sys_menu_menu_id,sys_api_id) VALUES (9543,13),(9910,13),(9911,13)").Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec(`INSERT INTO casbin_rule (ptype,v0,v1,v2) VALUES
		('p','admin',?,'GET'),('p','ops',?,'GET'),('p','ops',?,'POST'),('p','ops',?,'GET')`, path, path, path, logs).Error; err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 2; i++ {
		if err := retireChannelAnomaliesPage(db, "nasub-retire-anomalies-1812100000000", "nasub-retire-anomalies"); err != nil {
			t.Fatal(err)
		}
	}
	for query, want := range map[string]int{
		"SELECT COUNT(*) FROM sys_menu WHERE menu_id IN (9543,9910,9911) AND deleted_at=0":                                              0,
		"SELECT COUNT(*) FROM sys_menu WHERE menu_id IN (2,9531) AND deleted_at=0":                                                      2,
		"SELECT COUNT(*) FROM sys_role_menu WHERE menu_id IN (9543,9910,9911)":                                                          0,
		"SELECT COUNT(*) FROM sys_role_menu WHERE menu_id IN (2,9531)":                                                                  4,
		"SELECT COUNT(*) FROM sys_menu_api_rule":                                                                                        2,
		"SELECT COUNT(*) FROM sys_menu_api_rule WHERE sys_menu_menu_id=9531 AND sys_api_id IN (12,13)":                                  2,
		"SELECT COUNT(*) FROM sys_api WHERE deleted_at=0":                                                                               2,
		"SELECT COUNT(*) FROM sys_api WHERE id IN (12,13) AND deleted_at=0":                                                             2,
		"SELECT COUNT(*) FROM sys_migration WHERE version='nasub-retire-anomalies-1812100000000' AND app_code='nasub-retire-anomalies'": 1,
	} {
		var got int
		if err := db.Raw(query).Scan(&got).Error; err != nil || got != want {
			t.Errorf("%s: got %d, want %d, err %v", query, got, want, err)
		}
	}
	if got := policies(t, db, "admin"); len(got) != 0 {
		t.Errorf("admin retained %v", got)
	}
	if got := policies(t, db, "ops"); !equal(got, []string{"GET " + logs, "POST " + path}) {
		t.Errorf("unexpected ops permissions: %v", got)
	}
	var saved models.ChannelAnomaly
	if err := db.First(&saved, entry.Id).Error; err != nil || saved.Fingerprint != entry.Fingerprint ||
		saved.Occurrences != entry.Occurrences || saved.Detail != entry.Detail {
		t.Errorf("anomaly ledger changed: %+v, %v", saved, err)
	}
}
