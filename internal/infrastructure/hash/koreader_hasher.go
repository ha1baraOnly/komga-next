package hash

import (
	"crypto/md5"
	"encoding/hex"
	"io"
	"os"
)

// KoreaderHasher KOReader 专用哈希计算器。
//
// 忠实还原 KOReader util.partialMD5 采样算法（客户端权威实现）：
// https://github.com/koreader/koreader/blob/master/frontend/util.lua
//
// 采样偏移序列为 lshift(1024, 2*i)，i ∈ [-1, 10]。
// 在 LuaJIT 与 JVM 语义下 i=-1 均收敛为偏移 0，故实际偏移为：
// 0, 1024, 4096, 16384, ..., 1024*4^10 (1073741824)。
// 每个偏移最多读取 1024 字节，按实际读到的字节数更新哈希；
// 读到 EOF（0 字节）即停止后续采样。
//
// 注意：上游 Komga 1.28.0 的 Kotlin 实现存在偏差——无论实际读到多少字节
// 都按整个 1024 字节 buffer 更新哈希（尾部为前一次采样的陈旧数据），
// 当文件末端最后一次采样为部分读取时与 KOReader 客户端哈希不一致。
// 本实现以客户端为准，不复制该偏差。
type KoreaderHasher struct{}

// NewKoreaderHasher 创建 KOReader 哈希计算器
func NewKoreaderHasher() *KoreaderHasher {
	return &KoreaderHasher{}
}

// koreaderSampleSize 每次采样字节数
const koreaderSampleSize = 1024

// koreaderSampleOffsets 采样偏移序列（1024 << 2i, i ∈ [0, 10]），首个元素 0 对应 i=-1
var koreaderSampleOffsets = func() []int64 {
	offsets := make([]int64, 0, 12)
	offsets = append(offsets, 0)
	for i := 0; i <= 10; i++ {
		offsets = append(offsets, int64(1024)<<(2*uint(i)))
	}
	return offsets
}()

// ComputeBookHash 计算书籍文件的 KOReader partial MD5 哈希。
// 返回 32 位小写十六进制字符串，与 KOReader 客户端对同一文件的计算结果一致。
func (h *KoreaderHasher) ComputeBookHash(filePath string) (string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer file.Close()

	digest := md5.New()
	buffer := make([]byte, koreaderSampleSize)

	for _, offset := range koreaderSampleOffsets {
		if _, err := file.Seek(offset, io.SeekStart); err != nil {
			return "", err
		}
		// Lua 的 file:read(size) 对普通文件会尽量读满 size，只有 EOF 才返回短样本。
		// Go 的 Read 契约允许非 EOF 短读，因此这里用 ReadFull 对齐客户端语义。
		n, err := io.ReadFull(file, buffer)
		if n > 0 {
			digest.Write(buffer[:n])
		}
		if n == 0 || err == io.EOF || err == io.ErrUnexpectedEOF {
			// 到达 EOF：KOReader 在首次空读时停止采样
			break
		}
		if err != nil {
			return "", err
		}
	}

	return hex.EncodeToString(digest.Sum(nil)), nil
}
