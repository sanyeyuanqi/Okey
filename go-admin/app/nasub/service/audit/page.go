package audit

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"

	adminmodels "go-admin/app/admin/models"
	"go-admin/app/nasub/models"
)

// PageQuery 是「操作日志」页的筛选条件。Start/End 是 unix 秒（0=不限）；
// Success 取 ""（全部）/"1"（成功）/"0"（失败）。动作与目标类型是精确
// 匹配（前端下拉给候选），操作人是模糊匹配。
type PageQuery struct {
	ActorName  string
	Route      string
	Method     string
	Status     string
	WritesOnly bool
	Action     string
	Target     string
	TargetID   string
	Success    string
	Start      int64
	End        int64
	PageIndex  int
	PageSize   int
	// 管理页面可在旧记录没有角色快照时单独显示账号的当前角色。
	IncludeCurrentRole bool
}

// 历史详情可能为空、无效或用 BLOB 保存。无效详情只在读取时返回 NULL，
// 避免单行内容导致整页解析失败。MySQL 和 PostgreSQL 使用原生 JSON 列。
func detailColumn(dialect string) string {
	switch dialect {
	case "sqlite":
		return "CASE WHEN json_valid(CAST(detail AS TEXT)) THEN CAST(detail AS TEXT) END"
	case "sqlserver":
		return "CASE WHEN ISJSON(detail) = 1 THEN detail END"
	default:
		return "detail"
	}
}

// detailText 只接受本文件内固定的字段名。状态码可能是 JSON 数字或字符串，
// 统一提取成文本，缺失时保留 NULL，不能从业务成功标记推断 HTTP 状态。
func detailText(dialect, key string) string {
	switch dialect {
	case "postgres":
		return "detail->>'" + key + "'"
	case "mysql":
		return "NULLIF(JSON_UNQUOTE(JSON_EXTRACT(detail, '$." + key + "')), 'null')"
	case "sqlserver":
		return "JSON_VALUE(" + detailColumn(dialect) + ", '$." + key + "')"
	default: // SQLite
		return "CAST(json_extract(" + detailColumn(dialect) + ", '$." + key + "') AS TEXT)"
	}
}

// 旧服务事件没有 HTTP 快照。只为可以按业务动作定位的入口提供参考，
// 不覆盖实录，也不推断 IP 或状态码。多个入口无法区分的动作（如渠道测试）
// 仅展示业务名称。列表和筛选共享规则，所有 SQL 片段均为固定常量。
func referenceHTTP(dialect string, method bool) string {
	var sql strings.Builder
	sql.WriteString("CASE WHEN actor_id > 0 AND NULLIF(" + detailText(dialect, "http_method") + ", '') IS NULL AND NULLIF(" + detailText(dialect, "http_route") + ", '') IS NULL THEN CASE ")
	for _, entry := range []struct{ condition, method, route string }{
		{"action = 'channel.create' AND target_type = 'channel' AND (target_id = 'token' OR " + detailText(dialect, "via") + " = 'token')", "POST", "/api/channel"},
		{"action = 'channel.create' AND target_type = 'channel' AND " + detailText(dialect, "type") + " IS NOT NULL", "POST", "/api/v1/nasub/channels"},
		{"action = 'pool.create' AND target_type = 'pool'", "POST", "/api/v1/nasub/pools"},
		{"action = 'pool.update' AND target_type = 'pool'", "PUT", "/api/v1/nasub/pools/:id"},
		{"action = 'pool.delete' AND target_type = 'pool'", "DELETE", "/api/v1/nasub/pools/:id"},
		{"action = 'model_platform.status' AND target_type = 'model_platform'", "PUT", "/api/v1/nasub/model-platforms/:id/status"},
		{"action = 'model_category.update' AND target_type = 'model_category'", "PATCH", "/api/v1/nasub/model-categories/:code"},
		{"action = 'type_models.save' AND " + detailText(dialect, "channel_type") + " IS NOT NULL", "PUT", "/api/v1/nasub/type-models/:channel_type"},
		{"action = 'user.create_supplier' AND target_type = 'user'", "POST", "/api/v1/nasub/users"},
	} {
		value := entry.route
		if method {
			value = entry.method
		}
		sql.WriteString("WHEN " + entry.condition + " THEN '" + value + "' ")
	}
	return sql.String() + "END END"
}

func filterHTTP(tx *gorm.DB, q PageQuery) *gorm.DB {
	dialect := tx.Dialector.Name()
	if route := strings.TrimSpace(q.Route); route != "" {
		// 供应商被拒时路径存在目标 ID 中。普通业务的对象 ID 不作为地址搜索。
		path := "COALESCE(NULLIF(" + detailText(dialect, "http_route") + ", ''), CASE WHEN target_type = 'route' AND target_id LIKE '/%' THEN target_id END, " + referenceHTTP(dialect, false) + ")"
		escaped := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_", "[", "![").Replace(route)
		tx = tx.Where("LOWER("+path+") LIKE LOWER(?) ESCAPE '!'", "%"+escaped+"%")
	}
	method := "UPPER(" + detailText(dialect, "http_method") + ")"
	if value := strings.TrimSpace(q.Method); value != "" {
		tx = tx.Where("COALESCE(NULLIF("+method+", ''), "+referenceHTTP(dialect, true)+") = ?", strings.ToUpper(value))
	}
	if value := strings.TrimSpace(q.Status); value != "" {
		tx = tx.Where(detailText(dialect, "http_status")+" = ?", value)
	}
	if q.WritesOnly {
		// 旧服务层写入的业务事件和后台任务没有 HTTP 字段。保留这些记录，
		// 排除明确的读请求和旧版对账单下载事件。
		tx = tx.Where("(COALESCE("+method+", '') IN ? OR ("+method+" = 'GET' AND ("+detailText(dialect, "http_route")+" = ? OR action = ?)))",
			[]string{"", "POST", "PUT", "PATCH", "DELETE"}, "/api/channel/test/:id", "token.used").
			Where("LOWER(COALESCE(action, '')) NOT IN ?", []string{"http.get", "http.head", "http.options", "http.trace", "settlement.statement"})
	}
	return tx
}

// Row 是查询侧的一行，snake_case 与模块其余读 API 一致。TargetType 的
// 字段名跟着列走（gorm 按列名映射），对外 JSON 才叫 target。
type Row struct {
	Id              int             `json:"id"`
	ActorId         int             `json:"actor_id"`
	ActorName       string          `json:"actor_name"`
	Action          string          `json:"action"`
	TargetType      string          `json:"target"`
	TargetId        string          `json:"target_id"`
	Success         bool            `json:"success"`
	Detail          json.RawMessage `json:"detail" gorm:"serializer:json"`
	CreatedAt       time.Time       `json:"created_at"`
	CurrentRole     string          `json:"current_role,omitempty"`
	RoleName        string          `json:"role_name,omitempty" gorm:"-"`
	ReferenceMethod string          `json:"reference_method,omitempty"`
	ReferenceRoute  string          `json:"reference_route,omitempty"`
}

// Page 分页查审计表：时间倒序（最新在前），筛选条件全为可选项。审计表
// 完成请求后不再修改，读侧不加锁。
func Page(orm *gorm.DB, q PageQuery) ([]Row, int64, error) {
	if orm == nil {
		return nil, 0, errors.New("audit: orm is nil")
	}
	tx := filterHTTP(orm.Model(&models.AuditLog{}), q)
	if q.ActorName != "" {
		tx = tx.Where("actor_name LIKE ?", "%"+q.ActorName+"%")
	}
	if q.Action != "" {
		tx = tx.Where("action = ?", q.Action)
	}
	if q.Target != "" {
		tx = tx.Where("target_type = ?", q.Target)
	}
	if q.TargetID != "" {
		tx = tx.Where("target_id = ?", q.TargetID)
	}
	switch q.Success {
	case "1":
		tx = tx.Where("success = ?", true)
	case "0":
		tx = tx.Where("success = ?", false)
	}
	if q.Start > 0 {
		tx = tx.Where("created_at >= ?", time.Unix(q.Start, 0))
	}
	if q.End > 0 {
		tx = tx.Where("created_at < ?", time.Unix(q.End, 0).Add(time.Second))
	}

	var count int64
	if err := tx.Count(&count).Error; err != nil {
		return nil, 0, err
	}
	q.normalizePage()
	rows := make([]Row, 0)
	dialect := orm.Dialector.Name()
	columns := "id, actor_id, actor_name, action, target_type, target_id, success, " + detailColumn(dialect) + " AS detail, created_at, " +
		referenceHTTP(dialect, true) + " AS reference_method, " + referenceHTTP(dialect, false) + " AS reference_route"
	err := tx.Select(columns).
		Order("created_at DESC, id DESC").
		Offset((q.PageIndex - 1) * q.PageSize).Limit(q.PageSize).
		Scan(&rows).Error
	if err != nil {
		return nil, 0, err
	}
	if q.IncludeCurrentRole {
		return rows, count, prepareActorRoles(orm, rows)
	}
	for i := range rows {
		rows[i].Detail = redactDetail(rows[i].Detail)
	}
	return rows, count, nil
}

// Preserve the role at the time of the operation. Look up today's assignment
// only for accounts without a usable snapshot and flag it separately.
func prepareActorRoles(db *gorm.DB, rows []Row) error {
	missing := make(map[int][]*Row)
	custom := make(map[string][]*Row)
	for i := range rows {
		row := &rows[i]
		fields := redactedFields(row.Detail)
		key, _ := fields["role"].(string)
		// These older fields described the API client or the new subaccount,
		// not the actor. Relabel them in the response only.
		if key == "supplier" {
			fields["legacy_role"] = key
			delete(fields, "role")
			key = ""
		} else if row.Action == "user.admin_create_sub_account" && key == models.RoleKeyPortalSub && fields["http_method"] == nil {
			fields["target_role"] = key
			delete(fields, "role")
			key = ""
		}
		row.Detail, _ = json.Marshal(fields)
		if key == "" && row.ActorId > 0 {
			missing[row.ActorId] = append(missing[row.ActorId], row)
		} else if adminmodels.IsCustomAccountRole(key) {
			custom[key] = append(custom[key], row)
		}
	}
	if len(missing) > 0 {
		var accounts []struct {
			UserID            int
			Username, RoleKey string
		}
		if err := db.Table("sys_user u").Select("u.user_id, u.username, r.role_key").
			Joins("JOIN sys_role r ON r.role_id = u.role_id AND r.deleted_at = 0").
			Where("u.deleted_at = 0 AND u.user_id IN ?", slices.Collect(maps.Keys(missing))).
			Scan(&accounts).Error; err != nil {
			return err
		}
		for _, account := range accounts {
			for _, row := range missing[account.UserID] {
				if row.ActorName == account.Username {
					row.CurrentRole = account.RoleKey
					if adminmodels.IsCustomAccountRole(account.RoleKey) {
						custom[account.RoleKey] = append(custom[account.RoleKey], row)
					}
				}
			}
		}
	}
	// Only fetch the names of custom identifiers on this page. Built-ins
	// are translated by the same catalogue as the account menu.
	if len(custom) > 0 {
		var roles []struct{ RoleKey, RoleName string }
		if err := db.Table("sys_role").Select("role_key, role_name").
			Where("deleted_at = 0 AND role_key IN ?", slices.Collect(maps.Keys(custom))).Scan(&roles).Error; err != nil {
			return err
		}
		for _, role := range roles {
			for _, row := range custom[role.RoleKey] {
				row.RoleName = role.RoleName
			}
		}
	}
	return nil
}

func (q *PageQuery) normalizePage() {
	if q.PageIndex <= 0 {
		q.PageIndex = 1
	}
	if q.PageSize <= 0 || q.PageSize > 200 {
		q.PageSize = 20
	}
}

// PageQueryFromForm 从 gin query 串构造 PageQuery，返回实际使用的页码和每页条数。
func PageQueryFromForm(get func(string) string) PageQuery {
	q := PageQuery{
		ActorName:  get("actor_name"),
		Route:      get("route"),
		Method:     get("method"),
		Status:     get("status"),
		WritesOnly: get("writes_only") == "1",
		Action:     get("action"),
		Target:     get("target"),
		TargetID:   get("target_id"),
		Success:    get("success"),
	}
	q.Start, _ = strconv.ParseInt(get("start"), 10, 64)
	q.End, _ = strconv.ParseInt(get("end"), 10, 64)
	q.PageIndex, _ = strconv.Atoi(get("pageIndex"))
	q.PageSize, _ = strconv.Atoi(get("pageSize"))
	q.normalizePage()
	return q
}
