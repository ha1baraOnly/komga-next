package hash

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// patternBytes 生成确定性测试内容，与 Python 参考实现 bytes(i % 251) 一致
func patternBytes(n int) []byte {
	out := make([]byte, n)
	for i := range out {
		out[i] = byte(i % 251)
	}
	return out
}

// luaJITPartialMD5Reference independently models KOReader util.partialMD5:
// bit.lshift masks the shift count to 5 bits and returns a 32-bit result.
// Source: https://github.com/koreader/koreader/blob/master/frontend/util.lua
func luaJITPartialMD5Reference(content []byte) string {
	digest := md5.New()
	for i := -1; i <= 10; i++ {
		shift := uint((2 * i) & 0x1f)
		offset := uint32(1024) << shift
		start := int(offset)
		if start >= len(content) {
			break
		}
		end := start + 1024
		if end > len(content) {
			end = len(content)
		}
		_, _ = digest.Write(content[start:end])
	}
	return hex.EncodeToString(digest.Sum(nil))
}

func TestKoreaderHasher_MatchesLuaJITReferenceAcrossBoundarySizes(t *testing.T) {
	sizes := []int{0, 1, 1023, 1024, 1025, 2047, 2048, 4095, 4096, 4097, 16383, 16384, 16385, 65535, 65536, 65537, 1 << 20, 1500000}
	hasher := NewKoreaderHasher()
	for _, size := range sizes {
		t.Run(fmt.Sprintf("size_%d", size), func(t *testing.T) {
			content := patternBytes(size)
			want := luaJITPartialMD5Reference(content)
			path := filepath.Join(t.TempDir(), "book.bin")
			require.NoError(t, os.WriteFile(path, content, 0o644))
			got, err := hasher.ComputeBookHash(path)
			require.NoError(t, err)
			assert.Equal(t, want, got, "must match KOReader LuaJIT bit.lshift + file:read semantics")
		})
	}
}

// TestKoreaderHasher_PartialMD5KnownAnswers 按 KOReader util.partialMD5 语义
// 的 Python 参考实现生成已知答案向量，验证 Go 实现与客户端算法逐字节一致。
func TestKoreaderHasher_PartialMD5KnownAnswers(t *testing.T) {
	cases := []struct {
		name    string
		content []byte
		want    string
	}{
		{"empty", []byte{}, "d41d8cd98f00b204e9800998ecf8427e"},
		{"tiny", []byte("small file content"), "5d056ffb485d35ad11f67e8e20d9f82c"},
		{"exact_1024", patternBytes(1024), "9ee0a0e0c0bc0f1ff29d663d1fdf0743"},
		{"unaligned_5037", patternBytes(5037), "1622b0ef7a863da1d0af6ceb2dc255d6"},
		{"sampling_100k", patternBytes(100000), "f34024643c82aec13b2fd5eb2842658a"},
		{"large_1_5m", patternBytes(1500000), "da96d9df9e3ed2a4e922f3641ba40600"},
	}

	h := NewKoreaderHasher()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "book.bin")
			require.NoError(t, os.WriteFile(path, tc.content, 0o644))
			got, err := h.ComputeBookHash(path)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}

// TestKoreaderHasher_PartialReadMatchesClientExactly 验证关键语义：
// 末端部分采样只哈希实际读到的字节（而非补齐 1024），
// 这是与上游 Kotlin 实现偏差点，也是客户端兼容的关键。
func TestKoreaderHasher_PartialReadMatchesClientExactly(t *testing.T) {
	h := NewKoreaderHasher()

	// 5037 字节：偏移 4096 处只能读到 941 字节（部分采样）
	// 若错误地按整 1024 字节哈希（上游 Kotlin 行为），结果必然不同
	path := filepath.Join(t.TempDir(), "partial.bin")
	require.NoError(t, os.WriteFile(path, patternBytes(5037), 0o644))

	got, err := h.ComputeBookHash(path)
	require.NoError(t, err)
	require.Equal(t, "1622b0ef7a863da1d0af6ceb2dc255d6", got,
		"末端部分采样必须按实际字节数哈希才能匹配 KOReader 客户端")
}

func TestKoreaderHasher_DeterministicAndDistinct(t *testing.T) {
	h := NewKoreaderHasher()
	dir := t.TempDir()

	// 差异必须落在采样区内：KOReader 稀疏采样设计上不覆盖
	// 偏移间隙（如 [2048, 4096)），落在间隙内的差异哈希相同属于算法特性
	// （容忍 PDF 批注追加），此处翻转首字节保证差异被采样
	contentA := patternBytes(2048)
	contentB := patternBytes(2048)
	contentB[0] ^= 0xFF
	pathA := filepath.Join(dir, "a.bin")
	pathB := filepath.Join(dir, "b.bin")
	require.NoError(t, os.WriteFile(pathA, contentA, 0o644))
	require.NoError(t, os.WriteFile(pathB, contentB, 0o644))

	hashA1, err := h.ComputeBookHash(pathA)
	require.NoError(t, err)
	hashA2, err := h.ComputeBookHash(pathA)
	require.NoError(t, err)
	require.Equal(t, hashA1, hashA2, "同一文件哈希必须确定")

	hashB, err := h.ComputeBookHash(pathB)
	require.NoError(t, err)
	require.NotEqual(t, hashA1, hashB, "不同内容应产生不同哈希")
	require.Len(t, hashA1, 32)
}

func TestKoreaderHasher_MissingFile(t *testing.T) {
	h := NewKoreaderHasher()
	_, err := h.ComputeBookHash(filepath.Join(t.TempDir(), "missing.bin"))
	require.Error(t, err)
}
