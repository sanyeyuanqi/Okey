package dto

type SysConfigGetToSysAppReq struct {
	IsFrontend string `form:"isFrontend" search:"type:exact;column:is_frontend;table:sys_config"`
}

func (m *SysConfigGetToSysAppReq) GetNeedSearch() interface{} {
	return *m
}

// SysConfigByKeyReq 按 key 读一条运行时配置。
type SysConfigByKeyReq struct {
	ConfigKey string `uri:"configKey"`
}

type GetSysConfigByKEYForServiceResp struct {
	ConfigKey   string `json:"configKey"`
	ConfigValue string `json:"configValue"`
}
