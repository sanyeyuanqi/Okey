// Package connection opens the new-api pools stored in the database. Nothing
// it returns or logs comes from an underlying error: those quote URLs and
// new-api's answers, so errors are sorted into fixed texts.
//
// Sync-only, cut down from new-api-sub internal/connection (design doc D6/D9):
// a pool has no database connection — the management API client is all there
// is, and a saved pool takes effect by
// Reload swapping the set in place, not by restarting the process.
package connection

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"gorm.io/gorm"

	"go-admin/app/nasub/models"
	"go-admin/app/nasub/service/intake"
	"go-admin/app/nasub/service/newapi"
	"go-admin/app/nasub/service/secret"
)

// openTimeout bounds the connection attempt during startup or reload.
const openTimeout = 20 * time.Second

// The sealed columns of a pool. Each ciphertext is bound to pool:<id>:<column>,
// so that it cannot stand in for another column or another pool's.
const (
	colPAT          = "pat"
	AuthLogin       = "login"
	AuthBearer      = "bearer"
	AuthLegacyToken = "legacy_token"
)

func field(id int64, column string) string {
	return "pool:" + strconv.FormatInt(id, 10) + ":" + column
}

// Error is a failure fit for the client; anything else is the database or the
// transport, answered with a fixed text.
type Error struct {
	Status int
	Msg    string
}

func (e *Error) Error() string { return e.Msg }

func errf(status int, format string, args ...any) error {
	return &Error{Status: status, Msg: fmt.Sprintf(format, args...)}
}

// ErrUnavailable means no pool is stored; its text is safe to show.
var ErrUnavailable = errors.New("new-api 连接不可用")

func unavailable(reason string) error { return fmt.Errorf("%w：%s", ErrUnavailable, reason) }

// reasonDecrypt is the fixed text of a pool that cannot be used for what is stored.
const reasonDecrypt = "配置无法解密，主密钥可能已更换，请重新填写全部连接信息"

// ConnConfig is what a pool connects with: the management API's address and
// secret, and the dialect it speaks (always its built-in preset). For new-api
// pools the secret is a PAT; a login-flow dialect stores {"username","password"}
// JSON there, sealed the same way.
type ConnConfig struct {
	BaseURL    string
	PAT        string
	Dialect    string
	AuthMode   string
	NewAPIUser int
	// LoginMode marks the PAT field as 登录凭据（用户名:密码）而非 nap_ PAT：
	// 该站点的渠道受远端平台管控（禁用/删除需联系平台）。
	LoginMode bool
}

// NormalizeBaseURL is the form addresses are stored and compared in.
func NormalizeBaseURL(s string) string { return strings.TrimRight(strings.TrimSpace(s), "/") }

// Validate never quotes a value: its messages reach the settings page and the log.
// 它只校验地址；凭据形态由 validateSecret 在"本次确实提交了新凭据"时校验——
// 存量凭据（如历史遗留的 nap_ PAT 直连站点）的形态问题不该锁死改名等其它编辑。
func (c ConnConfig) Validate() error {
	var errs []error
	u, err := url.Parse(c.BaseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		errs = append(errs, errors.New("地址须为 http(s) 完整地址，且不含用户信息"))
	}
	return errors.Join(errs...)
}

// Older clients submit only PAT, which means username:password for a replacement.
// A blank credential keeps the stored credential only within its existing mode.
func (c *ConnConfig) applyCredential(in Input, exists bool) error {
	// A pre-existing site without credentials can still be renamed or disabled.
	if exists && c.PAT == "" && in.PAT == "" && in.AuthMode == "" && in.NewAPIUser == nil {
		return nil
	}
	mode := in.AuthMode
	if mode == "" {
		mode = c.AuthMode
		if mode == "" || in.PAT != "" {
			mode = AuthLogin
		}
	}
	if in.PAT == "" && (c.PAT == "" || mode != c.AuthMode) {
		return errf(http.StatusBadRequest, "请为所选认证方式填写凭据")
	}
	if mode != AuthBearer && in.NewAPIUser != nil {
		return errf(http.StatusBadRequest, "New-Api-User 仅适用于 Bearer Token 认证")
	}
	switch mode {
	case AuthBearer:
		if in.NewAPIUser != nil {
			c.NewAPIUser = *in.NewAPIUser
		} else if c.AuthMode != AuthBearer {
			c.NewAPIUser = 1
		}
		if c.NewAPIUser < 1 {
			return errf(http.StatusBadRequest, "New-Api-User 必须是正整数")
		}
		if strings.IndexFunc(in.PAT, func(r rune) bool { return r < '!' || r > '~' }) >= 0 {
			return errf(http.StatusBadRequest, "请只填写访问令牌，不含空格或换行")
		}
	case AuthLogin:
		if in.PAT != "" {
			user, pass, ok := strings.Cut(in.PAT, ":")
			if !ok || strings.TrimSpace(user) == "" || strings.TrimSpace(pass) == "" || strings.Contains(pass, ":") {
				return errf(http.StatusBadRequest, "凭据须为 登录用户名:密码（new-api 管理员账号）")
			}
		}
		c.NewAPIUser = 0
	case AuthLegacyToken:
		if c.AuthMode != AuthLegacyToken || in.PAT != "" {
			return errf(http.StatusBadRequest, "更换旧令牌时请选择新的认证方式")
		}
	default:
		return errf(http.StatusBadRequest, "未知认证方式")
	}
	c.AuthMode, c.LoginMode = mode, mode == AuthLogin
	if in.PAT != "" {
		c.PAT = in.PAT
	}
	return nil
}

// DialectName is the pool's dialect: the stored one, or new-api when empty
// (every pool saved before dialects existed speaks new-api).
func (c ConnConfig) DialectName() string {
	d := strings.ToLower(strings.TrimSpace(c.Dialect))
	if d == "" {
		return "newapi"
	}
	return d
}

// Pool is one pool as the process uses it. Reason is a fixed text saying
// why it cannot be used, and then only the fields up to QuotaPerUnit (as last
// stored, 0 if never read) are set.
type Pool struct {
	ID              int64
	Name            string
	AcceptNew       bool
	QuotaPerUnit    float64
	ServiceIdentity string // 本系统在该站点的服务身份（用户名）：审计归因「我方 vs 带外」的锚
	Reason          string
	API             newapi.PoolAPI
}

// slot holds a pool as it is now: Retry replaces an unavailable one in place.
type slot struct {
	id, version int64 // of the row Load read
	p           atomic.Pointer[Pool]
}

// Pools is every stored pool, by id. Take List once per request: a pool can
// come back between two calls.
type Pools struct {
	slots []*slot
}

// Fixed answers a Pools of exactly the given pools, in order, the first the
// home. Load builds its set from the stored rows; this one builds it from a
// list the caller already has (the worker's tests around a fake API; any
// future embedding use).
func Fixed(ps ...*Pool) *Pools {
	out := &Pools{slots: make([]*slot, len(ps))}
	for i, p := range ps {
		s := &slot{id: p.ID}
		s.p.Store(p)
		out.slots[i] = s
	}
	return out
}

func (p *Pools) List() []*Pool {
	out := make([]*Pool, len(p.slots))
	for i, s := range p.slots {
		out[i] = s.p.Load()
	}
	return out
}

// Get is nil for an id that is not a pool.
func (p *Pools) Get(id int64) *Pool {
	for _, s := range p.slots {
		if s.id == id {
			return s.p.Load()
		}
	}
	return nil
}

// Home is the pool with the smallest id, whose quota unit the pages show.
func (p *Pools) Home() *Pool {
	if len(p.slots) == 0 {
		return nil
	}
	return p.slots[0].p.Load()
}

// RefreshQuotaPerUnit swaps in a copy of pool id carrying qpu: the site pass
// has read a new unit off a healthy site, and the settlement pages price with
// the in-memory unit — waiting for the next reload would keep billing through
// the stale one. Nothing happens when the pool is missing or already at qpu.
func (p *Pools) RefreshQuotaPerUnit(id int64, qpu float64) {
	for _, s := range p.slots {
		if s.id != id {
			continue
		}
		cur := s.p.Load()
		if cur == nil || cur.QuotaPerUnit == qpu {
			return
		}
		next := *cur
		next.QuotaPerUnit = qpu
		s.p.Store(&next)
		return
	}
}

// openPool opens row; how new-api's side fails is the pool's Reason. What it
// writes back to the app database (the quota unit, the service identity) is
// a cache for the pages and the next open: a failed write is logged and the
// pool opens all the same — the unit in memory is the one the site just
// answered. Failing the open on it used to cost the whole set (Load) for one
// unwritable row, and nothing reopened a set that never came up.
func openPool(ctx context.Context, orm *gorm.DB, box *secret.Box, row models.Pool) *Pool {
	p := &Pool{ID: int64(row.Id), Name: row.Name, AcceptNew: row.AcceptNew, QuotaPerUnit: row.QuotaPerUnit,
		ServiceIdentity: row.ServiceIdentity}
	c, err := Decrypt(box, row)
	if err != nil {
		p.Reason = reasonDecrypt
		return p
	}
	ctx, cancel := context.WithTimeout(ctx, openTimeout)
	defer cancel()
	api, err := buildPoolAPI(c.BaseURL, c.PAT, c)
	if err != nil {
		p.Reason = reason(err)
		return p
	}
	// 登录模式的站点:连接器的登录会话持久化到站点行(login_session 列,
	// 与凭据同一把 NewAPI 子密钥密封)——进程重启/重建容器后经刷新链接续
	// 同一会话,不再每个重启都产生一个永久登录会话(站点并发会话数有上限,
	// 会话 30 天才过期,累积即锁死)。
	if client, ok := api.(*newapi.Client); ok && c.LoginMode {
		client.SetSessionStore(poolSessionStore(orm, box, int64(row.Id), int(row.Version)))
	}
	if err := api.Ping(ctx); err != nil {
		p.Reason = reason(err)
		return p
	}
	qpu, err := api.Status(ctx)
	if err != nil {
		p.Reason = reason(err)
		return p
	}
	p.QuotaPerUnit = qpu
	p.API = api
	if werr := orm.Model(&models.Pool{}).Where("id = ? AND version = ?", row.Id, row.Version).Update("quota_per_unit", qpu).Error; werr != nil {
		log.Printf("new-api pool %d: the site's quota unit could not be stored", row.Id)
	}
	// 服务身份锚（失联归因）：站点审计行的操作者与它相等 = 我方推送的回声，
	// 不等 = 站点带外改动。登录模式自带登录名；PAT 模式经 /api/user/self
	// 现读一次并回写站点行，之后的开池不再请求。发现失败不挡开池——归因
	// 降级为「来源不明」。换登录账号/换地址时 Save 把这一列连同登录会话
	// 清掉（Merged.Reconnect），这里按新身份重新发现。
	if client, ok := api.(*newapi.Client); ok {
		identity := p.ServiceIdentity
		if identity == "" {
			identity = client.IdentityHint()
		}
		if identity == "" {
			wctx, wcancel := context.WithTimeout(context.Background(), openTimeout)
			who, werr := client.WhoAmI(wctx)
			wcancel()
			if werr == nil && who != "" {
				identity = who
			}
		}
		p.ServiceIdentity = identity
		if identity != "" && identity != row.ServiceIdentity {
			_ = orm.Model(&models.Pool{}).Where("id = ? AND version = ?", row.Id, row.Version).
				Update("service_identity", identity).Error
		}
	}
	return p
}

// poolSessionStore is the site row's login-session persistence: the blob is
// the client's session JSON (access token + rotating refresh cookie), sealed
// at rest under "pool:<id>:login_session". Contexts are detached — the
// session outlives whichever open/reload call created it. Writes are fenced
// by the row's version: a save under the pool (Save bumps the version —
// another account, another address) clears the column, and a client still
// open on the earlier row must not write its session back over it.
func poolSessionStore(orm *gorm.DB, box *secret.Box, id int64, version int) newapi.SessionStore {
	field := fmt.Sprintf("pool:%d:login_session", id)
	return newapi.SessionStore{
		Load: func() (string, bool) {
			// 单列取值必须落到结构体上（gorm 对裸 []byte 的 Scan 静默返回
			// 空——这里曾因此每次启动都读不到会话，回落完整登录）。
			var row struct{ LoginSession []byte }
			if err := orm.WithContext(context.Background()).Model(&models.Pool{}).
				Where("id = ? AND version = ?", id, version).Take(&row).Error; err != nil || len(row.LoginSession) == 0 {
				return "", false
			}
			plain, err := box.NewAPI.Open(field, row.LoginSession)
			if err != nil {
				return "", false
			}
			return string(plain), true
		},
		Save: func(s string) error {
			sealed := box.NewAPI.Seal(field, []byte(s))
			db := orm.WithContext(context.Background()).Model(&models.Pool{}).
				Where("id = ? AND version = ?", id, version).Update("login_session", sealed)
			if db.Error != nil {
				return db.Error
			}
			if db.RowsAffected == 0 {
				return fmt.Errorf("pool %d was re-saved under this session (row version %d)", id, version)
			}
			return nil
		},
	}
}

// Load opens every stored pool at once: one that fails only has its Reason.
// Without pools it is ErrUnavailable; any other error is the app database
// (the stored rows could not be read — nothing is there to open). The set it
// returns is what Reload swaps out, whole.
func Load(ctx context.Context, orm *gorm.DB, box *secret.Box) (*Pools, error) {
	if orm == nil {
		// GetDbByTenant hands back nil until the database is wired — an
		// ordering a router-mounted module cannot refuse. Degrade to the
		// empty set the same way a failed open does, instead of panicking
		// on the first chain call below.
		return nil, errors.New("app database not configured")
	}
	var rows []models.Pool
	if err := orm.Order("id").Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, unavailable("尚未配置")
	}
	pools := &Pools{slots: make([]*slot, len(rows))}
	var wg sync.WaitGroup
	for i, row := range rows {
		s := &slot{id: int64(row.Id), version: int64(row.Version)}
		pools.slots[i] = s
		wg.Go(func() {
			s.p.Store(openPool(ctx, orm, box, row))
		})
	}
	wg.Wait()
	return pools, nil
}

// Decrypt opens a stored row.
func Decrypt(box *secret.Box, row models.Pool) (ConnConfig, error) {
	c := ConnConfig{BaseURL: row.BaseUrl, Dialect: row.Dialect, AuthMode: row.AuthMode, NewAPIUser: row.NewAPIUser}
	for _, f := range []struct {
		column string
		sealed []byte
		dst    *string
	}{{colPAT, row.Pat, &c.PAT}} {
		if len(f.sealed) == 0 {
			continue
		}
		plain, err := box.NewAPI.Open(field(int64(row.Id), f.column), f.sealed)
		if err != nil {
			return ConnConfig{}, err
		}
		*f.dst = string(plain)
	}
	// Only old rows lack a mode. Keep their original client behavior until credentials are replaced.
	if c.AuthMode == "" && c.PAT != "" {
		user, pass, found := strings.Cut(c.PAT, ":")
		if found && user != "" && pass != "" {
			c.AuthMode = AuthLogin
		} else {
			c.AuthMode = AuthLegacyToken
		}
	}
	c.LoginMode = c.AuthMode == AuthLogin
	return c, nil
}

// seal is the sealed column of c for pool id; the other columns are the caller's.
func seal(box *secret.Box, id int, c ConnConfig) (pat []byte) {
	if c.PAT != "" {
		pat = box.NewAPI.Seal(field(int64(id), colPAT), []byte(c.PAT))
	}
	return pat
}

// Input is what the pool form sends. An empty value keeps the stored one, and
// so does a nil AcceptNew. Dialect empty keeps the stored dialect (new pools
// without one speak new-api).
type Input struct {
	IntakeRevision       *int                     `json:"intake_revision"`
	CategoryRules        models.PoolCategoryRules `json:"category_rules"`
	Name                 string                   `json:"name"`
	AuthMode             string                   `json:"auth_mode"`
	NewAPIUser           *int                     `json:"new_api_user"`
	AcceptedCategories   json.RawMessage          `json:"accepted_categories"`
	PushPriority         json.RawMessage          `json:"push_priority"`
	PushWeight           json.RawMessage          `json:"push_weight"`
	AcceptNew            *bool                    `json:"accept_new"`
	BaseURL              string                   `json:"base_url"`
	PAT                  string                   `json:"pat"` // 登录凭据：用户名:密码（登录换 dashboard JWT，自动续期）
	Dialect              string                   `json:"dialect"`
	ConfirmAddressChange bool                     `json:"confirm_address_change"`
}

// Merged is an Input applied to a stored pool, or to none for a new one.
type Merged struct {
	ID                 int64 // 0 for a new pool
	Name               string
	AcceptNew          bool
	AcceptedCategories []string
	PushPriority       *int
	PushWeight         *int
	IntakeRevision     int
	CategoryRules      models.PoolCategoryRules
	previousRules      *models.PoolPushRuleSnapshot
	ConfigureIntake    bool
	ActorName          string
	Config             ConnConfig
	Version            int      // of the row it was merged onto
	Fields             []string // names of what changes
	// Reconnect says the pool now reaches the site as someone or something
	// else — another address, another dialect, or a credential that logs in
	// as another user. What the row remembers of the old sessions goes with
	// it: Save clears the stored login session and the service identity.
	Reconnect bool
}

// A category or per-channel rule does not change the upstream connection.
func (m Merged) NeedsReload() bool {
	return slices.ContainsFunc(m.Fields, func(field string) bool {
		switch field {
		case "accepted_categories", "push_priority", "push_weight", "category_rules":
			return false
		default:
			return true
		}
	})
}

// Merge applies in to pool id, or to a new pool for id 0. Moving the address
// needs the PAT again and an explicit confirmation: the stored PAT must never go
// to a new address, and channel ids mean nothing on another new-api. A row that
// cannot be decrypted has nothing to keep, so everything it held must be sent
// again. Two pools on one new-api would count its logs twice. Every error is
// fit for the client.
func Merge(orm *gorm.DB, box *secret.Box, id int64, in Input) (Merged, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.PAT = strings.TrimSpace(in.PAT)
	var rows []models.Pool
	if err := orm.Order("id").Find(&rows).Error; err != nil {
		return Merged{}, err
	}
	row := models.Pool{AcceptNew: true}
	exists := id != 0
	if exists {
		i := slices.IndexFunc(rows, func(r models.Pool) bool { return int64(r.Id) == id })
		if i < 0 {
			return Merged{}, errf(http.StatusNotFound, "站点不存在")
		}
		row = rows[i]
		if in.IntakeRevision != nil && *in.IntakeRevision != row.IntakeRevision {
			return Merged{}, ErrConflict
		}
	}
	old, err := Decrypt(box, row)
	if exists && err != nil {
		old = ConnConfig{BaseURL: row.BaseUrl, Dialect: row.Dialect, AuthMode: row.AuthMode, NewAPIUser: row.NewAPIUser}
		if in.PAT == "" {
			return Merged{}, errf(http.StatusBadRequest, "已保存的配置无法解密，请重新填写全部连接信息")
		}
	}
	next := old
	if v := NormalizeBaseURL(in.BaseURL); v != "" {
		next.BaseURL = v
	}
	if exists && next.BaseURL != old.BaseURL {
		if in.PAT == "" {
			return Merged{}, errf(http.StatusBadRequest, "修改地址时必须同时填写新的认证凭据")
		}
		if !in.ConfirmAddressChange {
			return Merged{}, errf(http.StatusBadRequest, "修改地址须确认：换到另一个 new-api 后已有渠道会对不上")
		}
	}
	// the dialect: empty keeps the stored one (new pools speak new-api);
	// 先应用方言，凭据形态按（可能是新提交的）方言校验
	if in.Dialect != "" {
		next.Dialect = strings.ToLower(strings.TrimSpace(in.Dialect))
	}
	if err := next.applyCredential(in, exists); err != nil {
		return Merged{}, err
	}
	m := Merged{ID: id, Version: row.Version, IntakeRevision: row.IntakeRevision, Config: next}
	if exists {
		previous := row.PushRuleSnapshot()
		m.previousRules = &previous
	}
	if err := mergeCategoryRules(&m, row, in); err != nil {
		return Merged{}, err
	}
	if err := mergePushRanks(&m, row, in); err != nil {
		return Merged{}, err
	}
	if in.Name != "" {
		m.Name = in.Name
	} else {
		m.Name = row.Name
	}
	m.AcceptedCategories = row.AcceptedCategories
	if in.AcceptedCategories != nil {
		var codes []string
		if err := json.Unmarshal(in.AcceptedCategories, &codes); err != nil {
			return Merged{}, errf(http.StatusBadRequest, "接收分类须为分类代码数组或 null")
		}
		for i, code := range codes {
			codes[i] = models.CanonicalModelCategoryCode(strings.TrimSpace(code))
			if !models.IsConfigurableModelCategory(codes[i]) {
				return Merged{}, errf(http.StatusBadRequest, "未知接收分类 %q", code)
			}
		}
		slices.Sort(codes)
		m.AcceptedCategories = slices.Compact(codes)
		m.ConfigureIntake = true
		if !row.IntakeConfigured || (row.AcceptedCategories == nil) != (codes == nil) || !slices.Equal(row.AcceptedCategories, m.AcceptedCategories) {
			m.Fields = append(m.Fields, "accepted_categories")
		}
	}
	m.AcceptNew = row.AcceptNew
	if err := next.Validate(); err != nil {
		return Merged{}, errf(http.StatusBadRequest, "%s", strings.ReplaceAll(err.Error(), "\n", "；"))
	}
	// the dialect must be known: a pool saved with a broken dialect would
	// fail forever after (fail fast, §12)
	if next.DialectName() != "newapi" {
		return Merged{}, errf(http.StatusBadRequest, "未知站点类型 %q（支持：NewAPI）", next.DialectName())
	}
	if in.AcceptNew != nil {
		m.AcceptNew = *in.AcceptNew
	}
	if n := utf8.RuneCountInString(m.Name); n < 1 || n > 40 || strings.ContainsFunc(m.Name, unicode.IsControl) {
		return Merged{}, errf(http.StatusBadRequest, "站点名称须为 1–40 个字符且不含控制字符")
	}
	for _, r := range rows {
		switch {
		case int64(r.Id) == id:
		case r.Name == m.Name:
			return Merged{}, errf(http.StatusBadRequest, "站点名称已被使用")
		case strings.EqualFold(r.BaseUrl, next.BaseURL):
			return Merged{}, errf(http.StatusBadRequest, "该 new-api 已配置为站点「%s」，同一个 new-api 不能配置两次", r.Name)
		}
	}
	for _, f := range []struct {
		name     string
		was, now string
	}{{"name", row.Name, m.Name}, {"accept_new", strconv.FormatBool(row.AcceptNew), strconv.FormatBool(m.AcceptNew)},
		{"base_url", old.BaseURL, next.BaseURL}, {"pat", old.PAT, next.PAT},
		{"auth_mode", old.AuthMode, next.AuthMode}, {"new_api_user", strconv.Itoa(old.NewAPIUser), strconv.Itoa(next.NewAPIUser)},
		{"dialect", old.DialectName(), next.DialectName()}} {
		if f.was != f.now {
			m.Fields = append(m.Fields, f.name)
		}
	}
	// 换登录身份/地址/方言：站点行里持久化的登录会话与服务身份是旧身份留
	// 下的，留着就是下一次开池时拿旧账号的会话继续用、拿旧用户名做「我方」
	// 归因。同一账号只改密码不算换：会话仍属于这个用户，而重新登录会在站
	// 点上多占一个并发会话名额（见 openPool）。
	m.Reconnect = next.BaseURL != old.BaseURL || next.DialectName() != old.DialectName() ||
		next.AuthMode != old.AuthMode || next.NewAPIUser != old.NewAPIUser ||
		next.PAT != old.PAT && (!next.LoginMode || !sameLogin(old.PAT, next.PAT))
	return m, nil
}

// sameLogin reports whether two credentials log in as the same user: only two
// login credentials (user:password) naming a non-empty user can — a retired
// nap_ PAT says nothing about who it is, so a change to or from one is never
// the same login.
func sameLogin(a, b string) bool {
	who := loginName(b)
	return who != "" && who == loginName(a)
}

// loginName is the user a login credential names ("" for anything else).
func loginName(pat string) string {
	user, _, ok := strings.Cut(pat, ":")
	if !ok {
		return ""
	}
	return strings.TrimSpace(user)
}

// ErrConflict: the pool changed meanwhile, or another took its name or
// address.
var ErrConflict = errors.New("保存冲突，站点已被他人修改，请刷新后重试")

// Save stores m, a new pool for ID 0, and returns its id. The caller Reloads.
// A new row is created before its secrets are sealed: the ciphertext is bound
// to pool:<id>:<column>, and the id only exists once the row does.
func Save(ctx context.Context, orm *gorm.DB, box *secret.Box, m Merged, by int) (int64, error) {
	var id int64
	err := orm.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var intakeUpdatedAt *time.Time
		if slices.ContainsFunc(m.Fields, func(f string) bool {
			return f == "accepted_categories" || f == "accept_new" || f == "category_rules" || f == "push_priority" || f == "push_weight"
		}) {
			now := time.Now().UTC()
			intakeUpdatedAt = &now
		}
		var err error
		if m.ID == 0 {
			row := models.Pool{Name: m.Name, BaseUrl: m.Config.BaseURL, AcceptNew: m.AcceptNew, UpdatedBy: by,
				PushPriority: m.PushPriority, PushWeight: m.PushWeight, CategoryRules: m.CategoryRules,
				Dialect: m.Config.DialectName(), AuthMode: m.Config.AuthMode, NewAPIUser: m.Config.NewAPIUser,
				AcceptedCategories: m.AcceptedCategories, IntakeConfigured: m.ConfigureIntake, IntakeUpdatedAt: intakeUpdatedAt}
			if intakeUpdatedAt != nil {
				row.IntakeUpdatedBy, row.IntakeRevision = m.ActorName, 1
			}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
			pat := seal(box, row.Id, m.Config)
			id = int64(row.Id)
			err = tx.Model(&models.Pool{}).Where("id = ?", row.Id).
				Updates(map[string]any{"pat": pat}).Error
		} else {
			id = m.ID
			err = updatePool(tx, box, m, by, intakeUpdatedAt)
		}
		if err != nil {
			return err
		}
		if m.ConfigureIntake && slices.Contains(m.Fields, "accepted_categories") {
			if err := intake.EnsureTargets(tx, id); err != nil {
				return err
			}
		}
		if intakeUpdatedAt == nil {
			return nil
		}
		configured := m.ConfigureIntake || m.previousRules != nil && m.previousRules.IntakeConfigured
		return tx.Create(&models.PoolPushRuleHistory{
			PoolID: int(id), Revision: m.IntakeRevision + 1, ChangedAt: *intakeUpdatedAt, ChangedBy: m.ActorName,
			Before: m.previousRules, After: models.PoolPushRuleSnapshot{
				AcceptNew: m.AcceptNew, IntakeConfigured: configured, AcceptedCategories: m.AcceptedCategories,
				PushPriority: m.PushPriority, PushWeight: m.PushWeight, CategoryRules: m.CategoryRules.OrEmpty(),
			},
		}).Error
	})
	if err != nil {
		return 0, err
	}
	return id, nil
}

func updatePool(tx *gorm.DB, box *secret.Box, m Merged, by int, intakeUpdatedAt *time.Time) error {
	query := tx.Model(&models.Pool{}).Where("id = ? AND version = ? AND intake_revision = ?", m.ID, m.Version, m.IntakeRevision)
	if len(m.Fields) == 0 {
		var count int64
		if err := query.Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			return ErrConflict
		}
		return nil
	}
	upd := map[string]any{"name": m.Name, "base_url": m.Config.BaseURL,
		"push_priority": m.PushPriority, "push_weight": m.PushWeight,
		"accept_new": m.AcceptNew, "updated_by": by,
		"dialect": m.Config.DialectName(), "auth_mode": m.Config.AuthMode, "new_api_user": m.Config.NewAPIUser}
	if m.NeedsReload() {
		upd["version"] = m.Version + 1
	}
	if intakeUpdatedAt != nil {
		upd["intake_revision"] = m.IntakeRevision + 1
		upd["intake_updated_at"], upd["intake_updated_by"] = intakeUpdatedAt, m.ActorName
	}
	if m.ConfigureIntake {
		upd["intake_configured"] = true
		upd["accepted_categories"] = nil
		if m.AcceptedCategories != nil {
			raw, err := json.Marshal(m.AcceptedCategories)
			if err != nil {
				return err
			}
			upd["accepted_categories"] = string(raw)
		}
	}
	if slices.Contains(m.Fields, "category_rules") {
		raw, err := json.Marshal(m.CategoryRules)
		if err != nil {
			return err
		}
		upd["category_rules"] = string(raw)
	}
	if slices.Contains(m.Fields, "pat") {
		upd["pat"] = seal(box, int(m.ID), m.Config)
	}
	if m.Reconnect {
		// 旧身份的登录会话与服务身份随旧身份作废：下一次开池按新凭据重
		// 新登录、重新确认身份（openPool）。
		upd["login_session"], upd["service_identity"] = nil, ""
	}
	db := query.Updates(upd)
	if db.Error != nil {
		return db.Error
	}
	if db.RowsAffected == 0 {
		return ErrConflict
	}
	return nil
}

// reason turns an error of the connection into a fixed text. It must not grow a
// %v or a %w: see the package comment.
func reason(err error) string {
	var rejected *newapi.Rejected
	var op *net.OpError
	switch {
	case errors.As(err, &rejected):
		if rejected.Status == http.StatusUnauthorized || rejected.Status == http.StatusForbidden {
			return "New API 拒绝了请求，请检查认证凭据和权限"
		}
		return "new-api 拒绝了请求"
	case errors.Is(err, context.DeadlineExceeded):
		return "连接超时"
	case errors.As(err, &op):
		if op.Timeout() {
			return "连接超时"
		}
		return "无法连接到服务器"
	}
	return "连接失败"
}

// RetryOnce opens again each pool that is unavailable, and puts it in place
// once it opens. Only the row Load read: a changed one belongs to the next
// Reload. A pool still down takes the reason of this attempt — the pages
// show why it cannot be used now, not why it could not an hour ago. The
// worker owns this schedule.
func (p *Pools) RetryOnce(ctx context.Context, orm *gorm.DB, box *secret.Box) {
	for _, s := range p.slots {
		if s.p.Load().Reason == "" {
			continue
		}
		var row models.Pool
		if err := orm.WithContext(ctx).First(&row, "id = ?", s.id).Error; err != nil || int64(row.Version) != s.version {
			continue
		}
		if ctx.Err() != nil {
			return // stopping: a cancelled probe says nothing about the site
		}
		next := openPool(ctx, orm, box, row)
		if next.Reason == "" {
			log.Printf("new-api pool %d is back", s.id)
		}
		s.p.Store(next)
	}
}

// LoginModePoolIDs answers which newapi pools use 登录凭据（用户名:密码）
// rather than a nap_ PAT — the channels service marks such pools' channels
// as platform-managed (禁用/删除需联系远端平台).
func LoginModePoolIDs(ctx context.Context, orm *gorm.DB, box *secret.Box) map[int64]bool {
	if box == nil {
		return map[int64]bool{}
	}
	var rows []models.Pool
	if err := orm.WithContext(ctx).Where("dialect = '' OR dialect = 'newapi'").Find(&rows).Error; err != nil {
		return map[int64]bool{}
	}
	out := map[int64]bool{}
	for _, r := range rows {
		if r.AuthMode == AuthLogin {
			out[int64(r.Id)] = true
		} else if r.AuthMode == "" {
			if cfg, err := Decrypt(box, r); err == nil && cfg.LoginMode {
				out[int64(r.Id)] = true
			}
		}
	}
	return out
}
