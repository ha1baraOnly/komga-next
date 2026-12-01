package dto

import (
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// AgeRestrictionDto 年龄限制 DTO - 匹配 Java AgeRestrictionDto
type AgeRestrictionDto struct {
	Age         int    `json:"age"`
	Restriction string `json:"restriction"` // "ALLOW_ONLY" | "EXCLUDE"
}

// UserDTO 用户 DTO
type UserDTO struct {
	ID                 string             `json:"id"`
	Email              string             `json:"email"`
	Roles              []string           `json:"roles"`
	SharedAllLibraries bool               `json:"sharedAllLibraries"`
	SharedLibrariesIds []string           `json:"sharedLibrariesIds,omitempty"` // 复数形式匹配 Java
	LabelsAllow        []string           `json:"labelsAllow,omitempty"`
	LabelsExclude      []string           `json:"labelsExclude,omitempty"`
	AgeRestriction     *AgeRestrictionDto `json:"ageRestriction,omitempty"` // 对象类型
}

// ToUserDTO 转换为 DTO
func ToUserDTO(user *model.KomgaUser) UserDTO {
	roles := make([]string, len(user.Roles))
	for i, role := range user.Roles {
		roles[i] = string(role)
	}

	// 处理 SharedAllLibraries 指针，默认为 true
	sharedAll := true
	if user.SharedAllLibraries != nil {
		sharedAll = *user.SharedAllLibraries
	}

	// 处理 AgeRestriction
	var ageRestriction *AgeRestrictionDto
	if user.AgeRestriction != nil {
		restriction := "ALLOW_ONLY"
		if user.AgeCondition != nil && *user.AgeCondition != "" {
			restriction = *user.AgeCondition
		}
		ageRestriction = &AgeRestrictionDto{
			Age:         *user.AgeRestriction,
			Restriction: restriction,
		}
	}

	return UserDTO{
		ID:                 user.ID,
		Email:              user.Email,
		Roles:              roles,
		SharedAllLibraries: sharedAll,
		SharedLibrariesIds: user.SharedLibraryIDs,
		LabelsAllow:        user.LabelsAllow,
		LabelsExclude:      user.LabelsExclude,
		AgeRestriction:     ageRestriction,
	}
}

// ToUserDTOList 转换为 DTO 列表
func ToUserDTOList(users []*model.KomgaUser) []UserDTO {
	result := make([]UserDTO, len(users))
	for i, user := range users {
		result[i] = ToUserDTO(user)
	}
	return result
}

// CreateUserRequest 创建用户请求
type CreateUserRequest struct {
	Email    string   `json:"email" binding:"required,email"`
	Password string   `json:"password" binding:"required,min=6"`
	Roles    []string `json:"roles"`
}

// GetRoles 获取角色列表
func (r *CreateUserRequest) GetRoles() []model.UserRole {
	roles := make([]model.UserRole, len(r.Roles))
	for i, role := range r.Roles {
		roles[i] = model.UserRole(role)
	}
	if len(roles) == 0 {
		// 默认角色：FILE_DOWNLOAD 和 PAGE_STREAMING
		roles = []model.UserRole{model.UserRoleFileDownload, model.UserRolePageStreaming}
	}
	return roles
}

// UpdateUserRequest 更新用户请求
type UpdateUserRequest struct {
	Roles              []string `json:"roles"`
	SharedAllLibraries *bool    `json:"sharedAllLibraries"`
	SharedLibrariesIds []string `json:"sharedLibrariesIds"`
	LabelsAllow        []string `json:"labelsAllow"`
	LabelsExclude      []string `json:"labelsExclude"`
	AgeRestriction     *int     `json:"ageRestriction"`
}

// LoginRequest 登录请求
type LoginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

// LoginResponse 登录响应
type LoginResponse struct {
	Token     string  `json:"token"`
	User      UserDTO `json:"user"`
	ExpiresIn int64   `json:"expiresIn"`
}

// ChangePasswordRequest 修改密码请求
type ChangePasswordRequest struct {
	OldPassword string `json:"oldPassword" binding:"required"`
	NewPassword string `json:"newPassword" binding:"required,min=6"`
}

// AdminChangePasswordRequest 管理员修改密码请求
type AdminChangePasswordRequest struct {
	Password string `json:"password" binding:"required,min=6"`
}

// ApiKeyDTO API Key DTO - 匹配 Kotlin ApiKeyDto
type ApiKeyDTO struct {
	ID               string `json:"id"`
	UserID           string `json:"userId"`
	Key              string `json:"key"`
	Comment          string `json:"comment"`
	CreatedDate      string `json:"createdDate"`
	LastModifiedDate string `json:"lastModifiedDate"`
}

// ToApiKeyDTO 转换为 ApiKeyDTO
func ToApiKeyDTO(apiKey *model.ApiKey) ApiKeyDTO {
	return ApiKeyDTO{
		ID:               apiKey.ID,
		UserID:           apiKey.UserID,
		Key:              apiKey.Key,
		Comment:          apiKey.Comment,
		CreatedDate:      apiKey.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		LastModifiedDate: apiKey.LastModifiedDate.UTC().Format("2006-01-02T15:04:05Z"),
	}
}

// Redacted 返回脱敏的 ApiKeyDTO
func (d ApiKeyDTO) Redacted() ApiKeyDTO {
	d.Key = "******"
	return d
}

// ApiKeyRequest 创建 API Key 请求 - 匹配 Kotlin ApiKeyRequestDto
type ApiKeyRequest struct {
	Comment string `json:"comment" binding:"required"`
}

// AuthenticationActivityDTO 认证活动 DTO - 匹配 Kotlin AuthenticationActivityDto
type AuthenticationActivityDTO struct {
	UserID        *string `json:"userId"`
	Email         *string `json:"email"`
	ApiKeyID      *string `json:"apiKeyId,omitempty"`
	ApiKeyComment *string `json:"apiKeyComment,omitempty"`
	IP            *string `json:"ip"`
	UserAgent     *string `json:"userAgent"`
	Success       bool    `json:"success"`
	Error         *string `json:"error"`
	DateTime      string  `json:"dateTime"` // Format: yyyy-MM-dd'T'HH:mm:ss'Z'
	Source        *string `json:"source"`
}

// ToAuthenticationActivityDTO 转换为 AuthenticationActivityDTO
func ToAuthenticationActivityDTO(activity *model.AuthenticationActivity) AuthenticationActivityDTO {
	return AuthenticationActivityDTO{
		UserID:        activity.UserID,
		Email:         activity.Email,
		ApiKeyID:      activity.ApiKeyID,
		ApiKeyComment: activity.ApiKeyComment,
		IP:            activity.IP,
		UserAgent:     activity.UserAgent,
		Success:       activity.Success,
		Error:         activity.Error,
		DateTime:      activity.DateTime.UTC().Format("2006-01-02T15:04:05Z"),
		Source:        activity.Source,
	}
}

// ToAuthenticationActivityDTOList 转换为 AuthenticationActivityDTO 列表
func ToAuthenticationActivityDTOList(activities []*model.AuthenticationActivity) []AuthenticationActivityDTO {
	result := make([]AuthenticationActivityDTO, len(activities))
	for i, activity := range activities {
		result[i] = ToAuthenticationActivityDTO(activity)
	}
	return result
}
