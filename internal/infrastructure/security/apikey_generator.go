package security

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
)

// GenerateApiKey 生成随机 API Key
// 使用 32 字节 (256 位) 随机数，十六进制编码，长度为 64 字符
func GenerateApiKey() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", fmt.Errorf("failed to generate random bytes: %w", err)
	}
	return hex.EncodeToString(bytes), nil
}
