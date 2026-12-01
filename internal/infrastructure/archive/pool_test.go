package archive

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestArchiverPool_Get(t *testing.T) {
	testFile := createPoolTestZip(t)

	pool := NewArchiverPool(30 * time.Second)
	defer pool.Close()

	ctx := context.Background()

	// 首次获取
	archiver1, return1, err := pool.Get(ctx, testFile)
	require.NoError(t, err)
	require.NotNil(t, archiver1)

	// 再次获取应该返回同一个实例
	archiver2, return2, err := pool.Get(ctx, testFile)
	require.NoError(t, err)
	assert.Equal(t, archiver1, archiver2)

	// 归还引用
	require.NoError(t, return1())
	require.NoError(t, return2())
}

func TestArchiverPool_TTL(t *testing.T) {
	testFile := createPoolTestZip(t)

	pool := NewArchiverPool(100 * time.Millisecond)
	defer pool.Close()

	ctx := context.Background()

	// 获取archiver
	_, returnArchiver, err := pool.Get(ctx, testFile)
	require.NoError(t, err)

	// 验证在池中
	pool.mu.RLock()
	assert.Len(t, pool.pool, 1)
	pool.mu.RUnlock()

	// 借用中，不应被清理
	time.Sleep(200 * time.Millisecond)
	pool.mu.RLock()
	assert.Len(t, pool.pool, 1)
	pool.mu.RUnlock()

	// 归还后等待 TTL 过期
	require.NoError(t, returnArchiver())
	assert.Eventually(t, func() bool {
		pool.mu.RLock()
		defer pool.mu.RUnlock()
		return len(pool.pool) == 0
	}, 2*time.Second, 10*time.Millisecond, "idle archive should be evicted after TTL")
}

func TestArchiverPool_Close(t *testing.T) {
	testFile := createPoolTestZip(t)

	pool := NewArchiverPool(30 * time.Second)

	ctx := context.Background()

	_, returnArchiver, err := pool.Get(ctx, testFile)
	require.NoError(t, err)
	require.NoError(t, returnArchiver())

	// 关闭池
	err = pool.Close()
	require.NoError(t, err)

	// 验证池已清空
	pool.mu.RLock()
	assert.Len(t, pool.pool, 0)
	pool.mu.RUnlock()
}

func createPoolTestZip(t testing.TB) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.zip")
	writeZipArchive(t, path, map[string][]byte{"page.png": encodePNG(t, 48, 48)})
	return path
}
