package middleware

import "github.com/gin-gonic/gin"

// InjectAPIKeyFromPathParam mirrors path-based API keys into the X-API-Key header
// so existing AuthMiddleware can authorize Kobo-style URLs without special cases.
// Does not read query ?apikey=; only path param → header when X-API-Key is absent.
func InjectAPIKeyFromPathParam(param string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetHeader("X-API-Key") == "" {
			if value := c.Param(param); value != "" {
				c.Request.Header.Set("X-API-Key", value)
			}
		}
		c.Next()
	}
}

// InjectAPIKeyFromHeader mirrors a credential-carrying header into the X-API-Key header
// so existing AuthMiddleware can authorize KOReader-style requests without special cases.
// 对齐上游 kosyncFilterChain：KOReader 客户端在 X-Auth-User 头中携带 API key。
// Only copies when X-API-Key is absent and the source header is non-empty.
func InjectAPIKeyFromHeader(header string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.GetHeader("X-API-Key") == "" {
			if value := c.GetHeader(header); value != "" {
				c.Request.Header.Set("X-API-Key", value)
			}
		}
		c.Next()
	}
}
