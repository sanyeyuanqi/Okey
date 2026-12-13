package service

import (
	"errors"
	"go-admin/app/admin/models"
	"go-admin/app/admin/service/dto"
	"strings"
	"unicode/utf16"

	log "github.com/go-admin-team/go-admin-core/v2/logger"
	"github.com/go-admin-team/go-admin-core/v2/sdk/service"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-admin/common/actions"
	cDto "go-admin/common/dto"
)

type SysUser struct {
	service.Service
}

// GetPage 获取SysUser列表
func (e *SysUser) GetPage(c *dto.SysUserGetPageReq, p *actions.DataPermission, list *[]models.SysUser, count *int64) error {
	var err error
	var data models.SysUser

	query := e.Orm.Debug().Preload("Dept")
	if c.AccountType == "admin" {
		// Escape the literal prefix: its underscores are not SQL wildcards.
		// The final "_" requires the non-empty suffix IsCustomAccountRole uses.
		customRolePattern := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").
			Replace(models.CustomAccountRolePrefix) + "_%"
		query = query.Where("sys_user.role_id IN (?)", e.Orm.Model(&models.SysRole{}).
			Select("role_id").Where("(role_key IN ? OR role_key LIKE ? ESCAPE '!')",
			[]string{"admin", "ops"}, customRolePattern))
	} else if c.AccountType != "" {
		return errors.New("不支持的账户类型")
	}
	err = query.
		Scopes(
			cDto.MakeCondition(c.GetNeedSearch()),
			cDto.Paginate(c.GetPageSize(), c.GetPageIndex()),
			actions.Permission(data.TableName(), p),
		).
		Find(list).Limit(-1).Offset(-1).
		Count(count).Error
	if err != nil {
		e.Log.Errorf("db error: %s", err)
		return err
	}
	return nil
}

// GetSelf 获取调用者自己的 SysUser 对象，不套数据权限
//
// The data scope answers "whose rows may this user see"; the caller here is
// reading their own, and the id comes from the token, so there is nothing left
// for a scope to restrict. Applying one is not a stricter version of this
// query - it is a broken one. DataScopeSelf matches on create_by, and a user
// account is created by whoever added it, so a scoped self-read would fail for
// every user who did not create their own account.
//
// GetProfile has always read the same row this way, with no scope at all.
func (e *SysUser) GetSelf(d *dto.SysUserById, model *models.SysUser) error {
	err := e.Orm.First(model, d.GetId()).Error
	if err != nil && errors.Is(err, gorm.ErrRecordNotFound) {
		err = errors.New("查看对象不存在或无权查看")
		e.Log.Errorf("db error: %s", err)
		return err
	}
	if err != nil {
		e.Log.Errorf("db error: %s", err)
		return err
	}
	return nil
}

// Get 获取SysUser对象
func (e *SysUser) Get(d *dto.SysUserById, p *actions.DataPermission, model *models.SysUser) error {
	var data models.SysUser

	err := e.Orm.Model(&data).Debug().
		Scopes(
			actions.Permission(data.TableName(), p),
		).
		First(model, d.GetId()).Error
	if err != nil && errors.Is(err, gorm.ErrRecordNotFound) {
		err = errors.New("查看对象不存在或无权查看")
		e.Log.Errorf("db error: %s", err)
		return err
	}
	if err != nil {
		e.Log.Errorf("db error: %s", err)
		return err
	}
	return nil
}

// Insert 创建SysUser对象
func (e *SysUser) Insert(c *dto.SysUserInsertReq) error {
	return e.withCustomRoleAssignment(c.RoleId, func(scoped *SysUser) error {
		return scoped.insertAccount(c)
	})
}

func (e *SysUser) insertAccount(c *dto.SysUserInsertReq) error {
	if err := e.administratorRole(c.RoleId); err != nil {
		return err
	}
	var err error
	var data models.SysUser
	var i int64
	err = e.Orm.Model(&data).Where("username = ?", c.Username).Count(&i).Error
	if err != nil {
		e.Log.Errorf("db error: %s", err)
		return err
	}
	if i > 0 {
		err := errors.New("用户名已存在！")
		e.Log.Errorf("db error: %s", err)
		return err
	}
	c.Generate(&data)
	// The initial credential is a server-side creation rule, independent of
	// client input or the former configurable initial-password setting.
	data.Password = models.DefaultAccountPassword
	err = e.Orm.Create(&data).Error
	if err != nil {
		e.Log.Errorf("db error: %s", err)
		return err
	}
	return nil
}

// Update 修改SysUser对象
//
// callerId is who is asking, not who SetUpdateBy recorded - that field only
// says who to blame, it never constrained who could be edited. When the
// target is the caller themselves, roleId/deptId/status are kept at whatever
// the database already has no matter what the request body carries: this is
// the personal-center screen's route (see CasbinExclude in settings.go, and
// the check in the API handler ahead of this call), and letting a caller
// grant themselves a different role or department through it would be a
// privilege escalation the exclusion was never meant to open.
func (e *SysUser) Update(c *dto.SysUserUpdateReq, p *actions.DataPermission, callerId int) error {
	return e.updateAccount(c, p, callerId, false)
}

func (e *SysUser) updateAccount(c *dto.SysUserUpdateReq, p *actions.DataPermission, callerId int, assignmentLocked bool) error {
	var err error
	var model models.SysUser
	db := e.Orm.Scopes(
		actions.Permission(model.TableName(), p),
	).First(&model, c.GetId())
	if err = db.Error; err != nil {
		e.Log.Errorf("Service UpdateSysUser error: %s", err)
		return err
	}
	if db.RowsAffected == 0 {
		return errors.New("无权更新该数据")

	}
	if model.UserId == callerId {
		c.RoleId = model.RoleId
		c.DeptId = model.DeptId
		c.Status = model.Status
	}
	if model.UserId == 1 && (c.RoleId != model.RoleId || c.Status != "2") {
		return errors.New("初始超级管理员不可停用或更换角色")
	}
	// A workspace account's role and supplier profile are one identity. Only the
	// supplier service may create or change that pair; sys-user manages admins.
	if c.RoleId != model.RoleId {
		if err := e.administratorRole(model.RoleId); err != nil {
			return err
		}
		if !assignmentLocked {
			return e.withCustomRoleAssignment(c.RoleId, func(scoped *SysUser) error {
				return scoped.updateAccount(c, p, callerId, true)
			})
		}
		if err := e.administratorRole(c.RoleId); err != nil {
			return err
		}
	}
	c.Generate(&model)
	update := e.Orm.Model(&model).Where("user_id = ?", &model.UserId).Omit("password", "salt").Updates(&model)
	if err = update.Error; err != nil {
		e.Log.Errorf("db error: %s", err)
		return err
	}
	if update.RowsAffected == 0 {
		err = errors.New("update userinfo error")
		log.Warnf("db update error")
		return err
	}
	return nil
}

// Serialize new custom-role assignments with role deletion and disabling.
// Unchanged-role edits retain their existing write path. The role row is
// locked before any account write, matching the role lifecycle lock order.
func (e *SysUser) withCustomRoleAssignment(roleID int, write func(*SysUser) error) error {
	var role models.SysRole
	if err := e.Orm.First(&role, "role_id = ?", roleID).Error; err != nil {
		return errors.New("请选择有效的管理员角色")
	}
	if !models.IsCustomAccountRole(role.RoleKey) {
		return write(e)
	}
	return e.Orm.Transaction(func(tx *gorm.DB) error {
		var target models.SysRole
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&target, "role_id = ?", roleID).Error; err != nil {
			return errors.New("请选择有效的管理员角色")
		}
		if !models.IsCustomAccountRole(target.RoleKey) || target.Status != "2" {
			return errors.New("自定义角色已停用或不可用，无法分配账户")
		}
		scoped := *e
		scoped.Orm = tx
		return write(&scoped)
	})
}

func (e *SysUser) administratorRole(roleID int) error {
	var role models.SysRole
	if err := e.Orm.First(&role, "role_id = ?", roleID).Error; err != nil {
		return errors.New("请选择有效的管理员角色")
	}
	if !models.IsAdministratorRole(role.RoleKey) {
		return errors.New("请选择管理员或自定义账户角色，供应商及子账户请使用对应管理入口")
	}
	return nil
}

// UpdateAvatar 更新用户头像
func (e *SysUser) UpdateAvatar(c *dto.UpdateSysUserAvatarReq, p *actions.DataPermission) error {
	var err error
	var model models.SysUser
	db := e.Orm.Scopes(
		actions.Permission(model.TableName(), p),
	).First(&model, c.GetId())
	if err = db.Error; err != nil {
		e.Log.Errorf("Service UpdateSysUser error: %s", err)
		return err
	}
	if db.RowsAffected == 0 {
		return errors.New("无权更新该数据")

	}
	err = e.Orm.Table(model.TableName()).Where("user_id =? ", c.UserId).Updates(c).Error
	if err != nil {
		e.Log.Errorf("Service UpdateSysUser error: %s", err)
		return err
	}
	return nil
}

// UpdateStatus 更新用户状态
func (e *SysUser) UpdateStatus(c *dto.UpdateSysUserStatusReq, p *actions.DataPermission) error {
	if c.UserId == 1 && c.Status != "2" {
		return errors.New("初始超级管理员不可停用")
	}
	var err error
	var model models.SysUser
	db := e.Orm.Scopes(
		actions.Permission(model.TableName(), p),
	).First(&model, c.GetId())
	if err = db.Error; err != nil {
		e.Log.Errorf("Service UpdateSysUser error: %s", err)
		return err
	}
	if db.RowsAffected == 0 {
		return errors.New("无权更新该数据")

	}
	err = e.Orm.Table(model.TableName()).Where("user_id =? ", c.UserId).Updates(c).Error
	if err != nil {
		e.Log.Errorf("Service UpdateSysUser error: %s", err)
		return err
	}
	return nil
}

// ResetPwd 重置用户密码
func (e *SysUser) ResetPwd(c *dto.ResetSysUserPwdReq, p *actions.DataPermission) error {
	var err error
	var model models.SysUser
	db := e.Orm.Scopes(
		actions.Permission(model.TableName(), p),
	).First(&model, c.GetId())
	if err = db.Error; err != nil {
		e.Log.Errorf("At Service ResetSysUserPwd error: %s", err)
		return err
	}
	if db.RowsAffected == 0 {
		return errors.New("无权更新该数据")
	}
	c.Generate(&model)
	err = e.Orm.Omit("username", "nick_name", "phone", "role_id", "avatar", "sex").Save(&model).Error
	if err != nil {
		e.Log.Errorf("At Service ResetSysUserPwd error: %s", err)
		return err
	}
	return nil
}

// Remove 删除SysUser
func (e *SysUser) Remove(c *dto.SysUserById, p *actions.DataPermission) error {
	if c.Id == 1 {
		return errors.New("初始超级管理员不可删除")
	}
	for _, id := range c.Ids {
		if id == 1 {
			return errors.New("初始超级管理员不可删除")
		}
	}
	var err error
	var data models.SysUser

	db := e.Orm.Model(&data).
		Scopes(
			actions.Permission(data.TableName(), p),
		).Delete(&data, c.GetId())
	if err = db.Error; err != nil {
		e.Log.Errorf("Error found in  RemoveSysUser : %s", err)
		return err
	}
	if db.RowsAffected == 0 {
		return errors.New("无权删除该数据")
	}
	return nil
}

var (
	ErrPasswordPolicy    = errors.New("新密码长度必须为6至20个字符")
	ErrPasswordUnchanged = errors.New("新密码不能与原密码相同")
	ErrCurrentPassword   = errors.New("原密码不正确")
	ErrPasswordAccount   = errors.New("账号不存在或已停用")
	ErrPasswordChanged   = errors.New("密码已被修改，请重新登录后重试")
)

// UpdatePwd changes only the authenticated user's credential. Business-row data
// scopes do not apply to this self-service action; the API supplies the JWT id,
// never a caller-selected id. The old password is the proof for this operation.
func (e *SysUser) UpdatePwd(id int, oldPassword, newPassword string) error {
	if id <= 0 {
		return ErrPasswordAccount
	}
	// Match the browser's string-length validation, including non-BMP characters.
	length := len(utf16.Encode([]rune(newPassword)))
	if length < 6 || length > 20 {
		return ErrPasswordPolicy
	}
	if oldPassword == "" {
		return ErrCurrentPassword
	}
	if oldPassword == newPassword {
		return ErrPasswordUnchanged
	}
	c := &models.SysUser{}
	err := e.Orm.Select("UserId", "Password", "Salt", "Status").First(c, id).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrPasswordAccount
		}
		e.Log.Errorf("db error: %s", err)
		return err
	}
	if c.Status != "2" {
		return ErrPasswordAccount
	}
	if err := bcrypt.CompareHashAndPassword([]byte(c.Password), []byte(oldPassword)); err != nil {
		return ErrCurrentPassword
	}
	oldHash := c.Password
	c.Password = newPassword
	// SysUser.BeforeUpdate hashes the new password exactly once. Compare the
	// previously verified hash so a concurrent reset cannot be overwritten.
	db := e.Orm.Model(c).Where("user_id = ? AND password = ? AND status = ?", id, oldHash, "2").
		Select("Password", "Salt", "UpdatedAt").
		Updates(c)
	if err = db.Error; err != nil {
		e.Log.Errorf("db error: %s", err)
		return err
	}
	if db.RowsAffected == 0 {
		return ErrPasswordChanged
	}
	return nil
}

func (e *SysUser) GetProfile(c *dto.SysUserById, user *models.SysUser, roles *[]models.SysRole, posts *[]models.SysPost) error {
	err := e.Orm.Preload("Dept").First(user, c.GetId()).Error
	if err != nil {
		return err
	}
	err = e.Orm.Find(roles, user.RoleId).Error
	if err != nil {
		return err
	}
	err = e.Orm.Find(posts, user.PostIds).Error
	if err != nil {
		return err
	}

	return nil
}
