package hash

import (
	"crypto/md5"
	"crypto/sha256"
	"encoding/hex"
	"hash"
	"io"
	"os"
)

// HashType 哈希类型
type HashType string

const (
	HashTypeMD5    HashType = "MD5"
	HashTypeSHA256 HashType = "SHA256"
)

// Hasher 哈希计算器
type Hasher struct {
	hashType HashType
}

// NewHasher 创建哈希计算器
func NewHasher(hashType HashType) *Hasher {
	return &Hasher{hashType: hashType}
}

// HashFile 计算文件哈希
func (h *Hasher) HashFile(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()

	return h.HashReader(file)
}

// HashReader 计算 Reader 的哈希
func (h *Hasher) HashReader(r io.Reader) (string, error) {
	hasher := h.newHash()

	if _, err := io.Copy(hasher, r); err != nil {
		return "", err
	}

	return hex.EncodeToString(hasher.Sum(nil)), nil
}

// HashBytes 计算字节数组的哈希
func (h *Hasher) HashBytes(data []byte) string {
	hasher := h.newHash()
	hasher.Write(data)
	return hex.EncodeToString(hasher.Sum(nil))
}

// newHash 创建哈希实例
func (h *Hasher) newHash() hash.Hash {
	switch h.hashType {
	case HashTypeSHA256:
		return sha256.New()
	default:
		return md5.New()
	}
}

// QuickHash 快速哈希（只读取文件开头、中间、结尾部分）
func (h *Hasher) QuickHash(path string, sampleSize int64) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		return "", err
	}

	fileSize := info.Size()
	if fileSize <= sampleSize*3 {
		// 文件足够小，读取全部内容
		return h.HashFile(path)
	}

	hasher := h.newHash()
	buf := make([]byte, sampleSize)

	// 读取开头
	if _, err := io.ReadFull(file, buf); err != nil {
		return "", err
	}
	hasher.Write(buf)

	// 读取中间
	midOffset := (fileSize - sampleSize) / 2
	if _, err := file.Seek(midOffset, io.SeekStart); err != nil {
		return "", err
	}
	if _, err := io.ReadFull(file, buf); err != nil {
		return "", err
	}
	hasher.Write(buf)

	// 读取结尾
	if _, err := file.Seek(-sampleSize, io.SeekEnd); err != nil {
		return "", err
	}
	if _, err := io.ReadFull(file, buf); err != nil {
		return "", err
	}
	hasher.Write(buf)

	return hex.EncodeToString(hasher.Sum(nil)), nil
}

// MD5 快捷方法 - 计算 MD5 哈希
func MD5(data []byte) string {
	hasher := md5.New()
	hasher.Write(data)
	return hex.EncodeToString(hasher.Sum(nil))
}

// SHA256 快捷方法 - 计算 SHA256 哈希
func SHA256(data []byte) string {
	hasher := sha256.New()
	hasher.Write(data)
	return hex.EncodeToString(hasher.Sum(nil))
}

// MD5File 快捷方法 - 计算文件 MD5 哈希
func MD5File(path string) (string, error) {
	return NewHasher(HashTypeMD5).HashFile(path)
}

// SHA256File 快捷方法 - 计算文件 SHA256 哈希
func SHA256File(path string) (string, error) {
	return NewHasher(HashTypeSHA256).HashFile(path)
}
