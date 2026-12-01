package model

// ClientSettingGlobal 全局客户端设置
type ClientSettingGlobal struct {
	Key               string `json:"key" db:"key"`
	Value             string `json:"value" db:"value"`
	AllowUnauthorized bool   `json:"allowUnauthorized" db:"allow_unauthorized"`
}

// ClientSettingUser 用户客户端设置
type ClientSettingUser struct {
	UserID string `json:"userId" db:"user_id"`
	Key    string `json:"key" db:"key"`
	Value  string `json:"value" db:"value"`
}

// ClientSettingDto 客户端设置 DTO
type ClientSettingDto struct {
	Value             string `json:"value"`
	AllowUnauthorized *bool  `json:"allowUnauthorized,omitempty"` // nil for user settings
}
