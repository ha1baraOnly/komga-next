package middleware

import (
	"strconv"

	"github.com/gin-gonic/gin"
)

// GetPageRequest 从请求中获取分页参数
func GetPageRequest(c *gin.Context) (int, int) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "0"))
	size, _ := strconv.Atoi(c.DefaultQuery("size", "20"))

	if page < 0 {
		page = 0
	}
	if size <= 0 {
		size = 20
	}
	if size > 1000 {
		size = 1000
	}

	return page, size
}
