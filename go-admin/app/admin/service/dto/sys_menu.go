package dto

type MenuLabel struct {
	Id       int         `json:"id,omitempty" gorm:"-"`
	Label    string      `json:"label,omitempty" gorm:"-"`
	MenuType string      `json:"menuType,omitempty" gorm:"-"`
	MenuName string      `json:"menuName" gorm:"-"`
	Visible  string      `json:"visible" gorm:"-"`
	Sort     int         `json:"sort" gorm:"-"`
	Children []MenuLabel `json:"children,omitempty" gorm:"-"`
}

type SelectRole struct {
	RoleId int `uri:"roleId"`
}
