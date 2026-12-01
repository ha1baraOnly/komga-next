package model

// ServerSetting 服务器设置实体
type ServerSetting struct {
	Key   string `json:"key" db:"key"`
	Value string `json:"value" db:"value"`
}
