package model

import (
	"errors"
	"fmt"
)

// CodedException 带错误码的异常
type CodedException struct {
	Message string
	Code    string
	Cause   error
}

func (e *CodedException) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("[%s] %s: %v", e.Code, e.Message, e.Cause)
	}
	if e.Message != "" {
		return fmt.Sprintf("[%s] %s", e.Code, e.Message)
	}
	return fmt.Sprintf("[%s]", e.Code)
}

func (e *CodedException) Unwrap() error {
	return e.Cause
}

// NewCodedException 创建带错误码的异常
func NewCodedException(message, code string) *CodedException {
	return &CodedException{Message: message, Code: code}
}

// NewCodedExceptionWithCause 创建带错误码和原因的异常
func NewCodedExceptionWithCause(cause error, code string) *CodedException {
	return &CodedException{Cause: cause, Code: code}
}

// WithCode 为错误添加错误码
func WithCode(err error, code string) *CodedException {
	return &CodedException{Cause: err, Code: code}
}

// MediaNotReadyException 媒体未就绪异常
type MediaNotReadyException struct{}

func (e *MediaNotReadyException) Error() string {
	return "media not ready"
}

// NoThumbnailFoundException 未找到缩略图异常
type NoThumbnailFoundException struct{}

func (e *NoThumbnailFoundException) Error() string {
	return "no thumbnail found"
}

// MediaUnsupportedException 媒体不支持异常
type MediaUnsupportedException struct {
	CodedException
}

func NewMediaUnsupportedException(message, code string) *MediaUnsupportedException {
	return &MediaUnsupportedException{CodedException{Message: message, Code: code}}
}

// ImageConversionException 图片转换异常
type ImageConversionException struct {
	CodedException
}

func NewImageConversionException(message, code string) *ImageConversionException {
	return &ImageConversionException{CodedException{Message: message, Code: code}}
}

// DirectoryNotFoundException 目录未找到异常
type DirectoryNotFoundException struct {
	CodedException
}

func NewDirectoryNotFoundException(message, code string) *DirectoryNotFoundException {
	return &DirectoryNotFoundException{CodedException{Message: message, Code: code}}
}

// DuplicateNameException 重复名称异常
type DuplicateNameException struct {
	CodedException
}

func NewDuplicateNameException(message, code string) *DuplicateNameException {
	return &DuplicateNameException{CodedException{Message: message, Code: code}}
}

// PathContainedInPathException 路径包含异常
type PathContainedInPathException struct {
	CodedException
}

func NewPathContainedInPathException(message, code string) *PathContainedInPathException {
	return &PathContainedInPathException{CodedException{Message: message, Code: code}}
}

// UserEmailAlreadyExistsException 用户邮箱已存在异常
type UserEmailAlreadyExistsException struct {
	CodedException
}

func NewUserEmailAlreadyExistsException(message, code string) *UserEmailAlreadyExistsException {
	return &UserEmailAlreadyExistsException{CodedException{Message: message, Code: code}}
}

// BookConversionException 书籍转换异常
type BookConversionException struct {
	Message string
}

func (e *BookConversionException) Error() string {
	return e.Message
}

func NewBookConversionException(message string) *BookConversionException {
	return &BookConversionException{Message: message}
}

// ComicRackListException ComicRack列表异常
type ComicRackListException struct {
	CodedException
}

func NewComicRackListException(message, code string) *ComicRackListException {
	return &ComicRackListException{CodedException{Message: message, Code: code}}
}

// EntryNotFoundException 条目未找到异常
type EntryNotFoundException struct {
	Message string
}

func (e *EntryNotFoundException) Error() string {
	return e.Message
}

func NewEntryNotFoundException(message string) *EntryNotFoundException {
	return &EntryNotFoundException{Message: message}
}

// ConfigurationException 配置异常
type ConfigurationException struct {
	Message string
}

func (e *ConfigurationException) Error() string {
	return e.Message
}

func NewConfigurationException(message string) *ConfigurationException {
	return &ConfigurationException{Message: message}
}

// 域模型错误定义 (简单错误变量)
var (
	// Library 错误
	ErrLibraryNameRequired = errors.New("library name is required")
	ErrLibraryRootRequired = errors.New("library root path is required")
	ErrLibraryNotFound     = errors.New("library not found")
	ErrLibraryNameExists   = errors.New("library name already exists")

	// Series 错误
	ErrSeriesNotFound = errors.New("series not found")

	// Book 错误
	ErrBookNotFound = errors.New("book not found")

	// User 错误
	ErrUserNotFound      = errors.New("user not found")
	ErrUserEmailRequired = errors.New("user email is required")
	ErrUserEmailExists   = errors.New("user email already exists")
	ErrInvalidPassword   = errors.New("invalid password")

	// Collection 错误
	ErrCollectionNotFound = errors.New("collection not found")

	// ReadList 错误
	ErrReadListNotFound = errors.New("read list not found")

	// Thumbnail 错误
	ErrThumbnailNotFound = errors.New("thumbnail not found")

	// 通用错误
	ErrInvalidID           = errors.New("invalid ID")
	ErrDuplicateName       = errors.New("duplicate name")
	ErrPathContainedInPath = errors.New("path is contained in another path")
	ErrDirectoryNotFound   = errors.New("directory not found")
	ErrMediaNotFound       = errors.New("media not found")
	ErrResourceNotFound    = errors.New("resource not found")
	ErrValidationFailed    = errors.New("validation failed")
	ErrServiceNotAvailable = errors.New("service not available")
	ErrInvalidApiKey       = errors.New("invalid api key")
	ErrFileNotFound        = errors.New("file not found")
)

// Error codes (matching Komga's error code system)
const (
	ErrCodeFileNotFound = "ERR_1018" // File not found (matches Komga)
)
