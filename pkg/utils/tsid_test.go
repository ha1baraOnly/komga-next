package utils

import (
	"sync"
	"testing"
	"time"
)

func TestNewTSIDGenerator(t *testing.T) {
	gen := NewTSIDGenerator(1)
	if gen == nil {
		t.Fatal("NewTSIDGenerator() returned nil")
	}
	if gen.nodeID != 1 {
		t.Errorf("nodeID = %d, want 1", gen.nodeID)
	}
}

func TestNewTSIDGeneratorWithConfig_InvalidNodeID(t *testing.T) {
	// 节点ID超出范围应该被重置为0
	gen := NewTSIDGeneratorWithConfig(9999, 10, 12, defaultEpoch)
	if gen.nodeID != 0 {
		t.Errorf("nodeID = %d, want 0 for out-of-range value", gen.nodeID)
	}

	gen = NewTSIDGeneratorWithConfig(-1, 10, 12, defaultEpoch)
	if gen.nodeID != 0 {
		t.Errorf("nodeID = %d, want 0 for negative value", gen.nodeID)
	}
}

func TestTSIDGenerator_Generate(t *testing.T) {
	gen := NewTSIDGenerator(1)

	id1 := gen.Generate()
	id2 := gen.Generate()

	// ID应该是正数
	if id1.Int64() <= 0 {
		t.Errorf("TSID should be positive, got %d", id1.Int64())
	}

	// 连续生成的ID应该递增
	if id2.Int64() <= id1.Int64() {
		t.Errorf("TSID should be increasing, got id1=%d, id2=%d", id1.Int64(), id2.Int64())
	}
}

func TestTSIDGenerator_Generate_Uniqueness(t *testing.T) {
	gen := NewTSIDGenerator(1)
	ids := make(map[TSID]bool)
	count := 10000

	for i := 0; i < count; i++ {
		id := gen.Generate()
		if ids[id] {
			t.Fatalf("Duplicate TSID found: %d", id.Int64())
		}
		ids[id] = true
	}
}

func TestTSIDGenerator_Generate_Concurrent(t *testing.T) {
	gen := NewTSIDGenerator(1)
	ids := sync.Map{}
	var wg sync.WaitGroup
	goroutines := 10
	idsPerGoroutine := 1000

	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < idsPerGoroutine; j++ {
				id := gen.Generate()
				if _, loaded := ids.LoadOrStore(id, true); loaded {
					t.Errorf("Duplicate TSID found in concurrent test: %d", id.Int64())
				}
			}
		}()
	}

	wg.Wait()

	// 验证生成的ID数量
	count := 0
	ids.Range(func(_, _ interface{}) bool {
		count++
		return true
	})

	expected := goroutines * idsPerGoroutine
	if count != expected {
		t.Errorf("Expected %d unique IDs, got %d", expected, count)
	}
}

func TestTSID_Time(t *testing.T) {
	gen := NewTSIDGenerator(1)
	beforeGen := time.Now()
	id := gen.Generate()
	afterGen := time.Now()

	idTime := id.Time()

	// ID中的时间应该在生成前后的时间范围内
	if idTime.Before(beforeGen.Add(-time.Second)) || idTime.After(afterGen.Add(time.Second)) {
		t.Errorf("TSID time %v should be between %v and %v", idTime, beforeGen, afterGen)
	}
}

func TestTSID_String(t *testing.T) {
	gen := NewTSIDGenerator(1)
	id := gen.Generate()

	str := id.String()

	// 字符串不应该为空
	if str == "" {
		t.Error("TSID.String() should not be empty")
	}

	// 字符串应该只包含 base32 字符
	for _, c := range str {
		if !isBase32Char(c) {
			t.Errorf("Invalid character in TSID string: %c", c)
		}
	}
}

func isBase32Char(c rune) bool {
	for _, b := range base32Alphabet {
		if c == b {
			return true
		}
	}
	return false
}

func TestGenerateTSID(t *testing.T) {
	id1 := GenerateTSID()
	id2 := GenerateTSID()

	if id1 == id2 {
		t.Error("GenerateTSID() should return unique IDs")
	}

	if id2.Int64() <= id1.Int64() {
		t.Error("GenerateTSID() should return increasing IDs")
	}
}

func TestSetDefaultGenerator(t *testing.T) {
	SetDefaultGenerator(5)

	// 验证新的生成器可以工作
	id := GenerateTSID()
	if id.Int64() <= 0 {
		t.Error("GenerateTSID() with new generator should work")
	}

	// 恢复默认
	SetDefaultGenerator(0)
}

func BenchmarkTSIDGenerate(b *testing.B) {
	gen := NewTSIDGenerator(1)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		gen.Generate()
	}
}

func BenchmarkTSIDGenerateConcurrent(b *testing.B) {
	gen := NewTSIDGenerator(1)
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			gen.Generate()
		}
	})
}
