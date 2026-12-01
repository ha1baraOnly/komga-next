package security

import (
	"crypto/sha512"
	"encoding/hex"

	"golang.org/x/crypto/bcrypt"
)

// DefaultCost 默认的 bcrypt 计算成本
const DefaultCost = 10

// PasswordEncoder 密码编码器接口
type PasswordEncoder interface {
	// Encode 对原始密码进行加密
	Encode(rawPassword string) (string, error)
	// Matches 验证原始密码是否与加密后的密码匹配
	Matches(rawPassword, encodedPassword string) bool
}

// TokenEncoder Token编码器接口
// 与密码编码不同，Token编码是确定性的，可以仅使用token进行查找
type TokenEncoder interface {
	// Encode 对token进行编码
	Encode(rawToken string) string
}

// BcryptPasswordEncoder bcrypt 密码编码器实现
type BcryptPasswordEncoder struct {
	cost int
}

// NewBcryptPasswordEncoder 创建新的 bcrypt 密码编码器
func NewBcryptPasswordEncoder() *BcryptPasswordEncoder {
	return &BcryptPasswordEncoder{cost: DefaultCost}
}

// NewBcryptPasswordEncoderWithCost 创建指定成本的 bcrypt 密码编码器
func NewBcryptPasswordEncoderWithCost(cost int) *BcryptPasswordEncoder {
	if cost < bcrypt.MinCost || cost > bcrypt.MaxCost {
		cost = DefaultCost
	}
	return &BcryptPasswordEncoder{cost: cost}
}

// Encode 使用 bcrypt 加密密码
func (e *BcryptPasswordEncoder) Encode(rawPassword string) (string, error) {
	hashedBytes, err := bcrypt.GenerateFromPassword([]byte(rawPassword), e.cost)
	if err != nil {
		return "", err
	}
	return string(hashedBytes), nil
}

// Matches 验证密码是否匹配
func (e *BcryptPasswordEncoder) Matches(rawPassword, encodedPassword string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(encodedPassword), []byte(rawPassword))
	return err == nil
}

// Sha512TokenEncoder SHA512 Token编码器
// 使用SHA512对token进行确定性哈希
type Sha512TokenEncoder struct{}

// NewSha512TokenEncoder 创建新的 SHA512 Token编码器
func NewSha512TokenEncoder() *Sha512TokenEncoder {
	return &Sha512TokenEncoder{}
}

// Encode 使用 SHA512 对token进行编码
func (e *Sha512TokenEncoder) Encode(rawToken string) string {
	hash := sha512.Sum512([]byte(rawToken))
	return hex.EncodeToString(hash[:])
}
