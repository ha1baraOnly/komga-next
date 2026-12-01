package dto

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

// UTCTime 自定义时间类型，序列化为 Java 兼容的 UTC ISO 8601 格式
// 格式示例：2025-02-17T07:49:37Z
type UTCTime time.Time

// MarshalJSON 实现 json.Marshaler 接口
func (t UTCTime) MarshalJSON() ([]byte, error) {
	if time.Time(t).IsZero() {
		return []byte("null"), nil
	}
	// 转换为 UTC 并格式化为 ISO 8601 格式，不包含毫秒
	formatted := time.Time(t).UTC().Format("2006-01-02T15:04:05Z")
	return json.Marshal(formatted)
}

// UnmarshalJSON 实现 json.Unmarshaler 接口
func (t *UTCTime) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}
	if s == "" || s == "null" {
		*t = UTCTime{}
		return nil
	}
	parsed, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return err
	}
	*t = UTCTime(parsed)
	return nil
}

// Time 返回底层的 time.Time
func (t UTCTime) Time() time.Time {
	return time.Time(t)
}

// ToUTCTime 将 time.Time 转换为 UTCTime
func ToUTCTime(t time.Time) UTCTime {
	return UTCTime(t)
}

// ToUTCTimePtr 将 *time.Time 转换为 *UTCTime
func ToUTCTimePtr(t *time.Time) *UTCTime {
	if t == nil {
		return nil
	}
	ut := UTCTime(*t)
	return &ut
}

// FloatNumber 自定义浮点数类型，始终序列化为带小数位的格式
// 例如：1 -> 1.0, 1.5 -> 1.5
type FloatNumber float64

// MarshalJSON 实现 json.Marshaler 接口
func (f FloatNumber) MarshalJSON() ([]byte, error) {
	val := float64(f)
	// 始终格式化为带小数位的字符串
	s := strconv.FormatFloat(val, 'f', -1, 64)
	// 如果没有小数点，添加 .0
	hasDecimal := false
	for _, c := range s {
		if c == '.' {
			hasDecimal = true
			break
		}
	}
	if !hasDecimal {
		s += ".0"
	}
	return []byte(s), nil
}

// UnmarshalJSON 实现 json.Unmarshaler 接口
func (f *FloatNumber) UnmarshalJSON(data []byte) error {
	var val float64
	if err := json.Unmarshal(data, &val); err != nil {
		return err
	}
	*f = FloatNumber(val)
	return nil
}

// 分页请求
type PageRequest struct {
	Page    int      `form:"page" json:"page"`
	Size    int      `form:"size" json:"size"`
	Sort    []string `form:"sort" json:"sort"`
	Unpaged bool     `form:"unpaged" json:"unpaged"`
}

func (p *PageRequest) GetPage() int {
	if p.Page <= 0 {
		return 0 // Java uses 0-based page numbering
	}
	return p.Page
}

func (p *PageRequest) GetSize() int {
	if p.Size <= 0 {
		return 20
	}
	if p.Size > 100 {
		return 100
	}
	return p.Size
}

// Sort 排序信息 - 匹配 Java SortObject
type Sort struct {
	Empty    bool `json:"empty"`
	Sorted   bool `json:"sorted"`
	Unsorted bool `json:"unsorted"`
}

// Pageable 分页信息 - 匹配 Java PageableObject
type Pageable struct {
	Offset     int64 `json:"offset"`
	PageNumber int   `json:"pageNumber"`
	PageSize   int   `json:"pageSize"`
	Paged      bool  `json:"paged"`
	Sort       Sort  `json:"sort"`
	Unpaged    bool  `json:"unpaged"`
}

// 分页响应 - 匹配 Java Page structure
type PageResponse[T any] struct {
	Content          []T      `json:"content"`
	Empty            bool     `json:"empty"`
	First            bool     `json:"first"`
	Last             bool     `json:"last"`
	Number           int      `json:"number"`           // 0-based page number
	NumberOfElements int      `json:"numberOfElements"` // 当前页元素数量
	Pageable         Pageable `json:"pageable"`
	Size             int      `json:"size"`
	Sort             Sort     `json:"sort"`
	TotalElements    int64    `json:"totalElements"`
	TotalPages       int      `json:"totalPages"`
}

func NewPageResponse[T any](content []T, total int64, page, size int) PageResponse[T] {
	// Spring parity: an unpaged request (negative/zero size, as passed by the
	// unpaged=true handlers) reports the whole result as a single page instead of
	// negative arithmetic artifacts.
	if size <= 0 {
		sort := Sort{
			Empty:    true,
			Sorted:   false,
			Unsorted: true,
		}
		totalPages := 0
		if total > 0 {
			totalPages = 1
		}
		return PageResponse[T]{
			Content:          content,
			Empty:            len(content) == 0,
			First:            true,
			Last:             true,
			Number:           0,
			NumberOfElements: len(content),
			Pageable: Pageable{
				Offset:     0,
				PageNumber: 0,
				PageSize:   len(content),
				Paged:      false,
				Sort:       sort,
				Unpaged:    true,
			},
			Size:          len(content),
			Sort:          sort,
			TotalElements: total,
			TotalPages:    totalPages,
		}
	}

	totalPages := int(total / int64(size))
	if total%int64(size) > 0 {
		totalPages++
	}

	// 确保 page 是 0-based
	pageNumber := page
	if pageNumber < 0 {
		pageNumber = 0
	}

	sort := Sort{
		Empty:    true,
		Sorted:   false,
		Unsorted: true,
	}

	return PageResponse[T]{
		Content:          content,
		Empty:            len(content) == 0,
		First:            pageNumber == 0,
		Last:             pageNumber >= totalPages-1 || totalPages == 0,
		Number:           pageNumber,
		NumberOfElements: len(content),
		Pageable: Pageable{
			Offset:     int64(pageNumber * size),
			PageNumber: pageNumber,
			PageSize:   size,
			Paged:      true,
			Sort:       sort,
			Unpaged:    false,
		},
		Size:          size,
		Sort:          sort,
		TotalElements: total,
		TotalPages:    totalPages,
	}
}

// NewPageResponseWithSort 带排序信息的分页响应
func NewPageResponseWithSort[T any](content []T, total int64, page, size int, sorted bool) PageResponse[T] {
	resp := NewPageResponse(content, total, page, size)
	resp.Sort = Sort{
		Empty:    !sorted,
		Sorted:   sorted,
		Unsorted: !sorted,
	}
	resp.Pageable.Sort = resp.Sort
	return resp
}

// 通用响应
type Response struct {
	Code    int         `json:"code"`
	Message string      `json:"message,omitempty"`
	Data    interface{} `json:"data,omitempty"`
}

func SuccessResponse(data interface{}) Response {
	return Response{
		Code: 200,
		Data: data,
	}
}

func ErrorResponse(code int, message string) Response {
	return Response{
		Code:    code,
		Message: message,
	}
}

// Violation 字段校验错误 - 匹配 Komga 的 Violation schema
type Violation struct {
	FieldName string `json:"fieldName,omitempty"`
	Message   string `json:"message,omitempty"`
}

// ValidationErrorResponse 校验错误响应 - 匹配 Komga 的 400 Bad Request 响应格式
type ValidationErrorResponse struct {
	Violations []Violation `json:"violations"`
}

// NewValidationErrorResponse 创建校验错误响应
func NewValidationErrorResponse(violations []Violation) ValidationErrorResponse {
	return ValidationErrorResponse{
		Violations: violations,
	}
}

// NewSingleValidationError 创建单个字段校验错误
func NewSingleValidationError(fieldName, message string) ValidationErrorResponse {
	return ValidationErrorResponse{
		Violations: []Violation{
			{FieldName: fieldName, Message: message},
		},
	}
}

// ============================================================
// ReadProgress DTOs
// ============================================================

// ReadProgressDTO 阅读进度 DTO - 完全匹配原版
type ReadProgressDTO struct {
	Page         int     `json:"page"`
	Completed    bool    `json:"completed"`
	ReadDate     UTCTime `json:"readDate"`
	Created      UTCTime `json:"created"`
	LastModified UTCTime `json:"lastModified"`
	DeviceID     string  `json:"deviceId"`
	DeviceName   string  `json:"deviceName"`
}

// ReadProgressInfo 阅读进度信息
type ReadProgressInfo struct {
	ReadCount       int `json:"readCount"`
	UnreadCount     int `json:"unreadCount"`
	InProgressCount int `json:"inProgressCount"`
}

// UpdateReadProgressRequest 更新阅读进度请求
type UpdateReadProgressRequest struct {
	ReaderProgressConditionDTO
	Page       *int       `json:"page"`
	Completed  *bool      `json:"completed"`
	DeviceID   *string    `json:"deviceId,omitempty"`
	DeviceName *string    `json:"deviceName,omitempty"`
	Modified   *time.Time `json:"modified,omitempty"`
}

// Raw fields distinguish absent legacy conditions from explicitly null values.
type ReaderProgressConditionDTO struct {
	BaseRevision json.RawMessage `json:"baseRevision,omitempty" swaggertype:"string" example:"0"`
	OperationID  json.RawMessage `json:"operationId,omitempty" swaggertype:"string"`
	ReaderUserID json.RawMessage `json:"readerUserId,omitempty" swaggertype:"string"`
}

type ReaderProgressWriteDTO struct {
	Revision string `json:"revision"`
	Applied  bool   `json:"applied"`
}

type ReadProgressStateDTO struct {
	Revision    string            `json:"revision"`
	Deleted     bool              `json:"deleted"`
	Progress    *ReadProgressDTO  `json:"progress"`
	Progression *R2ProgressionDTO `json:"progression"`
}

// ============================================================
// Task DTOs
// ============================================================

// TaskDTO 任务 DTO
type TaskDTO struct {
	ID          string     `json:"id"`
	Type        string     `json:"type"`
	Status      string     `json:"status"`
	Priority    string     `json:"priority"`
	GroupID     string     `json:"groupId,omitempty"`
	Message     string     `json:"message,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
	StartedAt   *time.Time `json:"startedAt,omitempty"`
	CompletedAt *time.Time `json:"completedAt,omitempty"`
}

// TaskQueueStatusDTO 任务队列状态 DTO
type TaskQueueStatusDTO struct {
	Count       int            `json:"count"`
	CountByType map[string]int `json:"countByType"`
}

// ============================================================
// 工具函数
// ============================================================

// ToReadProgressDTO 转换为阅读进度 DTO
func ToReadProgressDTO(progress *model.ReadProgress) *ReadProgressDTO {
	if progress == nil {
		return nil
	}
	return &ReadProgressDTO{
		Page:         progress.Page,
		Completed:    progress.Completed,
		ReadDate:     UTCTime(progress.ReadDate),
		Created:      UTCTime(progress.CreatedAt),
		LastModified: UTCTime(progress.UpdatedAt),
		DeviceID:     "",
		DeviceName:   "",
	}
}

// ToTaskDTO 转换为任务 DTO
func ToTaskDTO(task *model.Task) TaskDTO {
	groupID := ""
	if task.GroupID != nil {
		groupID = *task.GroupID
	}
	return TaskDTO{
		ID:          task.ID,
		Type:        string(task.Type),
		Status:      string(task.Status),
		Priority:    fmt.Sprintf("%d", task.Priority),
		GroupID:     groupID,
		Message:     task.Message,
		CreatedAt:   task.CreatedAt,
		StartedAt:   task.StartedAt,
		CompletedAt: task.CompletedAt,
	}
}

// formatFileSize 格式化文件大小
func formatFileSize(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

// ByteCountSI 格式化字节数（SI单位）
func ByteCountSI(b int64) string {
	const unit = 1000
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "kMGTPE"[exp])
}

// nilIfEmpty 如果字符串为空返回 nil
func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// stringPtr 字符串转指针
func stringPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// parseDate 解析日期字符串
func parseDate(dateStr *string) *time.Time {
	if dateStr == nil || *dateStr == "" {
		return nil
	}
	t, err := time.Parse("2006-01-02", *dateStr)
	if err != nil {
		return nil
	}
	return &t
}

// formatDatePtr 格式化日期指针
func formatDatePtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.Format("2006-01-02")
	return &s
}

// parseTimeUTC 解析时间字符串为 UTCTime
func parseTimeUTC(t string) UTCTime {
	res, _ := time.Parse(time.RFC3339, t)
	return UTCTime(res)
}

// getFileName 获取路径中的文件名
func getFileName(path string) string {
	for i := len(path) - 1; i >= 0; i-- {
		if path[i] == '/' || path[i] == '\\' {
			return path[i+1:]
		}
	}
	return path
}
