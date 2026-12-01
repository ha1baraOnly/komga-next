package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	db "github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/jmoiron/sqlx"
)

// UserRepositoryImpl 用户仓库实现
type UserRepositoryImpl struct {
	database *sqlx.DB
}

// NewUserRepository 创建用户仓库实例
func NewUserRepository(database *sqlx.DB) repository.UserRepository {
	return &UserRepositoryImpl{database: database}
}

func (r *UserRepositoryImpl) Create(ctx context.Context, user *model.KomgaUser) error {
	query := `INSERT INTO ` + db.TableUser + ` (
		` + db.ColID + `, ` + db.ColUserEmail + `, ` + db.ColUserPassword + `,
		` + db.ColUserRoles + `, ` + db.ColUserSharedAllLibraries + `, ` + db.ColUserSharedLibraryIDs + `,
		` + db.ColUserAgeRestriction + `, ` + db.ColUserLabelsAllow + `, ` + db.ColUserLabelsExclude + `,
		` + db.ColCreatedAt + `, ` + db.ColUpdatedAt + `) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`
	_, err := r.database.ExecContext(ctx, query,
		user.ID, user.Email, user.Password,
		user.Roles, user.SharedAllLibraries, user.SharedLibraryIDs,
		user.AgeRestriction, user.LabelsAllow, user.LabelsExclude,
		user.CreatedAt, user.UpdatedAt)
	return err
}

func (r *UserRepositoryImpl) Upsert(ctx context.Context, user *model.KomgaUser) error {
	query := `INSERT INTO ` + db.TableUser + ` (
		` + db.ColID + `, ` + db.ColUserEmail + `, ` + db.ColUserPassword + `,
		` + db.ColUserRoles + `, ` + db.ColUserSharedAllLibraries + `, ` + db.ColUserSharedLibraryIDs + `,
		` + db.ColUserAgeRestriction + `, ` + db.ColUserLabelsAllow + `, ` + db.ColUserLabelsExclude + `,
		` + db.ColCreatedAt + `, ` + db.ColUpdatedAt + `) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
	ON CONFLICT (` + db.ColID + `) DO UPDATE SET
		` + db.ColUserEmail + ` = EXCLUDED.` + db.ColUserEmail + `,
		` + db.ColUserPassword + ` = EXCLUDED.` + db.ColUserPassword + `,
		` + db.ColUserRoles + ` = EXCLUDED.` + db.ColUserRoles + `,
		` + db.ColUserSharedAllLibraries + ` = EXCLUDED.` + db.ColUserSharedAllLibraries + `,
		` + db.ColUserSharedLibraryIDs + ` = EXCLUDED.` + db.ColUserSharedLibraryIDs + `,
		` + db.ColUserAgeRestriction + ` = EXCLUDED.` + db.ColUserAgeRestriction + `,
		` + db.ColUserLabelsAllow + ` = EXCLUDED.` + db.ColUserLabelsAllow + `,
		` + db.ColUserLabelsExclude + ` = EXCLUDED.` + db.ColUserLabelsExclude + `,
		` + db.ColUpdatedAt + ` = EXCLUDED.` + db.ColUpdatedAt + ``
	_, err := r.database.ExecContext(ctx, query,
		user.ID, user.Email, user.Password,
		user.Roles, user.SharedAllLibraries, user.SharedLibraryIDs,
		user.AgeRestriction, user.LabelsAllow, user.LabelsExclude,
		user.CreatedAt, user.UpdatedAt)
	return err
}

func (r *UserRepositoryImpl) Update(ctx context.Context, user *model.KomgaUser) error {
	query := `UPDATE ` + db.TableUser + ` SET
		` + db.ColUserEmail + ` = $1, ` + db.ColUserPassword + ` = $2,
		` + db.ColUserRoles + ` = $3, ` + db.ColUserSharedAllLibraries + ` = $4,
		` + db.ColUserSharedLibraryIDs + ` = $5, ` + db.ColUserAgeRestriction + ` = $6,
		` + db.ColUserLabelsAllow + ` = $7, ` + db.ColUserLabelsExclude + ` = $8,
		` + db.ColUpdatedAt + ` = $9
	WHERE ` + db.ColID + ` = $10`
	_, err := r.database.ExecContext(ctx, query,
		user.Email, user.Password,
		user.Roles, user.SharedAllLibraries,
		user.SharedLibraryIDs, user.AgeRestriction,
		user.LabelsAllow, user.LabelsExclude,
		user.UpdatedAt, user.ID)
	return err
}

// UpdatePasswordAndIncrementAuthVersion atomically changes a password and increments
// the per-user JWT revocation counter in the existing server_settings key/value store.
func (r *UserRepositoryImpl) UpdatePasswordAndIncrementAuthVersion(ctx context.Context, id, password string, updatedAt time.Time) error {
	tx, err := r.database.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	update := `UPDATE ` + db.TableUser + ` SET ` + db.ColUserPassword + ` = $1, ` + db.ColUpdatedAt + ` = $2 WHERE ` + db.ColID + ` = $3`
	result, err := tx.ExecContext(ctx, update, password, updatedAt, id)
	if err != nil {
		return err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return model.ErrUserNotFound
	}
	key := authVersionSettingKey(id)
	upsert := `INSERT INTO ` + db.TableServerSettings + ` (` + db.ColServerSettingsKey + `, ` + db.ColServerSettingsValue + `) VALUES ($1, $2) ON CONFLICT (` + db.ColServerSettingsKey + `) DO UPDATE SET ` + db.ColServerSettingsValue + ` = CASE WHEN ` + db.TableServerSettings + `.` + db.ColServerSettingsValue + ` ~ $3 THEN (` + db.TableServerSettings + `.` + db.ColServerSettingsValue + `::bigint + 1)::text ELSE $2 END`
	if _, err := tx.ExecContext(ctx, upsert, key, "1", `^[0-9]+$`); err != nil {
		return err
	}
	return tx.Commit()
}

func authVersionSettingKey(userID string) string { return "auth.user." + userID }

func (r *UserRepositoryImpl) Delete(ctx context.Context, id string) error {
	query := `DELETE FROM ` + db.TableUser + ` WHERE ` + db.ColID + ` = $1`
	_, err := r.database.ExecContext(ctx, query, id)
	return err
}

// FindAuthVersion reads the persisted revocation counter. The user join ensures
// deleted accounts cannot continue authenticating with an otherwise valid JWT.
func (r *UserRepositoryImpl) FindAuthVersion(ctx context.Context, id string) (int, error) {
	var version int
	query := `SELECT COALESCE((SELECT ` + db.ColServerSettingsValue + `::integer FROM ` + db.TableServerSettings + ` WHERE ` + db.ColServerSettingsKey + ` = $1), 0) FROM ` + db.TableUser + ` WHERE ` + db.ColID + ` = $2`
	err := r.database.GetContext(ctx, &version, query, authVersionSettingKey(id), id)
	if err == sql.ErrNoRows {
		return 0, model.ErrUserNotFound
	}
	return version, err
}

func (r *UserRepositoryImpl) FindByID(ctx context.Context, id string) (*model.KomgaUser, error) {
	var user model.KomgaUser
	query := `SELECT * FROM ` + db.TableUser + ` WHERE ` + db.ColID + ` = $1`
	err := r.database.GetContext(ctx, &user, query, id)
	if err == sql.ErrNoRows {
		return nil, model.ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *UserRepositoryImpl) FindByEmail(ctx context.Context, email string) (*model.KomgaUser, error) {
	var user model.KomgaUser
	query := `SELECT * FROM ` + db.TableUser + ` WHERE ` + db.ColUserEmail + ` = $1`
	err := r.database.GetContext(ctx, &user, query, email)
	if err == sql.ErrNoRows {
		return nil, model.ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}
	return &user, nil
}

func (r *UserRepositoryImpl) FindAll(ctx context.Context) ([]*model.KomgaUser, error) {
	var users []*model.KomgaUser
	query := `SELECT * FROM ` + db.TableUser + ` ORDER BY ` + db.ColUserEmail
	err := r.database.SelectContext(ctx, &users, query)
	return users, err
}

func (r *UserRepositoryImpl) ExistsByEmail(ctx context.Context, email string) (bool, error) {
	var count int
	query := `SELECT COUNT(*) FROM ` + db.TableUser + ` WHERE ` + db.ColUserEmail + ` = $1`
	err := r.database.GetContext(ctx, &count, query, email)
	return count > 0, err
}

func (r *UserRepositoryImpl) Count(ctx context.Context) (int64, error) {
	var count int64
	query := `SELECT COUNT(*) FROM ` + db.TableUser
	err := r.database.GetContext(ctx, &count, query)
	return count, err
}

// ReadProgressRepositoryImpl 阅读进度仓库实现
type ReadProgressRepositoryImpl struct {
	database *sqlx.DB
}

// NewReadProgressRepository 创建阅读进度仓库实例
func NewReadProgressRepository(database *sqlx.DB) repository.ReadProgressRepository {
	return &ReadProgressRepositoryImpl{database: database}
}

func (r *ReadProgressRepositoryImpl) Upsert(ctx context.Context, progress *model.ReadProgress) error {
	_, err := r.upsert(ctx, progress, false)
	return err
}

func (r *ReadProgressRepositoryImpl) UpsertIfNewer(ctx context.Context, progress *model.ReadProgress) (bool, error) {
	return r.upsert(ctx, progress, true)
}

func (r *ReadProgressRepositoryImpl) upsert(ctx context.Context, progress *model.ReadProgress, rejectStale bool) (bool, error) {
	applied := false
	err := r.withProgressState(ctx, progress.BookID, progress.UserID, false, func(tx *sqlx.Tx, state progressStateRow) error {
		if rejectStale && state.Modified.Valid {
			var exists bool
			if err := tx.GetContext(ctx, &exists, `SELECT EXISTS (SELECT 1 FROM read_progress WHERE book_id = $1 AND user_id = $2)`, progress.BookID, progress.UserID); err != nil {
				return err
			}
			if !exists && progress.UpdatedAt.Before(state.Modified.Time) {
				return nil
			}
		}
		comparison := ""
		if rejectStale {
			comparison = `read_progress.updated_at IS NULL OR read_progress.updated_at <= EXCLUDED.updated_at`
		}
		var err error
		applied, err = writeProgress(ctx, tx, progress, comparison)
		if err != nil || !applied {
			return err
		}
		_, err = advanceProgressState(ctx, tx, progress.BookID, progress.UserID, progress.ReadDate, "", "", nil)
		return err
	})
	return applied && err == nil, err
}

func writeProgress(ctx context.Context, tx *sqlx.Tx, progress *model.ReadProgress, comparison string) (bool, error) {
	query := `INSERT INTO ` + db.TableReadProgress + ` (
		` + db.ColBookID + `, ` + db.ColUserID + `, ` + db.ColReadProgressPage + `,
		` + db.ColReadProgressCompleted + `, ` + db.ColReadProgressReadDate + `,
		` + db.ColReadProgressDeviceID + `, ` + db.ColReadProgressDeviceName + `,
		` + db.ColReadProgressLocator + `, ` + db.ColCreatedAt + `, ` + db.ColUpdatedAt +
		`) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	ON CONFLICT (` + db.ColBookID + `, ` + db.ColUserID + `) DO UPDATE SET
		` + db.ColReadProgressPage + ` = EXCLUDED.` + db.ColReadProgressPage + `,
		` + db.ColReadProgressCompleted + ` = EXCLUDED.` + db.ColReadProgressCompleted + `,
		` + db.ColReadProgressReadDate + ` = EXCLUDED.` + db.ColReadProgressReadDate + `,
		` + db.ColReadProgressDeviceID + ` = EXCLUDED.` + db.ColReadProgressDeviceID + `,
		` + db.ColReadProgressDeviceName + ` = EXCLUDED.` + db.ColReadProgressDeviceName + `,
		` + db.ColReadProgressLocator + ` = EXCLUDED.` + db.ColReadProgressLocator + `,
		` + db.ColUpdatedAt + ` = EXCLUDED.` + db.ColUpdatedAt + ``
	if comparison != "" {
		query += ` WHERE ` + comparison
	}
	result, err := tx.ExecContext(ctx, query,
		progress.BookID, progress.UserID, progress.Page,
		progress.Completed, progress.ReadDate,
		progress.DeviceID, progress.DeviceName,
		progress.Locator, progress.CreatedAt, progress.UpdatedAt)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	return rows > 0, err
}

func (r *ReadProgressRepositoryImpl) Delete(ctx context.Context, bookID, userID string) error {
	return r.withProgressState(ctx, bookID, userID, true, func(tx *sqlx.Tx, _ progressStateRow) error {
		return deleteProgressWithState(ctx, tx, bookID, userID)
	})
}

func (r *ReadProgressRepositoryImpl) FindByBookIDAndUserID(ctx context.Context, bookID, userID string) (*model.ReadProgress, error) {
	var progress model.ReadProgress
	query := `SELECT * FROM ` + db.TableReadProgress + ` WHERE ` + db.ColBookID + ` = $1 AND ` + db.ColUserID + ` = $2`
	err := r.database.GetContext(ctx, &progress, query, bookID, userID)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &progress, nil
}

func (r *ReadProgressRepositoryImpl) FindByBookIDsAndUserID(ctx context.Context, bookIDs []string, userID string) ([]*model.ReadProgress, error) {
	if len(bookIDs) == 0 {
		return []*model.ReadProgress{}, nil
	}
	query := `SELECT * FROM ` + db.TableReadProgress + ` WHERE ` + db.ColUserID + ` = $1 AND ` + db.ColBookID + ` = ANY($2::text[])`
	var progresses []*model.ReadProgress
	err := r.database.SelectContext(ctx, &progresses, query, userID, bookIDs)
	if err != nil {
		return nil, err
	}
	return progresses, nil
}

func (r *ReadProgressRepositoryImpl) FindByUserID(ctx context.Context, userID string, page, size int) ([]*model.ReadProgress, int64, error) {
	var total int64
	countQuery := `SELECT COUNT(*) FROM ` + db.TableReadProgress + ` WHERE ` + db.ColUserID + ` = $1`
	err := r.database.GetContext(ctx, &total, countQuery, userID)
	if err != nil {
		return nil, 0, err
	}

	var progresses []*model.ReadProgress
	query := `SELECT * FROM ` + db.TableReadProgress + ` WHERE ` + db.ColUserID + ` = $1 ORDER BY ` + db.ColUpdatedAt + ` DESC LIMIT $2 OFFSET $3`
	err = r.database.SelectContext(ctx, &progresses, query, userID, size, page*size)
	return progresses, total, err
}

func (r *ReadProgressRepositoryImpl) FindBySeriesIDAndUserID(ctx context.Context, seriesID, userID string) ([]*model.ReadProgress, error) {
	var progresses []*model.ReadProgress
	query := `SELECT rp.* FROM ` + db.TableReadProgress + ` rp
		JOIN ` + db.TableBook + ` b ON rp.` + db.ColBookID + ` = b.` + db.ColID + `
		WHERE b.` + db.ColSeriesID + ` = $1 AND rp.` + db.ColUserID + ` = $2`
	err := r.database.SelectContext(ctx, &progresses, query, seriesID, userID)
	return progresses, err
}

func (r *ReadProgressRepositoryImpl) DeleteByBookID(ctx context.Context, bookID string) error {
	return r.deleteProgressKeys(ctx, "book_id = $1", bookID)
}

func (r *ReadProgressRepositoryImpl) DeleteByBookIDs(ctx context.Context, bookIDs []string) error {
	if len(bookIDs) == 0 {
		return nil
	}
	return r.deleteProgressKeys(ctx, "book_id = ANY($1::text[])", bookIDs)
}

func (r *ReadProgressRepositoryImpl) DeleteByUserID(ctx context.Context, userID string) error {
	return r.deleteProgressKeys(ctx, "user_id = $1", userID)
}

// CollectionRepositoryImpl 合集仓库实现
type CollectionRepositoryImpl struct {
	database *sqlx.DB
}

// NewCollectionRepository 创建合集仓库实例
func NewCollectionRepository(database *sqlx.DB) repository.CollectionRepository {
	return &CollectionRepositoryImpl{database: database}
}

func (r *CollectionRepositoryImpl) Create(ctx context.Context, collection *model.SeriesCollection) error {
	query := `INSERT INTO ` + db.TableCollection + ` (
		` + db.ColID + `, ` + db.ColName + `, ` + db.ColCollectionOrdered + `,
		` + db.ColCollectionFiltered + `, ` + db.ColCollectionSeriesIDs + `,
		` + db.ColCreatedAt + `, ` + db.ColUpdatedAt +
		`) VALUES ($1, $2, $3, $4, $5, $6, $7)`
	_, err := r.database.ExecContext(ctx, query,
		collection.ID, collection.Name, collection.Ordered,
		collection.Filtered, collection.SeriesIDs,
		collection.CreatedAt, collection.UpdatedAt)
	return err
}

func (r *CollectionRepositoryImpl) Upsert(ctx context.Context, collection *model.SeriesCollection) error {
	query := `INSERT INTO ` + db.TableCollection + ` (
		` + db.ColID + `, ` + db.ColName + `, ` + db.ColCollectionOrdered + `,
		` + db.ColCollectionFiltered + `, ` + db.ColCollectionSeriesIDs + `,
		` + db.ColCreatedAt + `, ` + db.ColUpdatedAt +
		`) VALUES ($1, $2, $3, $4, $5, $6, $7)
	ON CONFLICT (` + db.ColID + `) DO UPDATE SET
		` + db.ColName + ` = EXCLUDED.` + db.ColName + `,
		` + db.ColCollectionOrdered + ` = EXCLUDED.` + db.ColCollectionOrdered + `,
		` + db.ColCollectionFiltered + ` = EXCLUDED.` + db.ColCollectionFiltered + `,
		` + db.ColCollectionSeriesIDs + ` = EXCLUDED.` + db.ColCollectionSeriesIDs + `,
		` + db.ColUpdatedAt + ` = EXCLUDED.` + db.ColUpdatedAt + ``
	_, err := r.database.ExecContext(ctx, query,
		collection.ID, collection.Name, collection.Ordered,
		collection.Filtered, collection.SeriesIDs,
		collection.CreatedAt, collection.UpdatedAt)
	return err
}

func (r *CollectionRepositoryImpl) Update(ctx context.Context, collection *model.SeriesCollection) error {
	query := `UPDATE ` + db.TableCollection + ` SET
		` + db.ColName + ` = $1, ` + db.ColCollectionOrdered + ` = $2,
		` + db.ColCollectionFiltered + ` = $3, ` + db.ColCollectionSeriesIDs + ` = $4,
		` + db.ColUpdatedAt + ` = $5
	WHERE ` + db.ColID + ` = $6`
	_, err := r.database.ExecContext(ctx, query,
		collection.Name, collection.Ordered,
		collection.Filtered, collection.SeriesIDs,
		collection.UpdatedAt, collection.ID)
	return err
}

func (r *CollectionRepositoryImpl) Delete(ctx context.Context, id string) error {
	query := `DELETE FROM ` + db.TableCollection + ` WHERE ` + db.ColID + ` = $1`
	_, err := r.database.ExecContext(ctx, query, id)
	return err
}

func (r *CollectionRepositoryImpl) FindByID(ctx context.Context, id string) (*model.SeriesCollection, error) {
	var collection model.SeriesCollection
	query := `SELECT * FROM ` + db.TableCollection + ` WHERE ` + db.ColID + ` = $1`
	err := r.database.GetContext(ctx, &collection, query, id)
	if err == sql.ErrNoRows {
		return nil, model.ErrCollectionNotFound
	}
	if err != nil {
		return nil, err
	}
	return &collection, nil
}

func (r *CollectionRepositoryImpl) FindByName(ctx context.Context, name string) (*model.SeriesCollection, error) {
	var collection model.SeriesCollection
	query := `SELECT * FROM ` + db.TableCollection + ` WHERE ` + db.ColName + ` = $1`
	err := r.database.GetContext(ctx, &collection, query, name)
	if err == sql.ErrNoRows {
		return nil, model.ErrCollectionNotFound
	}
	if err != nil {
		return nil, err
	}
	return &collection, nil
}

func (r *CollectionRepositoryImpl) FindAll(ctx context.Context, page, size int, libraryIDs []string) ([]*model.SeriesCollection, int64, error) {
	var total int64
	var countQuery string
	var args []interface{}

	if len(libraryIDs) > 0 {
		placeholders := make([]string, len(libraryIDs))
		for i := range libraryIDs {
			placeholders[i] = "?"
		}
		countQuery = `SELECT COUNT(*) FROM ` + db.TableCollection + ` c
			WHERE EXISTS (
				SELECT 1 FROM ` + db.TableSeries + ` s
				WHERE s.` + db.ColLibraryID + ` IN (` + strings.Join(placeholders, ",") + `)
				AND s.` + db.ColID + ` IN (SELECT jsonb_array_elements_text(` + membershipJSONSQL("c."+db.ColCollectionSeriesIDs) + `))
			)`
		for _, id := range libraryIDs {
			args = append(args, id)
		}
	} else {
		countQuery = `SELECT COUNT(*) FROM ` + db.TableCollection
	}

	countQuery = r.database.Rebind(countQuery)
	err := r.database.GetContext(ctx, &total, countQuery, args...)
	if err != nil {
		return nil, 0, err
	}

	var collections []*model.SeriesCollection
	var selectQuery string
	if len(libraryIDs) > 0 {
		placeholders := make([]string, len(libraryIDs))
		for i := range libraryIDs {
			placeholders[i] = "?"
		}
		selectQuery = `SELECT c.* FROM ` + db.TableCollection + ` c
			WHERE EXISTS (
				SELECT 1 FROM ` + db.TableSeries + ` s
				WHERE s.` + db.ColLibraryID + ` IN (` + strings.Join(placeholders, ",") + `)
				AND s.` + db.ColID + ` IN (SELECT jsonb_array_elements_text(` + membershipJSONSQL("c."+db.ColCollectionSeriesIDs) + `))
			)
			ORDER BY c.` + db.ColName + ` LIMIT ? OFFSET ?`
		selectArgs := make([]interface{}, 0, len(libraryIDs)+2)
		for _, id := range libraryIDs {
			selectArgs = append(selectArgs, id)
		}
		selectArgs = append(selectArgs, size, page*size)
		selectQuery = r.database.Rebind(selectQuery)
		err = r.database.SelectContext(ctx, &collections, selectQuery, selectArgs...)
	} else {
		selectQuery = `SELECT * FROM ` + db.TableCollection + ` ORDER BY ` + db.ColName + ` LIMIT ? OFFSET ?`
		selectQuery = r.database.Rebind(selectQuery)
		err = r.database.SelectContext(ctx, &collections, selectQuery, size, page*size)
	}
	return collections, total, err
}

func (r *CollectionRepositoryImpl) FindBySeriesID(ctx context.Context, seriesID string) ([]*model.SeriesCollection, error) {
	var collections []*model.SeriesCollection
	query := `SELECT c.* FROM ` + db.TableCollection + ` c WHERE $1 IN (SELECT jsonb_array_elements_text(` + membershipJSONSQL("c."+db.ColCollectionSeriesIDs) + `))`
	err := r.database.SelectContext(ctx, &collections, query, seriesID)
	return collections, err
}

func (r *CollectionRepositoryImpl) Search(ctx context.Context, queryStr string, page, size int, libraryIDs []string) ([]*model.SeriesCollection, int64, error) {
	var total int64
	var countQuery string
	var args []interface{}

	if len(libraryIDs) > 0 {
		// Build placeholders for IN clause
		placeholders := make([]string, len(libraryIDs))
		for i := range libraryIDs {
			placeholders[i] = "?"
		}
		countQuery = `SELECT COUNT(*) FROM ` + db.TableCollection + ` c
			WHERE c.` + db.ColName + ` ILIKE ?
			AND EXISTS (
				SELECT 1 FROM ` + db.TableSeries + ` s
				WHERE s.` + db.ColLibraryID + ` IN (` + strings.Join(placeholders, ",") + `)
				AND s.` + db.ColID + ` IN (SELECT jsonb_array_elements_text(` + membershipJSONSQL("c."+db.ColCollectionSeriesIDs) + `))
			)`
		args = append(args, "%"+queryStr+"%")
		for _, id := range libraryIDs {
			args = append(args, id)
		}
	} else {
		countQuery = `SELECT COUNT(*) FROM ` + db.TableCollection + ` WHERE ` + db.ColName + ` ILIKE ?`
		args = append(args, "%"+queryStr+"%")
	}

	countQuery = r.database.Rebind(countQuery)
	err := r.database.GetContext(ctx, &total, countQuery, args...)
	if err != nil {
		return nil, 0, err
	}

	var collections []*model.SeriesCollection
	var selectQuery string
	if len(libraryIDs) > 0 {
		// Build placeholders for IN clause
		placeholders := make([]string, len(libraryIDs))
		for i := range libraryIDs {
			placeholders[i] = "?"
		}
		selectQuery = `SELECT c.* FROM ` + db.TableCollection + ` c
			WHERE c.` + db.ColName + ` ILIKE ?
			AND EXISTS (
				SELECT 1 FROM ` + db.TableSeries + ` s
				WHERE s.` + db.ColLibraryID + ` IN (` + strings.Join(placeholders, ",") + `)
				AND s.` + db.ColID + ` IN (SELECT jsonb_array_elements_text(` + membershipJSONSQL("c."+db.ColCollectionSeriesIDs) + `))
			)
			ORDER BY c.` + db.ColName + ` LIMIT ? OFFSET ?`
		selectArgs := make([]interface{}, 0, 1+len(libraryIDs)+2)
		selectArgs = append(selectArgs, "%"+queryStr+"%")
		for _, id := range libraryIDs {
			selectArgs = append(selectArgs, id)
		}
		selectArgs = append(selectArgs, size, page*size)
		selectQuery = r.database.Rebind(selectQuery)
		err = r.database.SelectContext(ctx, &collections, selectQuery, selectArgs...)
	} else {
		selectQuery = `SELECT * FROM ` + db.TableCollection + ` WHERE ` + db.ColName + ` ILIKE ? ORDER BY ` + db.ColName + ` LIMIT ? OFFSET ?`
		selectQuery = r.database.Rebind(selectQuery)
		err = r.database.SelectContext(ctx, &collections, selectQuery, "%"+queryStr+"%", size, page*size)
	}
	return collections, total, err
}

func (r *CollectionRepositoryImpl) Count(ctx context.Context) (int64, error) {
	var count int64
	query := `SELECT COUNT(*) FROM ` + db.TableCollection
	err := r.database.GetContext(ctx, &count, query)
	return count, err
}

// ReadListRepositoryImpl 阅读列表仓库实现
type ReadListRepositoryImpl struct {
	database *sqlx.DB
}

// NewReadListRepository 创建阅读列表仓库实例
func NewReadListRepository(database *sqlx.DB) repository.ReadListRepository {
	return &ReadListRepositoryImpl{database: database}
}

func (r *ReadListRepositoryImpl) Create(ctx context.Context, readList *model.ReadList) error {
	tx, err := r.database.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin create read list transaction: %w", err)
	}
	defer tx.Rollback()

	query := `INSERT INTO ` + db.TableReadList + ` (
		` + db.ColID + `, ` + db.ColName + `, ` + db.ColReadListSummary + `,
		` + db.ColReadListOrdered + `, ` + db.ColReadListFiltered + `, ` + db.ColReadListBookIDs + `,
		` + db.ColCreatedAt + `, ` + db.ColUpdatedAt +
		`) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`
	if _, err := tx.ExecContext(ctx, query,
		readList.ID, readList.Name, readList.Summary,
		readList.Ordered, readList.Filtered, readList.BookIDs,
		readList.CreatedAt, readList.UpdatedAt); err != nil {
		return fmt.Errorf("create read list: %w", err)
	}
	if err := syncReadListBooks(ctx, tx, readList); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit create read list transaction: %w", err)
	}
	return nil
}

func (r *ReadListRepositoryImpl) Upsert(ctx context.Context, readList *model.ReadList) error {
	tx, err := r.database.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin upsert read list transaction: %w", err)
	}
	defer tx.Rollback()

	query := `INSERT INTO ` + db.TableReadList + ` (
		` + db.ColID + `, ` + db.ColName + `, ` + db.ColReadListSummary + `,
		` + db.ColReadListOrdered + `, ` + db.ColReadListFiltered + `, ` + db.ColReadListBookIDs + `,
		` + db.ColCreatedAt + `, ` + db.ColUpdatedAt +
		`) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
	ON CONFLICT (` + db.ColID + `) DO UPDATE SET
		` + db.ColName + ` = EXCLUDED.` + db.ColName + `,
		` + db.ColReadListSummary + ` = EXCLUDED.` + db.ColReadListSummary + `,
		` + db.ColReadListOrdered + ` = EXCLUDED.` + db.ColReadListOrdered + `,
		` + db.ColReadListFiltered + ` = EXCLUDED.` + db.ColReadListFiltered + `,
		` + db.ColReadListBookIDs + ` = EXCLUDED.` + db.ColReadListBookIDs + `,
		` + db.ColUpdatedAt + ` = EXCLUDED.` + db.ColUpdatedAt + ``
	if _, err := tx.ExecContext(ctx, query,
		readList.ID, readList.Name, readList.Summary,
		readList.Ordered, readList.Filtered, readList.BookIDs,
		readList.CreatedAt, readList.UpdatedAt); err != nil {
		return fmt.Errorf("upsert read list: %w", err)
	}
	if err := syncReadListBooks(ctx, tx, readList); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit upsert read list transaction: %w", err)
	}
	return nil
}

func (r *ReadListRepositoryImpl) Update(ctx context.Context, readList *model.ReadList) error {
	tx, err := r.database.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin update read list transaction: %w", err)
	}
	defer tx.Rollback()

	query := `UPDATE ` + db.TableReadList + ` SET
		` + db.ColName + ` = $1, ` + db.ColReadListSummary + ` = $2,
		` + db.ColReadListOrdered + ` = $3, ` + db.ColReadListFiltered + ` = $4,
		` + db.ColReadListBookIDs + ` = $5, ` + db.ColUpdatedAt + ` = $6
	WHERE ` + db.ColID + ` = $7`
	if _, err := tx.ExecContext(ctx, query,
		readList.Name, readList.Summary,
		readList.Ordered, readList.Filtered,
		readList.BookIDs, readList.UpdatedAt, readList.ID); err != nil {
		return fmt.Errorf("update read list: %w", err)
	}
	if err := syncReadListBooks(ctx, tx, readList); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit update read list transaction: %w", err)
	}
	return nil
}

func (r *ReadListRepositoryImpl) Delete(ctx context.Context, id string) error {
	tx, err := r.database.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin delete read list transaction: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, `DELETE FROM `+db.TableReadListBook+` WHERE `+db.ColReadListBookReadListID+` = $1`, id); err != nil {
		return fmt.Errorf("delete read list books: %w", err)
	}
	query := `DELETE FROM ` + db.TableReadList + ` WHERE ` + db.ColID + ` = $1`
	if _, err := tx.ExecContext(ctx, query, id); err != nil {
		return fmt.Errorf("delete read list: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit delete read list transaction: %w", err)
	}
	return nil
}

func (r *ReadListRepositoryImpl) FindByID(ctx context.Context, id string) (*model.ReadList, error) {
	var readList model.ReadList
	query := `SELECT * FROM ` + db.TableReadList + ` WHERE ` + db.ColID + ` = $1`
	err := r.database.GetContext(ctx, &readList, query, id)
	if err == sql.ErrNoRows {
		return nil, model.ErrReadListNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := r.populateReadListBooks(ctx, &readList); err != nil {
		return nil, err
	}
	return &readList, nil
}

func (r *ReadListRepositoryImpl) FindByName(ctx context.Context, name string) (*model.ReadList, error) {
	var readList model.ReadList
	query := `SELECT * FROM ` + db.TableReadList + ` WHERE lower(` + db.ColName + `) = lower($1)`
	err := r.database.GetContext(ctx, &readList, query, name)
	if err == sql.ErrNoRows {
		return nil, model.ErrReadListNotFound
	}
	if err != nil {
		return nil, err
	}
	if err := r.populateReadListBooks(ctx, &readList); err != nil {
		return nil, err
	}
	return &readList, nil
}

func (r *ReadListRepositoryImpl) FindAll(ctx context.Context, page, size int, libraryIDs []string) ([]*model.ReadList, int64, error) {
	var total int64
	var countQuery string
	var args []interface{}

	if len(libraryIDs) > 0 {
		placeholders := make([]string, len(libraryIDs))
		for i := range libraryIDs {
			placeholders[i] = "?"
		}
		countQuery = `SELECT COUNT(*) FROM ` + db.TableReadList + ` rl
			WHERE EXISTS (
				SELECT 1 FROM ` + db.TableReadListBook + ` rlb
				JOIN ` + db.TableBook + ` b ON b.` + db.ColID + ` = rlb.` + db.ColBookID + `
				WHERE b.` + db.ColLibraryID + ` IN (` + strings.Join(placeholders, ",") + `)
				AND rlb.` + db.ColReadListBookReadListID + ` = rl.` + db.ColID + `
			)`
		for _, id := range libraryIDs {
			args = append(args, id)
		}
	} else {
		countQuery = `SELECT COUNT(*) FROM ` + db.TableReadList
	}

	countQuery = r.database.Rebind(countQuery)
	err := r.database.GetContext(ctx, &total, countQuery, args...)
	if err != nil {
		return nil, 0, err
	}

	var readLists []*model.ReadList
	var selectQuery string
	if len(libraryIDs) > 0 {
		placeholders := make([]string, len(libraryIDs))
		for i := range libraryIDs {
			placeholders[i] = "?"
		}
		selectQuery = `SELECT rl.* FROM ` + db.TableReadList + ` rl
			WHERE EXISTS (
				SELECT 1 FROM ` + db.TableReadListBook + ` rlb
				JOIN ` + db.TableBook + ` b ON b.` + db.ColID + ` = rlb.` + db.ColBookID + `
				WHERE b.` + db.ColLibraryID + ` IN (` + strings.Join(placeholders, ",") + `)
				AND rlb.` + db.ColReadListBookReadListID + ` = rl.` + db.ColID + `
			)
			ORDER BY rl.` + db.ColName + ` LIMIT ? OFFSET ?`
		selectArgs := make([]interface{}, 0, len(libraryIDs)+2)
		for _, id := range libraryIDs {
			selectArgs = append(selectArgs, id)
		}
		selectArgs = append(selectArgs, size, page*size)
		selectQuery = r.database.Rebind(selectQuery)
		err = r.database.SelectContext(ctx, &readLists, selectQuery, selectArgs...)
	} else {
		selectQuery = `SELECT * FROM ` + db.TableReadList + ` ORDER BY ` + db.ColName + ` LIMIT ? OFFSET ?`
		selectQuery = r.database.Rebind(selectQuery)
		err = r.database.SelectContext(ctx, &readLists, selectQuery, size, page*size)
	}
	if err != nil {
		return nil, 0, err
	}
	if err := r.populateReadListsBooks(ctx, readLists); err != nil {
		return nil, 0, err
	}
	return readLists, total, err
}

func (r *ReadListRepositoryImpl) FindByBookID(ctx context.Context, bookID string) ([]*model.ReadList, error) {
	var readLists []*model.ReadList
	query := `SELECT rl.* FROM ` + db.TableReadList + ` rl
		WHERE EXISTS (SELECT 1 FROM LATERAL (` + readListMembersSQL("rl") + `) member WHERE member.book_id = $1)
		ORDER BY rl.` + db.ColName
	err := r.database.SelectContext(ctx, &readLists, query, bookID)
	if err != nil {
		return nil, err
	}
	if err := r.populateReadListsBooks(ctx, readLists); err != nil {
		return nil, err
	}
	return readLists, nil
}

func (r *ReadListRepositoryImpl) Search(ctx context.Context, queryStr string, page, size int, libraryIDs []string) ([]*model.ReadList, int64, error) {
	var total int64
	var countQuery string
	var args []interface{}

	if len(libraryIDs) > 0 {
		// Build placeholders for IN clause
		placeholders := make([]string, len(libraryIDs))
		for i := range libraryIDs {
			placeholders[i] = "?"
		}
		countQuery = `SELECT COUNT(*) FROM ` + db.TableReadList + ` rl
			WHERE rl.` + db.ColName + ` ILIKE ?
			AND EXISTS (
				SELECT 1 FROM ` + db.TableReadListBook + ` rlb
				JOIN ` + db.TableBook + ` b ON b.` + db.ColID + ` = rlb.` + db.ColBookID + `
				WHERE b.` + db.ColLibraryID + ` IN (` + strings.Join(placeholders, ",") + `)
				AND rlb.` + db.ColReadListBookReadListID + ` = rl.` + db.ColID + `
			)`
		args = append(args, "%"+queryStr+"%")
		for _, id := range libraryIDs {
			args = append(args, id)
		}
	} else {
		countQuery = `SELECT COUNT(*) FROM ` + db.TableReadList + ` WHERE ` + db.ColName + ` ILIKE ?`
		args = append(args, "%"+queryStr+"%")
	}

	countQuery = r.database.Rebind(countQuery)
	err := r.database.GetContext(ctx, &total, countQuery, args...)
	if err != nil {
		return nil, 0, err
	}

	var readLists []*model.ReadList
	var selectQuery string
	if len(libraryIDs) > 0 {
		// Build placeholders for IN clause
		placeholders := make([]string, len(libraryIDs))
		for i := range libraryIDs {
			placeholders[i] = "?"
		}
		selectQuery = `SELECT rl.* FROM ` + db.TableReadList + ` rl
			WHERE rl.` + db.ColName + ` ILIKE ?
			AND EXISTS (
				SELECT 1 FROM ` + db.TableReadListBook + ` rlb
				JOIN ` + db.TableBook + ` b ON b.` + db.ColID + ` = rlb.` + db.ColBookID + `
				WHERE b.` + db.ColLibraryID + ` IN (` + strings.Join(placeholders, ",") + `)
				AND rlb.` + db.ColReadListBookReadListID + ` = rl.` + db.ColID + `
			)
			ORDER BY rl.` + db.ColName + ` LIMIT ? OFFSET ?`
		selectArgs := make([]interface{}, 0, 1+len(libraryIDs)+2)
		selectArgs = append(selectArgs, "%"+queryStr+"%")
		for _, id := range libraryIDs {
			selectArgs = append(selectArgs, id)
		}
		selectArgs = append(selectArgs, size, page*size)
		selectQuery = r.database.Rebind(selectQuery)
		err = r.database.SelectContext(ctx, &readLists, selectQuery, selectArgs...)
	} else {
		selectQuery = `SELECT * FROM ` + db.TableReadList + ` WHERE ` + db.ColName + ` ILIKE ? ORDER BY ` + db.ColName + ` LIMIT ? OFFSET ?`
		selectQuery = r.database.Rebind(selectQuery)
		err = r.database.SelectContext(ctx, &readLists, selectQuery, "%"+queryStr+"%", size, page*size)
	}
	if err != nil {
		return nil, 0, err
	}
	if err := r.populateReadListsBooks(ctx, readLists); err != nil {
		return nil, 0, err
	}
	return readLists, total, err
}

func (r *ReadListRepositoryImpl) Count(ctx context.Context) (int64, error) {
	var count int64
	query := `SELECT COUNT(*) FROM ` + db.TableReadList
	err := r.database.GetContext(ctx, &count, query)
	return count, err
}

type readListBookExecutor interface {
	ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error)
}

func syncReadListBooks(ctx context.Context, exec readListBookExecutor, readList *model.ReadList) error {
	if readList == nil {
		return nil
	}

	deleteQuery := `DELETE FROM ` + db.TableReadListBook + ` WHERE ` + db.ColReadListBookReadListID + ` = $1`
	if _, err := exec.ExecContext(ctx, deleteQuery, readList.ID); err != nil {
		return fmt.Errorf("delete read list book rows: %w", err)
	}

	insertQuery := `INSERT INTO ` + db.TableReadListBook + ` (` +
		db.ColReadListBookReadListID + `, ` + db.ColBookID + `, number) VALUES ($1, $2, $3)`
	for i, bookID := range readList.BookIDs {
		number := i
		if i < len(readList.BookNumbers) {
			number = readList.BookNumbers[i]
		}
		if _, err := exec.ExecContext(ctx, insertQuery, readList.ID, bookID, number); err != nil {
			return fmt.Errorf("insert read list book row: %w", err)
		}
	}

	return nil
}

func (r *ReadListRepositoryImpl) populateReadListsBooks(ctx context.Context, readLists []*model.ReadList) error {
	for _, readList := range readLists {
		if err := r.populateReadListBooks(ctx, readList); err != nil {
			return err
		}
	}
	return nil
}

func (r *ReadListRepositoryImpl) populateReadListBooks(ctx context.Context, readList *model.ReadList) error {
	if readList == nil || readList.ID == "" {
		return nil
	}

	var rows []model.ReadListBook
	query := `SELECT ` + db.ColReadListBookReadListID + `, ` + db.ColBookID + `, number
		FROM ` + db.TableReadListBook + `
		WHERE ` + db.ColReadListBookReadListID + ` = $1
		ORDER BY number ASC`
	if err := r.database.SelectContext(ctx, &rows, query, readList.ID); err != nil {
		return fmt.Errorf("load read list book rows: %w", err)
	}

	if len(rows) == 0 {
		readList.BookNumbers = make([]int, len(readList.BookIDs))
		for i := range readList.BookIDs {
			readList.BookNumbers[i] = i
		}
		return nil
	}

	storedBookCount := len(readList.BookIDs)
	readList.BookIDs = make(model.StringSlice, 0, len(rows))
	readList.BookNumbers = make([]int, 0, len(rows))
	for _, row := range rows {
		readList.BookIDs = append(readList.BookIDs, row.BookID)
		readList.BookNumbers = append(readList.BookNumbers, row.Number)
	}
	if storedBookCount != 0 && storedBookCount != len(rows) {
		readList.Filtered = true
	}
	return nil
}
