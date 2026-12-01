package model

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"strings"
	"time"
)

// UserRole 用户角色
type UserRole string

const (
	UserRoleAdmin         UserRole = "ADMIN"
	UserRoleFileDownload  UserRole = "FILE_DOWNLOAD"
	UserRolePageStreaming UserRole = "PAGE_STREAMING"
	UserRoleKoboSync      UserRole = "KOBO_SYNC"
	UserRoleKoreaderSync  UserRole = "KOREADER_SYNC"
)

// UserRoles 用户角色列表
type UserRoles []UserRole

// Value implements driver.Valuer
func (r UserRoles) Value() (driver.Value, error) {
	if r == nil {
		return json.Marshal([]UserRole{})
	}
	return json.Marshal(r)
}

// Scan implements sql.Scanner
func (r *UserRoles) Scan(value interface{}) error {
	if value == nil {
		*r = []UserRole{}
		return nil
	}
	b, ok := value.([]byte)
	if !ok {
		return errors.New("type assertion to []byte failed")
	}
	return json.Unmarshal(b, &r)
}

// StringSlice 字符串切片 (JSONB)
type StringSlice []string

// Value implements driver.Valuer
func (s StringSlice) Value() (driver.Value, error) {
	if s == nil {
		return json.Marshal([]string{})
	}
	return json.Marshal(s)
}

// Scan implements sql.Scanner
func (s *StringSlice) Scan(value interface{}) error {
	if value == nil {
		*s = []string{}
		return nil
	}
	var b []byte
	switch v := value.(type) {
	case []byte:
		b = v
	case string:
		b = []byte(v)
	default:
		return errors.New("type assertion to []byte or string failed")
	}
	return json.Unmarshal(b, &s)
}

// AllowExclude 允许/排除枚举类型
type AllowExclude string

const (
	AllowExcludeAllowOnly AllowExclude = "ALLOW_ONLY"
	AllowExcludeExclude   AllowExclude = "EXCLUDE"
)

// AgeRestriction 年龄限制
type AgeRestriction struct {
	Age         int          `json:"age"`
	Restriction AllowExclude `json:"restriction"` // ALLOW_ONLY, EXCLUDE
}

// ContentRestrictions 内容限制
type ContentRestrictions struct {
	AgeRestriction *AgeRestriction `json:"ageRestriction,omitempty"`
	LabelsAllow    []string        `json:"labelsAllow"`
	LabelsExclude  []string        `json:"labelsExclude"`
}

// NewContentRestrictions 创建内容限制（会规范化标签）
func NewContentRestrictions(ageRestriction *AgeRestriction, labelsAllow, labelsExclude []string) ContentRestrictions {
	// 规范化 labelsExclude：转小写、去空白
	excludeSet := make(map[string]bool)
	normalizedExclude := make([]string, 0)
	for _, label := range labelsExclude {
		trimmed := strings.TrimSpace(strings.ToLower(label))
		if trimmed != "" && !excludeSet[trimmed] {
			excludeSet[trimmed] = true
			normalizedExclude = append(normalizedExclude, trimmed)
		}
	}

	// 规范化 labelsAllow：转小写、去空白，并排除 labelsExclude 中的标签
	allowSet := make(map[string]bool)
	normalizedAllow := make([]string, 0)
	for _, label := range labelsAllow {
		trimmed := strings.TrimSpace(strings.ToLower(label))
		if trimmed != "" && !allowSet[trimmed] && !excludeSet[trimmed] {
			allowSet[trimmed] = true
			normalizedAllow = append(normalizedAllow, trimmed)
		}
	}

	return ContentRestrictions{
		AgeRestriction: ageRestriction,
		LabelsAllow:    normalizedAllow,
		LabelsExclude:  normalizedExclude,
	}
}

// IsRestricted 检查是否有任何限制
func (c *ContentRestrictions) IsRestricted() bool {
	return c.AgeRestriction != nil || len(c.LabelsAllow) > 0 || len(c.LabelsExclude) > 0
}

// IsContentAllowed applies positive rules with OR and lets exclusions win.
func (c ContentRestrictions) IsContentAllowed(ageRating *int, sharingLabels []string) bool {
	restrictions := NewContentRestrictions(c.AgeRestriction, c.LabelsAllow, c.LabelsExclude)
	labels := normalizeSharingLabels(sharingLabels)
	return isAllowedByRestrictions(restrictions, ageRating, labels) &&
		!isDeniedByRestrictions(restrictions, ageRating, labels)
}

// KomgaUser 用户实体
type KomgaUser struct {
	ID       string `json:"id" db:"id"`
	Email    string `json:"email" db:"email"`
	Password string `json:"-" db:"password"`

	// 角色
	Roles UserRoles `json:"roles" db:"roles"`

	// 内容限制
	AgeRestriction *int        `json:"ageRestriction,omitempty" db:"age_restriction"`
	AgeCondition   *string     `json:"ageCondition,omitempty" db:"age_condition"`
	LabelsAllow    StringSlice `json:"labelsAllow" db:"labels_allow"`
	LabelsExclude  StringSlice `json:"labelsExclude" db:"labels_exclude"`

	// 共享图书馆
	SharedLibraryIDs   StringSlice `json:"sharedLibraryIds" db:"shared_library_ids"`
	SharedAllLibraries *bool       `json:"sharedAllLibraries" db:"shared_all_libraries"`

	// 时间戳
	CreatedAt   time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt   time.Time `json:"updatedAt" db:"updated_at"`
	AuthVersion int       `json:"-"`
}

// Validate 验证用户
func (u *KomgaUser) Validate() error {
	if u.Email == "" {
		return ErrUserEmailRequired
	}
	return nil
}

// HasRole 检查用户是否有指定角色
func (u *KomgaUser) HasRole(role UserRole) bool {
	for _, r := range u.Roles {
		if r == role {
			return true
		}
	}
	return false
}

// IsAdmin 检查用户是否是管理员
func (u *KomgaUser) IsAdmin() bool {
	return u.HasRole(UserRoleAdmin)
}

// GetContentRestrictions 获取内容限制
func (u *KomgaUser) GetContentRestrictions() ContentRestrictions {
	var ageRestriction *AgeRestriction
	if u.AgeRestriction != nil && u.AgeCondition != nil {
		ageRestriction = &AgeRestriction{
			Age:         *u.AgeRestriction,
			Restriction: AllowExclude(*u.AgeCondition),
		}
	}
	return NewContentRestrictions(ageRestriction, u.LabelsAllow, u.LabelsExclude)
}

// CanAccessAllLibraries 检查用户是否可以访问所有图书馆
func (u *KomgaUser) CanAccessAllLibraries() bool {
	return (u.SharedAllLibraries != nil && *u.SharedAllLibraries) || u.IsAdmin()
}

// CanAccessLibrary 检查用户是否可以访问特定图书馆
func (u *KomgaUser) CanAccessLibrary(libraryID string) bool {
	if u.CanAccessAllLibraries() {
		return true
	}
	for _, id := range u.SharedLibraryIDs {
		if id == libraryID {
			return true
		}
	}
	return false
}

// GetAuthorizedLibraryIDs 获取用户授权访问的图书馆ID列表
// 如果 libraryIDs 为 nil，返回用户可访问的所有图书馆ID（如果用户可访问所有图书馆则返回 nil）
// 如果 libraryIDs 不为 nil，返回与用户授权图书馆的交集
func (u *KomgaUser) GetAuthorizedLibraryIDs(libraryIDs []string) []string {
	// 非受限用户且未指定 libraryIDs：返回 nil 表示无过滤
	if u.CanAccessAllLibraries() && libraryIDs == nil {
		return nil
	}
	// 非受限用户且指定了 libraryIDs：返回指定的 libraryIDs
	if u.CanAccessAllLibraries() && libraryIDs != nil {
		return libraryIDs
	}
	// 受限用户且未指定 libraryIDs：返回用户授权的图书馆
	if libraryIDs == nil {
		return append([]string{}, u.SharedLibraryIDs...)
	}
	// 受限用户且指定了 libraryIDs：返回交集
	result := make([]string, 0)
	sharedSet := make(map[string]bool)
	for _, id := range u.SharedLibraryIDs {
		sharedSet[id] = true
	}
	for _, id := range libraryIDs {
		if sharedSet[id] {
			result = append(result, id)
		}
	}
	return result
}

// IsContentAllowed 检查用户是否可以访问指定内容
// ageRating: 内容的年龄分级（可为 nil）
// sharingLabels: 内容的共享标签
func (u *KomgaUser) IsContentAllowed(ageRating *int, sharingLabels []string) bool {
	return u.GetContentRestrictions().IsContentAllowed(ageRating, sharingLabels)
}

func normalizeSharingLabels(sharingLabels []string) map[string]bool {
	labels := make(map[string]bool)
	for _, label := range sharingLabels {
		trimmed := strings.TrimSpace(strings.ToLower(label))
		if trimmed != "" {
			labels[trimmed] = true
		}
	}
	return labels
}

func isAllowedByRestrictions(restrictions ContentRestrictions, ageRating *int, labels map[string]bool) bool {
	ageAllowed := getAgeAllowed(restrictions, ageRating)
	labelAllowed := getAllowedLabelMatch(restrictions, labels)

	switch {
	case ageAllowed == nil:
		return labelAllowed == nil || *labelAllowed
	case labelAllowed == nil:
		return *ageAllowed
	default:
		return *ageAllowed || *labelAllowed
	}
}

func getAgeAllowed(restrictions ContentRestrictions, ageRating *int) *bool {
	if restrictions.AgeRestriction == nil || restrictions.AgeRestriction.Restriction != AllowExcludeAllowOnly {
		return nil
	}
	allowed := ageRating != nil && *ageRating <= restrictions.AgeRestriction.Age
	return &allowed
}

func getAllowedLabelMatch(restrictions ContentRestrictions, labels map[string]bool) *bool {
	if len(restrictions.LabelsAllow) == 0 {
		return nil
	}
	allowed := false
	for _, allowLabel := range restrictions.LabelsAllow {
		if labels[strings.ToLower(allowLabel)] {
			allowed = true
			break
		}
	}
	return &allowed
}

func isDeniedByRestrictions(restrictions ContentRestrictions, ageRating *int, labels map[string]bool) bool {
	return isAgeDenied(restrictions, ageRating) || hasExcludedLabel(restrictions, labels)
}

func isAgeDenied(restrictions ContentRestrictions, ageRating *int) bool {
	return restrictions.AgeRestriction != nil &&
		restrictions.AgeRestriction.Restriction == AllowExcludeExclude &&
		ageRating != nil &&
		*ageRating >= restrictions.AgeRestriction.Age
}

func hasExcludedLabel(restrictions ContentRestrictions, labels map[string]bool) bool {
	for _, excludeLabel := range restrictions.LabelsExclude {
		if labels[strings.ToLower(excludeLabel)] {
			return true
		}
	}
	return false
}

// ReadProgress 阅读进度
type ReadProgress struct {
	BookID     string     `json:"bookId" db:"book_id"`
	UserID     string     `json:"userId" db:"user_id"`
	Page       int        `json:"page" db:"page"`
	Completed  bool       `json:"completed" db:"completed"`
	ReadDate   time.Time  `json:"readDate" db:"read_date"`
	DeviceID   string     `json:"deviceId" db:"device_id"`
	DeviceName string     `json:"deviceName" db:"device_name"`
	Locator    *R2Locator `json:"locator,omitempty" db:"locator"`

	// 关联
	Book *Book      `json:"book,omitempty"`
	User *KomgaUser `json:"user,omitempty"`

	// 时间戳
	CreatedAt time.Time `json:"createdAt" db:"created_at"`
	UpdatedAt time.Time `json:"updatedAt" db:"updated_at"`
}

// R2Locator (JSONB)
// R2Locator is defined in readium.go
