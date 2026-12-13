package service

import (
	"strings"

	"go-admin/app/admin/models"
	nasubmodels "go-admin/app/nasub/models"
)

// Policies are derived solely from the selected menus, never retained just
// because the old role happened to hold them. Workspace menus also pass a
// domain allowlist so a stale/misconfigured API association cannot grant a
// supplier framework or backend-management authority.
func accountRolePolicies(roleKey string, menus []models.SysMenu) [][]string {
	seen := make(map[string]bool)
	policies := make([][]string, 0)
	workspace := roleKey == "nasub_portal" || roleKey == "nasub_portal_sub"
	custom := models.IsCustomAccountRole(roleKey)
	for _, menu := range menus {
		for _, api := range menu.SysApi {
			if !custom && nasubmodels.IsRetiredAPI(api.Path, api.Action) {
				continue
			}
			if workspace && !workspaceAccountAPI(api.Path, api.Action) {
				continue
			}
			if custom && !CustomRoleAPIAllowed(api.Path, api.Action) {
				continue
			}
			key := api.Action + " " + api.Path
			if seen[key] {
				continue
			}
			seen[key] = true
			policies = append(policies, []string{roleKey, api.Path, api.Action})
		}
	}
	return policies
}

// CustomRoleAPIAllowed is deliberately fail-closed for mutations. A new
// framework or control-plane endpoint cannot become grantable accidentally by
// attaching it to a menu. Read endpoints must belong to a selected backend
// menu; workspace, credential/token and auth-management domains stay excluded.
func CustomRoleAPIAllowed(path, method string) bool {
	if !strings.HasPrefix(path, "/api/v1/") || strings.ContainsAny(path, "*?#") ||
		nasubmodels.IsRetiredAPI(path, method) {
		return false
	}
	for _, prefix := range []string{"/api/v1/nasub/portal", "/api/v1/nasub/security", "/api/v1/nasub/tokens", "/api/v1/login", "/api/v1/logout"} {
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return false
		}
	}
	if method == "GET" {
		return true
	}
	switch method + " " + path {
	case "POST /api/v1/nasub/channels", "POST /api/v1/nasub/supplies/:id/status",
		"POST /api/v1/nasub/channels/:id/status", "POST /api/v1/nasub/channels/:id/test", "POST /api/v1/nasub/channels/:id/test-direct",
		"POST /api/v1/nasub/users/:id/settlements":
		return true
	default:
		return false
	}
}

// CanGrantMenuToCustomRole is shared with roleMenuTreeselect so controls that
// cannot actually be granted do not appear as selectable permissions. Load
// SysApi before calling it. Page/directory nodes retain backend reads, while
// buttons must have explicit, entirely grantable route associations.
func CanGrantMenuToCustomRole(menu models.SysMenu) bool {
	if menu.MenuId == 9600 || menu.MenuId == 9630 || menu.MenuId == 9631 {
		return false
	}
	for _, prefix := range []string{"/0/9600/", "/0/9630/", "/0/9631/"} {
		if strings.HasPrefix(menu.Paths, prefix) {
			return false
		}
	}
	if menu.Path == "/portal" || strings.HasPrefix(menu.Path, "/portal/") || strings.HasPrefix(menu.Path, "/portal-") {
		return false
	}
	if menu.MenuType != "F" {
		return true
	}
	if len(menu.SysApi) == 0 {
		return false
	}
	for _, api := range menu.SysApi {
		if !CustomRoleAPIAllowed(api.Path, api.Action) {
			return false
		}
	}
	return true
}

func workspaceAccountAPI(path, method string) bool {
	switch method + " " + path {
	case "GET /api/v1/nasub/board", "GET /api/v1/nasub/channels", "GET /api/v1/nasub/supplies",
		"GET /api/v1/nasub/channel-types", "GET /api/v1/nasub/pool-names",
		"POST /api/v1/nasub/channels", "POST /api/v1/nasub/channels/:id/test", "POST /api/v1/nasub/channels/:id/test-direct",
		"POST /api/v1/nasub/channels/:id/status", "POST /api/v1/nasub/supplies/:id/status", "PUT /api/v1/nasub/channels/:id/key",
		"GET /api/v1/nasub/portal/subs", "POST /api/v1/nasub/portal/subs", "PUT /api/v1/nasub/portal/subs/:id":
		return true
	default:
		return false
	}
}
