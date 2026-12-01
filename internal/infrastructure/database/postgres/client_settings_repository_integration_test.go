package postgres

import (
	"context"
	"testing"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	dbinfra "github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/stretchr/testify/require"
)

func TestClientSettingsRepository_SubsetDeletionPreservesScopesIntegration(t *testing.T) {
	db := setupPostgresTestDB(t)
	truncateTables(t, db, dbinfra.TableClientSettingsGlobal, dbinfra.TableClientSettingsUser)
	ctx := context.Background()
	repo := NewClientSettingsRepository(db.DB)
	require.NoError(t, repo.SaveGlobal(ctx, "webui.theme", "global-theme", false))
	require.NoError(t, repo.SaveGlobal(ctx, "webui.language", "global-language", true))
	for _, userID := range []string{"reader", "other"} {
		require.NoError(t, repo.SaveForUser(ctx, userID, "webui.theme", userID+"-theme"))
		require.NoError(t, repo.SaveForUser(ctx, userID, "webui.language", userID+"-language"))
	}

	globalBefore, err := repo.FindAllGlobal(ctx, false)
	require.NoError(t, err)
	readerBefore, err := repo.FindAllUser(ctx, "reader")
	require.NoError(t, err)
	otherBefore, err := repo.FindAllUser(ctx, "other")
	require.NoError(t, err)

	require.NoError(t, repo.DeleteGlobalByKeys(ctx, []string{}))
	require.NoError(t, repo.DeleteByUserIDAndKeys(ctx, "reader", []string{}))
	global, err := repo.FindAllGlobal(ctx, false)
	require.NoError(t, err)
	require.Equal(t, globalBefore, global)
	reader, err := repo.FindAllUser(ctx, "reader")
	require.NoError(t, err)
	require.Equal(t, readerBefore, reader)

	keys := []string{"webui.theme", "webui.theme", "webui.missing"}
	require.NoError(t, repo.DeleteGlobalByKeys(ctx, keys))
	global, err = repo.FindAllGlobal(ctx, false)
	require.NoError(t, err)
	require.Equal(t, map[string]model.ClientSettingDto{"webui.language": globalBefore["webui.language"]}, global)
	reader, err = repo.FindAllUser(ctx, "reader")
	require.NoError(t, err)
	require.Equal(t, readerBefore, reader)
	other, err := repo.FindAllUser(ctx, "other")
	require.NoError(t, err)
	require.Equal(t, otherBefore, other)

	require.NoError(t, repo.DeleteByUserIDAndKeys(ctx, "reader", keys))
	reader, err = repo.FindAllUser(ctx, "reader")
	require.NoError(t, err)
	require.Equal(t, map[string]model.ClientSettingDto{"webui.language": readerBefore["webui.language"]}, reader)
	other, err = repo.FindAllUser(ctx, "other")
	require.NoError(t, err)
	require.Equal(t, otherBefore, other)
	global, err = repo.FindAllGlobal(ctx, false)
	require.NoError(t, err)
	require.Equal(t, map[string]model.ClientSettingDto{"webui.language": globalBefore["webui.language"]}, global)
}
