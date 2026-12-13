package version_local

import (
	"reflect"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	adminmodels "go-admin/app/admin/models"
	common "go-admin/common/models"
)

const localNavigationTestVersion = "local-navigation-1807200000000"

type localNavigationGrant struct {
	RoleId int
	MenuId int
}

func seedLocalNavigationTest(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&adminmodels.SysRole{}, &adminmodels.SysMenu{}, &common.Migration{}); err != nil {
		t.Fatal(err)
	}
	menus := []adminmodels.SysMenu{
		{MenuId: 2, MenuName: "Admin", Title: "系统管理", Path: "/admin", Paths: "/0/2", Component: "Layout", MenuType: "M", Sort: 10},
		{MenuId: 9500, MenuName: "NaSubAdmin", Title: "总览与账户", Path: "/nasub", Paths: "/0/9500", Component: "Layout", MenuType: "M", Sort: 111},
		{MenuId: 9545, MenuName: "NaSubAdminChannelDir", Paths: "/0/9545", Component: "Layout", MenuType: "M", Sort: 113},
		{MenuId: 9546, MenuName: "NaSubAdminBillingDir", Paths: "/0/9546", Component: "Layout", MenuType: "M", Sort: 114},
		{MenuId: 9547, MenuName: "NaSubAdminOpsDir", Paths: "/0/9547", Component: "Layout", MenuType: "M", Sort: 115},
		{MenuId: 9630, MenuName: "NaSubPortalBillingDir", Paths: "/0/9630", Component: "Layout", MenuType: "M", Sort: 116},
		{MenuId: 3, MenuName: "SysUserManage", Title: "用户管理", Path: "/admin/sys-user", Paths: "/0/2/3", Component: "/admin/sys-user/index", MenuType: "C", ParentId: 2, Sort: 10, Permission: "admin:sysUser:list"},
		{MenuId: 43, Title: "新增管理员", Paths: "/0/2/3/43", MenuType: "F", ParentId: 3, Sort: 10, Action: "POST", Permission: "admin:sysUser:add"},
		{MenuId: 52, MenuName: "SysRoleManage", Title: "角色管理", Path: "/admin/sys-role", Paths: "/0/2/52", Component: "/admin/sys-role/index", MenuType: "C", ParentId: 2, Sort: 20, NoCache: true, Permission: "admin:sysRole:list"},
		{MenuId: 224, Title: "新增角色", Paths: "/0/2/52/224", MenuType: "F", ParentId: 52, Sort: 1, Permission: "admin:sysRole:add"},
		// 528 shares the textual prefix /0/2/52, but is not a descendant of 52.
		{MenuId: 528, MenuName: "SysApiManage", Title: "接口管理", Path: "/admin/sys-api", Paths: "/0/2/528", Component: "/admin/sys-api/index", MenuType: "C", ParentId: 2, Sort: 30, Permission: "admin:sysApi:list"},
		{MenuId: 9531, MenuName: "NaSubAdminAuditLogs", Title: "操作日志", Path: "/nasub/admin/auditlogs", Paths: "/0/9547/9531", Component: "/nasub/admin/auditlogs/index", MenuType: "C", ParentId: 9547, Sort: 7},
		{MenuId: 9543, MenuName: "NaSubAdminAnomalies", Title: "同步异常", Path: "/nasub/admin/anomalies", Paths: "/0/9547/9543", Component: "/nasub/admin/anomalies/index", MenuType: "C", ParentId: 9547, Sort: 6},
		{MenuId: 9534, MenuName: "NaSubAdminUpload", Title: "上号", Path: "/nasub/admin/upload", Paths: "/0/9545/9534", Component: "/nasub/admin/upload/index", MenuType: "C", ParentId: 9545, Sort: 2},
		{MenuId: 9541, MenuName: "NaSubAdminRequestLogs", Title: "请求日志", Path: "/nasub/admin/request-logs", Paths: "/0/9546/9541", Component: "/nasub/admin/request-logs/index", MenuType: "C", ParentId: 9546, Sort: 3},
		{MenuId: 9615, MenuName: "NaSubPortalRequestLogs", Title: "请求日志", Path: "/portal/request-logs", Paths: "/0/9630/9615", Component: "/nasub/portal/request-logs/index", MenuType: "C", ParentId: 9630, Sort: 3},
	}
	if err := db.Create(&menus).Error; err != nil {
		t.Fatal(err)
	}
	roles := []adminmodels.SysRole{{RoleId: 1, RoleKey: "admin"}, {RoleId: 2, RoleKey: "limited"}}
	if err := db.Create(&roles).Error; err != nil {
		t.Fatal(err)
	}
	grants := []localNavigationGrant{{1, 2}, {1, 3}, {1, 43}, {1, 52}, {1, 224}, {1, 528}, {1, 9500}, {1, 9531}, {1, 9543}, {2, 52}, {2, 224}, {2, 9615}}
	if err := db.Table("sys_role_menu").Create(&grants).Error; err != nil {
		t.Fatal(err)
	}
	return db
}

func localNavigationMenus(t *testing.T, db *gorm.DB) []adminmodels.SysMenu {
	t.Helper()
	var menus []adminmodels.SysMenu
	if err := db.Order("menu_id").Find(&menus).Error; err != nil {
		t.Fatal(err)
	}
	return menus
}

func localNavigationGrants(t *testing.T, db *gorm.DB) []localNavigationGrant {
	t.Helper()
	var grants []localNavigationGrant
	if err := db.Table("sys_role_menu").Order("role_id, menu_id").Find(&grants).Error; err != nil {
		t.Fatal(err)
	}
	return grants
}

func TestLocalNavigationMovesMenusWithoutChangingPermissions(t *testing.T) {
	db := seedLocalNavigationTest(t)
	want := localNavigationMenus(t, db)
	grants := localNavigationGrants(t, db)
	if err := applyLocalNavigation(db, localNavigationTestVersion, "local-navigation"); err != nil {
		t.Fatal(err)
	}
	got := localNavigationMenus(t, db)
	if len(got) != len(want) {
		t.Fatalf("menu count changed: got %d, want %d", len(got), len(want))
	}
	for i := range want {
		switch want[i].MenuId {
		case 2:
			want[i].Sort = 118
		case 3:
			want[i].ParentId, want[i].Sort, want[i].Paths = 9500, 2, "/0/9500/3"
		case 43:
			want[i].Paths = "/0/9500/3/43"
		case 52:
			want[i].ParentId, want[i].Sort, want[i].Paths = 9500, 3, "/0/9500/52"
		case 224:
			want[i].Paths = "/0/9500/52/224"
		case 9531:
			want[i].ParentId, want[i].Sort, want[i].Paths = 2, 40, "/0/2/9531"
		case 9543:
			want[i].ParentId, want[i].Sort, want[i].Paths = 2, 50, "/0/2/9543"
		case 9534:
			want[i].Title = "上传密钥"
		case 9541, 9615:
			want[i].Title = "消费日志"
		}
		// The only other permitted change is GORM's update timestamp.
		got[i].UpdatedAt = want[i].UpdatedAt
		if !reflect.DeepEqual(got[i], want[i]) {
			t.Fatalf("menu %d changed unexpectedly:\ngot  %+v\nwant %+v", want[i].MenuId, got[i], want[i])
		}
	}
	if after := localNavigationGrants(t, db); !reflect.DeepEqual(after, grants) {
		t.Fatalf("role grants changed: got %v, want %v", after, grants)
	}
	var records []common.Migration
	if err := db.Find(&records).Error; err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].Version != localNavigationTestVersion || records[0].AppCode != "local-navigation" {
		t.Fatalf("completion record = %+v", records)
	}
}

func TestLocalNavigationRollsBackWhenRequiredMenuIsMissing(t *testing.T) {
	for _, tc := range []struct {
		name string
		id   int
	}{{"destination after earlier moves", 2}, {"last renamed page", 9615}} {
		t.Run(tc.name, func(t *testing.T) {
			db := seedLocalNavigationTest(t)
			if err := db.Where("menu_id = ?", tc.id).Delete(&adminmodels.SysMenu{}).Error; err != nil {
				t.Fatal(err)
			}
			before, grants := localNavigationMenus(t, db), localNavigationGrants(t, db)
			if err := applyLocalNavigation(db, localNavigationTestVersion, "local-navigation"); err == nil {
				t.Fatal("missing required menu should fail")
			}
			if after := localNavigationMenus(t, db); !reflect.DeepEqual(after, before) {
				t.Fatal("failed migration left partial menu changes")
			}
			if after := localNavigationGrants(t, db); !reflect.DeepEqual(after, grants) {
				t.Fatal("failed migration changed role grants")
			}
			var count int64
			if err := db.Model(&common.Migration{}).Count(&count).Error; err != nil || count != 0 {
				t.Fatalf("failed migration recorded completion: count=%d, err=%v", count, err)
			}
		})
	}
}

func TestLocalNavigationRerunPreservesLaterCustomizations(t *testing.T) {
	db := seedLocalNavigationTest(t)
	if err := applyLocalNavigation(db, localNavigationTestVersion, "local-navigation"); err != nil {
		t.Fatal(err)
	}
	for _, change := range []struct {
		id     int
		fields map[string]interface{}
	}{
		{3, map[string]interface{}{"parent_id": 9547, "paths": "/0/9547/3", "sort": 77}},
		{43, map[string]interface{}{"paths": "/0/9547/3/43"}},
		{2, map[string]interface{}{"sort": 99}},
		{9534, map[string]interface{}{"title": "后来修改的标题"}},
	} {
		if err := db.Model(&adminmodels.SysMenu{}).Where("menu_id = ?", change.id).Updates(change.fields).Error; err != nil {
			t.Fatal(err)
		}
	}
	before, grants := localNavigationMenus(t, db), localNavigationGrants(t, db)
	if err := applyLocalNavigation(db, localNavigationTestVersion, "local-navigation"); err != nil {
		t.Fatal(err)
	}
	if after := localNavigationMenus(t, db); !reflect.DeepEqual(after, before) {
		t.Fatal("rerun overwrote later menu customizations")
	}
	if after := localNavigationGrants(t, db); !reflect.DeepEqual(after, grants) {
		t.Fatal("rerun changed role grants")
	}
	var count int64
	if err := db.Model(&common.Migration{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("rerun duplicated completion: count=%d, err=%v", count, err)
	}
}
