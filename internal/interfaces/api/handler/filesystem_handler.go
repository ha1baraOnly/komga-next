package handler

import (
	"net/http"
	"os"
	"path/filepath"
	"sort"

	"github.com/gin-gonic/gin"
	"github.com/ha1baraOnly/komga-next/internal/interfaces/api/middleware"
)

// FileSystemHandler 文件系统浏览处理器
type FileSystemHandler struct{}

// NewFileSystemHandler 创建文件系统处理器
func NewFileSystemHandler() *FileSystemHandler {
	return &FileSystemHandler{}
}

// RegisterRoutes 注册路由
func (h *FileSystemHandler) RegisterRoutes(r *gin.RouterGroup) {
	fs := r.Group("/filesystem")
	fs.Use(middleware.RequireRole("ADMIN"))
	{
		fs.POST("", h.GetDirectoryListing)
	}
}

// DirectoryRequestDTO 目录请求 DTO
type DirectoryRequestDTO struct {
	Path      string `json:"path"`
	ShowFiles bool   `json:"showFiles"`
}

// PathDTO 路径 DTO
type PathDTO struct {
	Type string `json:"type"`
	Name string `json:"name"`
	Path string `json:"path"`
}

// DirectoryListingDTO 目录列表 DTO
type DirectoryListingDTO struct {
	Parent      *string   `json:"parent,omitempty"`
	Directories []PathDTO `json:"directories"`
	Files       []PathDTO `json:"files"`
}

// GetDirectoryListing 列出目录内容
// @Summary 目录列表
// @Description 列出服务器文件系统中的文件夹和文件
// @Tags Filesystem
// @Accept json
// @Produce json
// @Param body body DirectoryRequestDTO false "Directory request"
// @Success 200 {object} DirectoryListingDTO
// @Router /api/v1/filesystem [post]
func (h *FileSystemHandler) GetDirectoryListing(c *gin.Context) {
	var req DirectoryRequestDTO
	if err := c.ShouldBindJSON(&req); err != nil {
		// 如果没有请求体，使用空路径
		req = DirectoryRequestDTO{Path: "", ShowFiles: false}
	}

	// 如果路径为空，返回根目录列表
	if req.Path == "" {
		roots := getRootDirectories()
		c.JSON(http.StatusOK, DirectoryListingDTO{
			Parent:      nil,
			Directories: roots,
			Files:       []PathDTO{},
		})
		return
	}

	// 清理路径
	path := filepath.Clean(req.Path)

	// 检查是否为绝对路径
	if !filepath.IsAbs(path) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Path must be absolute"})
		return
	}

	// 检查路径是否存在
	info, err := os.Stat(path)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Path does not exist"})
		return
	}

	// 如果是文件，使用其父目录
	directory := path
	if !info.IsDir() {
		directory = filepath.Dir(path)
	}

	// 读取目录内容
	entries, err := os.ReadDir(directory)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Cannot read directory"})
		return
	}

	var directories []PathDTO
	var files []PathDTO

	for _, entry := range entries {
		// 跳过隐藏文件
		if isHidden(entry.Name()) {
			continue
		}

		entryPath := filepath.Join(directory, entry.Name())
		pathDTO := PathDTO{
			Name: entry.Name(),
			Path: entryPath,
		}

		if entry.IsDir() {
			pathDTO.Type = "directory"
			directories = append(directories, pathDTO)
		} else if req.ShowFiles {
			pathDTO.Type = "file"
			files = append(files, pathDTO)
		}
	}

	// 按名称排序（不区分大小写）
	sortPathDTOs(directories)
	sortPathDTOs(files)

	parent := filepath.Dir(path)
	if parent == path {
		parent = ""
	}

	var parentPtr *string
	if parent != "" {
		parentPtr = &parent
	}

	c.JSON(http.StatusOK, DirectoryListingDTO{
		Parent:      parentPtr,
		Directories: directories,
		Files:       files,
	})
}

// getRootDirectories 获取根目录列表
func getRootDirectories() []PathDTO {
	var roots []PathDTO

	// Linux/Unix 根目录
	if _, err := os.Stat("/"); err == nil {
		roots = append(roots, PathDTO{
			Type: "directory",
			Name: "/",
			Path: "/",
		})
	}

	// 用户 home 目录
	if homeDir, err := os.UserHomeDir(); err == nil {
		roots = append(roots, PathDTO{
			Type: "directory",
			Name: filepath.Base(homeDir),
			Path: homeDir,
		})
	}

	return roots
}

// isHidden 检查文件是否为隐藏文件
func isHidden(name string) bool {
	return len(name) > 0 && name[0] == '.'
}

// sortPathDTOs 对路径列表进行排序
func sortPathDTOs(paths []PathDTO) {
	sort.Slice(paths, func(i, j int) bool {
		return paths[i].Name < paths[j].Name
	})
}
