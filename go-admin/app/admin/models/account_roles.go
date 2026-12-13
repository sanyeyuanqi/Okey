package models

import "strings"

// CustomAccountRolePrefix belongs to backend staff roles, never supplier roles.
// Creation owns the key; clients may only choose the display name.
const CustomAccountRolePrefix = "nasub_custom_"

func IsCustomAccountRole(key string) bool {
	return strings.HasPrefix(key, CustomAccountRolePrefix) && len(key) > len(CustomAccountRolePrefix)
}

// AccountRoleName is the fixed account catalogue shared by the account and
// permission screens. Role keys remain stable because tokens and Casbin use them.
func AccountRoleName(key string) (string, bool) {
	switch key {
	case "admin":
		return "超级管理员", true
	case "ops":
		return "运营管理员", true
	case "nasub_portal":
		return "供应商", true
	case "nasub_portal_sub":
		return "子账户", true
	default:
		return "", false
	}
}

func IsAdministratorRole(key string) bool {
	return key == "admin" || key == "ops" || IsCustomAccountRole(key)
}
