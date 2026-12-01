package security

import (
	"testing"
	"time"
)

func newTestJWTService() *JWTService {
	return NewJWTService(JWTConfig{
		Secret:     "test-secret-key",
		Expiration: time.Hour,
		Issuer:     "test-issuer",
	})
}

func TestNewJWTService(t *testing.T) {
	service := NewJWTService(JWTConfig{
		Secret:     "secret",
		Expiration: time.Hour,
	})

	if service == nil {
		t.Fatal("NewJWTService() returned nil")
	}

	// 默认 issuer 应该被设置
	if service.config.Issuer != "komga-next" {
		t.Errorf("config.Issuer = %s, want komga-next", service.config.Issuer)
	}
}

func TestJWTService_GenerateToken(t *testing.T) {
	service := newTestJWTService()

	token, err := service.GenerateToken("user123", "test@example.com", []string{"ADMIN", "USER"})
	if err != nil {
		t.Fatalf("GenerateToken() failed: %v", err)
	}

	if token == "" {
		t.Error("GenerateToken() returned empty token")
	}

	// JWT 应该有三部分（用.分隔）
	parts := 0
	for _, c := range token {
		if c == '.' {
			parts++
		}
	}
	if parts != 2 {
		t.Errorf("JWT should have 3 parts (2 dots), got %d dots", parts)
	}
}

func TestJWTService_ValidateToken(t *testing.T) {
	service := newTestJWTService()

	// 生成令牌
	token, err := service.GenerateToken("user123", "test@example.com", []string{"ADMIN"})
	if err != nil {
		t.Fatalf("GenerateToken() failed: %v", err)
	}

	// 验证令牌
	claims, err := service.ValidateToken(token)
	if err != nil {
		t.Fatalf("ValidateToken() failed: %v", err)
	}

	if claims.UserID != "user123" {
		t.Errorf("UserID = %s, want user123", claims.UserID)
	}

	if claims.Email != "test@example.com" {
		t.Errorf("Email = %s, want test@example.com", claims.Email)
	}

	if len(claims.Roles) != 1 || claims.Roles[0] != "ADMIN" {
		t.Errorf("Roles = %v, want [ADMIN]", claims.Roles)
	}
}

func TestJWTService_ValidateToken_Invalid(t *testing.T) {
	service := newTestJWTService()

	tests := []struct {
		name  string
		token string
	}{
		{"empty token", ""},
		{"invalid format", "not-a-jwt-token"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := service.ValidateToken(tt.token)
			if err == nil {
				t.Error("ValidateToken() should fail for invalid token")
			}
		})
	}
}

func TestJWTService_ValidateToken_DifferentSecret(t *testing.T) {
	service1 := NewJWTService(JWTConfig{
		Secret:     "secret1",
		Expiration: time.Hour,
	})

	service2 := NewJWTService(JWTConfig{
		Secret:     "secret2",
		Expiration: time.Hour,
	})

	// 用 service1 生成令牌
	token, err := service1.GenerateToken("user123", "test@example.com", []string{})
	if err != nil {
		t.Fatalf("GenerateToken() failed: %v", err)
	}

	// 用 service2 验证应该失败
	_, err = service2.ValidateToken(token)
	if err == nil {
		t.Error("ValidateToken() should fail with different secret")
	}
}

func TestJWTService_RefreshToken(t *testing.T) {
	service := newTestJWTService()

	// 生成原始令牌
	token1, err := service.GenerateToken("user123", "test@example.com", []string{"ADMIN"})
	if err != nil {
		t.Fatalf("GenerateToken() failed: %v", err)
	}

	// 等待足够长的时间以确保时间戳不同
	time.Sleep(time.Second)
	token2, err := service.RefreshToken(token1)
	if err != nil {
		t.Fatalf("RefreshToken() failed: %v", err)
	}

	// 验证新令牌有效
	claims, err := service.ValidateToken(token2)
	if err != nil {
		t.Fatalf("ValidateToken() failed for refreshed token: %v", err)
	}

	if claims.UserID != "user123" {
		t.Errorf("UserID = %s, want user123", claims.UserID)
	}
}

func TestJWTService_ExtractUserID(t *testing.T) {
	service := newTestJWTService()

	token, err := service.GenerateToken("user456", "test@example.com", []string{})
	if err != nil {
		t.Fatalf("GenerateToken() failed: %v", err)
	}

	userID, err := service.ExtractUserID(token)
	if err != nil {
		t.Fatalf("ExtractUserID() failed: %v", err)
	}

	if userID != "user456" {
		t.Errorf("userID = %s, want user456", userID)
	}
}

func TestJWTService_IsTokenExpired(t *testing.T) {
	// 创建一个很短过期时间的服务
	service := NewJWTService(JWTConfig{
		Secret:     "test-secret",
		Expiration: time.Millisecond * 100,
	})

	token, err := service.GenerateToken("user123", "test@example.com", []string{})
	if err != nil {
		t.Fatalf("GenerateToken() failed: %v", err)
	}

	// 等待过期
	time.Sleep(time.Millisecond * 200)

	// 现在应该过期了
	if !service.IsTokenExpired(token) {
		t.Error("Token should be expired after waiting")
	}
}

func TestJWTClaims_MultipleRoles(t *testing.T) {
	service := newTestJWTService()
	roles := []string{"ADMIN", "USER", "FILE_DOWNLOAD", "PAGE_STREAMING"}

	token, err := service.GenerateToken("user123", "test@example.com", roles)
	if err != nil {
		t.Fatalf("GenerateToken() failed: %v", err)
	}

	claims, err := service.ValidateToken(token)
	if err != nil {
		t.Fatalf("ValidateToken() failed: %v", err)
	}

	if len(claims.Roles) != len(roles) {
		t.Errorf("Roles count = %d, want %d", len(claims.Roles), len(roles))
	}

	for i, role := range roles {
		if claims.Roles[i] != role {
			t.Errorf("Roles[%d] = %s, want %s", i, claims.Roles[i], role)
		}
	}
}

func TestJWTService_AuthVersionSurvivesRefresh(t *testing.T) {
	service := NewJWTService(JWTConfig{Secret: "auth-version-secret", Expiration: time.Hour})
	token, err := service.GenerateTokenWithVersion("user", "user@example.com", []string{"USER"}, 9)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := service.ValidateToken(token)
	if err != nil {
		t.Fatal(err)
	}
	if claims.AuthVersion != 9 {
		t.Fatalf("auth version=%d want 9", claims.AuthVersion)
	}
	refreshed, err := service.RefreshToken(token)
	if err != nil {
		t.Fatal(err)
	}
	refreshedClaims, err := service.ValidateToken(refreshed)
	if err != nil {
		t.Fatal(err)
	}
	if refreshedClaims.AuthVersion != 9 {
		t.Fatalf("refreshed auth version=%d want 9", refreshedClaims.AuthVersion)
	}
}
