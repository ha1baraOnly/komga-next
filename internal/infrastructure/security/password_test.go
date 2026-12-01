package security

import (
	"strings"
	"testing"
)

func TestNewBcryptPasswordEncoder(t *testing.T) {
	encoder := NewBcryptPasswordEncoder()
	if encoder == nil {
		t.Fatal("NewBcryptPasswordEncoder() returned nil")
	}
	if encoder.cost != DefaultCost {
		t.Errorf("encoder.cost = %d, want %d", encoder.cost, DefaultCost)
	}
}

func TestNewBcryptPasswordEncoderWithCost(t *testing.T) {
	tests := []struct {
		name         string
		cost         int
		expectedCost int
	}{
		{"valid cost 12", 12, 12},
		{"valid cost 4 (min)", 4, 4},
		{"valid cost 31 (max)", 31, 31},
		{"invalid cost 0", 0, DefaultCost},
		{"invalid cost 32", 32, DefaultCost},
		{"invalid cost -1", -1, DefaultCost},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			encoder := NewBcryptPasswordEncoderWithCost(tt.cost)
			if encoder.cost != tt.expectedCost {
				t.Errorf("encoder.cost = %d, want %d", encoder.cost, tt.expectedCost)
			}
		})
	}
}

func TestBcryptPasswordEncoder_Encode(t *testing.T) {
	encoder := NewBcryptPasswordEncoder()
	password := "testPassword123"

	encoded, err := encoder.Encode(password)
	if err != nil {
		t.Fatalf("Encode() failed: %v", err)
	}

	// bcrypt 哈希应该以 $2a$ 或 $2b$ 开头
	if !strings.HasPrefix(encoded, "$2") {
		t.Errorf("Encoded password should start with $2, got: %s", encoded[:10])
	}

	// 编码后的密码不应该与原始密码相同
	if encoded == password {
		t.Error("Encoded password should not equal raw password")
	}

	// 同一密码多次编码应该产生不同的哈希（因为盐值不同）
	encoded2, err := encoder.Encode(password)
	if err != nil {
		t.Fatalf("Encode() second call failed: %v", err)
	}
	if encoded == encoded2 {
		t.Error("Same password should produce different hashes due to random salt")
	}
}

func TestBcryptPasswordEncoder_Matches(t *testing.T) {
	encoder := NewBcryptPasswordEncoder()
	password := "testPassword123"

	encoded, err := encoder.Encode(password)
	if err != nil {
		t.Fatalf("Encode() failed: %v", err)
	}

	// 正确的密码应该匹配
	if !encoder.Matches(password, encoded) {
		t.Error("Matches() should return true for correct password")
	}

	// 错误的密码不应该匹配
	if encoder.Matches("wrongPassword", encoded) {
		t.Error("Matches() should return false for wrong password")
	}

	// 空密码不应该匹配
	if encoder.Matches("", encoded) {
		t.Error("Matches() should return false for empty password")
	}
}

func TestBcryptPasswordEncoder_Matches_EmptyEncodedPassword(t *testing.T) {
	encoder := NewBcryptPasswordEncoder()

	// 空的编码密码不应该匹配任何密码
	if encoder.Matches("anyPassword", "") {
		t.Error("Matches() should return false for empty encoded password")
	}
}

func TestBcryptPasswordEncoder_Encode_EmptyPassword(t *testing.T) {
	encoder := NewBcryptPasswordEncoder()

	// 空密码也应该能够被编码
	encoded, err := encoder.Encode("")
	if err != nil {
		t.Fatalf("Encode() failed for empty password: %v", err)
	}

	// 验证空密码可以匹配
	if !encoder.Matches("", encoded) {
		t.Error("Matches() should return true for empty password matching its hash")
	}
}

// ========== TokenEncoder Tests ==========

func TestNewSha512TokenEncoder(t *testing.T) {
	encoder := NewSha512TokenEncoder()
	if encoder == nil {
		t.Fatal("NewSha512TokenEncoder() returned nil")
	}
}

func TestSha512TokenEncoder_Encode(t *testing.T) {
	encoder := NewSha512TokenEncoder()

	token := "sample payload"
	encoded := encoder.Encode(token)

	// SHA512 哈希应该是 128 个十六进制字符 (512 bits / 4 = 128)
	if len(encoded) != 128 {
		t.Errorf("Encoded token length = %d, want 128", len(encoded))
	}

	// 编码后不应该与原始token相同
	if encoded == token {
		t.Error("Encoded token should not equal raw token")
	}

	// 确定性：同一token多次编码应该产生相同的哈希
	encoded2 := encoder.Encode(token)
	if encoded != encoded2 {
		t.Error("Same token should produce the same hash (deterministic)")
	}
}

func TestSha512TokenEncoder_Encode_DifferentTokens(t *testing.T) {
	encoder := NewSha512TokenEncoder()

	token1 := "api-key-1"
	token2 := "api-key-2"

	encoded1 := encoder.Encode(token1)
	encoded2 := encoder.Encode(token2)

	if encoded1 == encoded2 {
		t.Error("Different tokens should produce different hashes")
	}
}

func TestSha512TokenEncoder_Encode_EmptyToken(t *testing.T) {
	encoder := NewSha512TokenEncoder()

	encoded := encoder.Encode("")

	// 空token也应该能够被编码
	if len(encoded) != 128 {
		t.Errorf("Encoded empty token length = %d, want 128", len(encoded))
	}

	// 验证是正确的空字符串SHA512
	// SHA512 of "" = cf83e1357eefb8bdf1542850d66d8007d620e4050b5715dc83f4a921d36ce9ce47d0d13c5d85f2b0ff8318d2877eec2f63b931bd47417a81a538327af927da3e
	expectedPrefix := "cf83e1357eefb8bd"
	if encoded[:16] != expectedPrefix {
		t.Errorf("Encoded empty token should start with %s, got %s", expectedPrefix, encoded[:16])
	}
}
