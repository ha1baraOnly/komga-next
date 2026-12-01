package utils

import (
	"sync"
	"time"
)

// TSID 时间排序的唯一ID
// 格式: 高42位为时间戳(毫秒), 低22位为序列号和节点ID
type TSID int64

// TSIDGenerator TSID 生成器
type TSIDGenerator struct {
	mu        sync.Mutex
	nodeID    int64
	sequence  int64
	lastTime  int64
	epoch     int64
	nodeBits  uint
	seqBits   uint
	nodeShift uint
	timeShift uint
	nodeMax   int64
	seqMax    int64
}

const (
	// 默认纪元: 2020-01-01 00:00:00 UTC
	defaultEpoch = 1577836800000

	// 默认节点位数
	defaultNodeBits = 10

	// 默认序列号位数
	defaultSeqBits = 12
)

// NewTSIDGenerator 创建新的 TSID 生成器
func NewTSIDGenerator(nodeID int64) *TSIDGenerator {
	return NewTSIDGeneratorWithConfig(nodeID, defaultNodeBits, defaultSeqBits, defaultEpoch)
}

// NewTSIDGeneratorWithConfig 创建带配置的 TSID 生成器
func NewTSIDGeneratorWithConfig(nodeID int64, nodeBits, seqBits uint, epoch int64) *TSIDGenerator {
	nodeMax := int64(1<<nodeBits - 1)
	if nodeID < 0 || nodeID > nodeMax {
		nodeID = 0
	}

	return &TSIDGenerator{
		nodeID:    nodeID,
		epoch:     epoch,
		nodeBits:  nodeBits,
		seqBits:   seqBits,
		nodeShift: seqBits,
		timeShift: nodeBits + seqBits,
		nodeMax:   nodeMax,
		seqMax:    int64(1<<seqBits - 1),
	}
}

// Generate 生成新的 TSID
func (g *TSIDGenerator) Generate() TSID {
	g.mu.Lock()
	defer g.mu.Unlock()

	now := time.Now().UnixMilli() - g.epoch

	if now == g.lastTime {
		g.sequence = (g.sequence + 1) & g.seqMax
		if g.sequence == 0 {
			// 序列号溢出，等待下一毫秒
			for now <= g.lastTime {
				now = time.Now().UnixMilli() - g.epoch
			}
		}
	} else {
		g.sequence = 0
	}

	g.lastTime = now

	id := (now << g.timeShift) | (g.nodeID << g.nodeShift) | g.sequence
	return TSID(id)
}

// Int64 返回 TSID 的 int64 值
func (t TSID) Int64() int64 {
	return int64(t)
}

// String 返回 TSID 的字符串表示
func (t TSID) String() string {
	return encodeBase32(int64(t))
}

// Time 返回 TSID 中的时间戳
func (t TSID) Time() time.Time {
	// 默认配置下，时间戳在高42位
	timestamp := (int64(t) >> (defaultNodeBits + defaultSeqBits)) + defaultEpoch
	return time.UnixMilli(timestamp)
}

// base32 编码字符集 (Crockford's Base32)
const base32Alphabet = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"

func encodeBase32(n int64) string {
	if n == 0 {
		return "0"
	}

	buf := make([]byte, 13) // 64 bits / 5 bits per char ≈ 13 chars max
	i := len(buf)

	for n > 0 {
		i--
		buf[i] = base32Alphabet[n&31]
		n >>= 5
	}

	return string(buf[i:])
}

// 全局默认生成器
var defaultGenerator = NewTSIDGenerator(0)

// GenerateTSID 使用默认生成器生成 TSID
func GenerateTSID() TSID {
	return defaultGenerator.Generate()
}

// SetDefaultGenerator 设置默认生成器
func SetDefaultGenerator(nodeID int64) {
	defaultGenerator = NewTSIDGenerator(nodeID)
}
