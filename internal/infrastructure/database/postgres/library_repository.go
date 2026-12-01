package postgres

import (
	"context"
	"database/sql"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
	db "github.com/ha1baraOnly/komga-next/internal/infrastructure/database"
	"github.com/jmoiron/sqlx"
)

// LibraryRepositoryImpl 图书馆仓库实现
type LibraryRepositoryImpl struct {
	database *sqlx.DB
}

// NewLibraryRepository 创建图书馆仓库实例
func NewLibraryRepository(database *sqlx.DB) repository.LibraryRepository {
	return &LibraryRepositoryImpl{database: database}
}

func (r *LibraryRepositoryImpl) Create(ctx context.Context, library *model.Library) error {
	query := `INSERT INTO ` + db.TableLibrary + ` (
		` + db.ColID + `, ` + db.ColName + `, ` + db.ColLibraryRoot + `,
		` + db.ColLibraryImportComicInfoBook + `, ` + db.ColLibraryImportComicInfoSeries + `, ` + db.ColLibraryImportComicInfoCollection + `,
		` + db.ColLibraryImportComicInfoReadList + `, ` + db.ColLibraryImportComicInfoSeriesAppendVol + `,
		` + db.ColLibraryImportEpubBook + `, ` + db.ColLibraryImportEpubSeries + `,
		` + db.ColLibraryImportMylarSeries + `, ` + db.ColLibraryImportLocalArtwork + `, ` + db.ColLibraryImportBarcodeIsbn + `,
		` + db.ColLibraryScanForceModifiedTime + `, ` + db.ColLibraryScanInterval + `, ` + db.ColLibraryScanOnStartup + `,
		` + db.ColLibraryScanCbx + `, ` + db.ColLibraryScanPdf + `, ` + db.ColLibraryScanEpub + `,
		` + db.ColLibraryScanDirectoryExclusions + `,
		` + db.ColLibraryHashFiles + `, ` + db.ColLibraryHashPages + `, ` + db.ColLibraryHashKoreader + `, ` + db.ColLibraryHashType + `,
		` + db.ColLibraryRepairExtensions + `, ` + db.ColLibraryConvertToCbz + `, ` + db.ColLibraryEmptyTrashAfterScan + `,
		` + db.ColLibraryAnalyzeDimensions + `, ` + db.ColLibrarySeriesCover + `, ` + db.ColLibraryOneshotsDirectory + `,
		` + db.ColLibraryUnavailableDate + `,
		` + db.ColCreatedAt + `, ` + db.ColUpdatedAt +
		`) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25, $26, $27, $28, $29, $30, $31, $32, $33)`
	_, err := r.database.ExecContext(ctx, query,
		library.ID, library.Name, library.Root,
		library.ImportComicInfoBook, library.ImportComicInfoSeries, library.ImportComicInfoCollection,
		library.ImportComicInfoReadList, library.ImportComicInfoSeriesAppendVolume,
		library.ImportEpubBook, library.ImportEpubSeries,
		library.ImportMylarSeries, library.ImportLocalArtwork, library.ImportBarcodeIsbn,
		library.ScanForceModifiedTime, library.ScanInterval, library.ScanOnStartup,
		library.ScanCbx, library.ScanPdf, library.ScanEpub,
		library.ScanDirectoryExclusions,
		library.HashFiles, library.HashPages, library.HashKoreader, library.HashType,
		library.RepairExtensions, library.ConvertToCbz, library.EmptyTrashAfterScan,
		library.AnalyzeDimensions, library.SeriesCover, library.OneshotsDirectory,
		library.UnavailableDate,
		library.CreatedAt, library.UpdatedAt)
	return err
}

func (r *LibraryRepositoryImpl) Upsert(ctx context.Context, library *model.Library) error {
	query := `INSERT INTO ` + db.TableLibrary + ` (
		` + db.ColID + `, ` + db.ColName + `, ` + db.ColLibraryRoot + `,
		` + db.ColLibraryImportComicInfoBook + `, ` + db.ColLibraryImportComicInfoSeries + `, ` + db.ColLibraryImportComicInfoCollection + `,
		` + db.ColLibraryImportComicInfoReadList + `, ` + db.ColLibraryImportComicInfoSeriesAppendVol + `,
		` + db.ColLibraryImportEpubBook + `, ` + db.ColLibraryImportEpubSeries + `,
		` + db.ColLibraryImportMylarSeries + `, ` + db.ColLibraryImportLocalArtwork + `, ` + db.ColLibraryImportBarcodeIsbn + `,
		` + db.ColLibraryScanForceModifiedTime + `, ` + db.ColLibraryScanInterval + `, ` + db.ColLibraryScanOnStartup + `,
		` + db.ColLibraryScanCbx + `, ` + db.ColLibraryScanPdf + `, ` + db.ColLibraryScanEpub + `,
		` + db.ColLibraryScanDirectoryExclusions + `,
		` + db.ColLibraryHashFiles + `, ` + db.ColLibraryHashPages + `, ` + db.ColLibraryHashKoreader + `, ` + db.ColLibraryHashType + `,
		` + db.ColLibraryRepairExtensions + `, ` + db.ColLibraryConvertToCbz + `, ` + db.ColLibraryEmptyTrashAfterScan + `,
		` + db.ColLibraryAnalyzeDimensions + `, ` + db.ColLibrarySeriesCover + `, ` + db.ColLibraryOneshotsDirectory + `,
		` + db.ColLibraryUnavailableDate + `,
		` + db.ColCreatedAt + `, ` + db.ColUpdatedAt +
		`) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25, $26, $27, $28, $29, $30, $31, $32, $33)
	ON CONFLICT (` + db.ColID + `) DO UPDATE SET
		` + db.ColName + ` = EXCLUDED.` + db.ColName + `,
		` + db.ColLibraryRoot + ` = EXCLUDED.` + db.ColLibraryRoot + `,
		` + db.ColLibraryImportComicInfoBook + ` = EXCLUDED.` + db.ColLibraryImportComicInfoBook + `,
		` + db.ColLibraryImportComicInfoSeries + ` = EXCLUDED.` + db.ColLibraryImportComicInfoSeries + `,
		` + db.ColLibraryImportComicInfoCollection + ` = EXCLUDED.` + db.ColLibraryImportComicInfoCollection + `,
		` + db.ColLibraryImportComicInfoReadList + ` = EXCLUDED.` + db.ColLibraryImportComicInfoReadList + `,
		` + db.ColLibraryImportComicInfoSeriesAppendVol + ` = EXCLUDED.` + db.ColLibraryImportComicInfoSeriesAppendVol + `,
		` + db.ColLibraryImportEpubBook + ` = EXCLUDED.` + db.ColLibraryImportEpubBook + `,
		` + db.ColLibraryImportEpubSeries + ` = EXCLUDED.` + db.ColLibraryImportEpubSeries + `,
		` + db.ColLibraryImportMylarSeries + ` = EXCLUDED.` + db.ColLibraryImportMylarSeries + `,
		` + db.ColLibraryImportLocalArtwork + ` = EXCLUDED.` + db.ColLibraryImportLocalArtwork + `,
		` + db.ColLibraryImportBarcodeIsbn + ` = EXCLUDED.` + db.ColLibraryImportBarcodeIsbn + `,
		` + db.ColLibraryScanForceModifiedTime + ` = EXCLUDED.` + db.ColLibraryScanForceModifiedTime + `,
		` + db.ColLibraryScanInterval + ` = EXCLUDED.` + db.ColLibraryScanInterval + `,
		` + db.ColLibraryScanOnStartup + ` = EXCLUDED.` + db.ColLibraryScanOnStartup + `,
		` + db.ColLibraryScanCbx + ` = EXCLUDED.` + db.ColLibraryScanCbx + `,
		` + db.ColLibraryScanPdf + ` = EXCLUDED.` + db.ColLibraryScanPdf + `,
		` + db.ColLibraryScanEpub + ` = EXCLUDED.` + db.ColLibraryScanEpub + `,
		` + db.ColLibraryScanDirectoryExclusions + ` = EXCLUDED.` + db.ColLibraryScanDirectoryExclusions + `,
		` + db.ColLibraryHashFiles + ` = EXCLUDED.` + db.ColLibraryHashFiles + `,
		` + db.ColLibraryHashPages + ` = EXCLUDED.` + db.ColLibraryHashPages + `,
		` + db.ColLibraryHashKoreader + ` = EXCLUDED.` + db.ColLibraryHashKoreader + `,
		` + db.ColLibraryHashType + ` = EXCLUDED.` + db.ColLibraryHashType + `,
		` + db.ColLibraryRepairExtensions + ` = EXCLUDED.` + db.ColLibraryRepairExtensions + `,
		` + db.ColLibraryConvertToCbz + ` = EXCLUDED.` + db.ColLibraryConvertToCbz + `,
		` + db.ColLibraryEmptyTrashAfterScan + ` = EXCLUDED.` + db.ColLibraryEmptyTrashAfterScan + `,
		` + db.ColLibraryAnalyzeDimensions + ` = EXCLUDED.` + db.ColLibraryAnalyzeDimensions + `,
		` + db.ColLibrarySeriesCover + ` = EXCLUDED.` + db.ColLibrarySeriesCover + `,
		` + db.ColLibraryOneshotsDirectory + ` = EXCLUDED.` + db.ColLibraryOneshotsDirectory + `,
		` + db.ColLibraryUnavailableDate + ` = EXCLUDED.` + db.ColLibraryUnavailableDate + `,
		` + db.ColUpdatedAt + ` = EXCLUDED.` + db.ColUpdatedAt + ``
	_, err := r.database.ExecContext(ctx, query,
		library.ID, library.Name, library.Root,
		library.ImportComicInfoBook, library.ImportComicInfoSeries, library.ImportComicInfoCollection,
		library.ImportComicInfoReadList, library.ImportComicInfoSeriesAppendVolume,
		library.ImportEpubBook, library.ImportEpubSeries,
		library.ImportMylarSeries, library.ImportLocalArtwork, library.ImportBarcodeIsbn,
		library.ScanForceModifiedTime, library.ScanInterval, library.ScanOnStartup,
		library.ScanCbx, library.ScanPdf, library.ScanEpub,
		library.ScanDirectoryExclusions,
		library.HashFiles, library.HashPages, library.HashKoreader, library.HashType,
		library.RepairExtensions, library.ConvertToCbz, library.EmptyTrashAfterScan,
		library.AnalyzeDimensions, library.SeriesCover, library.OneshotsDirectory,
		library.UnavailableDate,
		library.CreatedAt, library.UpdatedAt)
	return err
}

func (r *LibraryRepositoryImpl) Update(ctx context.Context, library *model.Library) error {
	query := `UPDATE ` + db.TableLibrary + ` SET
		` + db.ColName + ` = $1,
		` + db.ColLibraryRoot + ` = $2,
		` + db.ColLibraryImportComicInfoBook + ` = $3,
		` + db.ColLibraryImportComicInfoSeries + ` = $4,
		` + db.ColLibraryImportComicInfoCollection + ` = $5,
		` + db.ColLibraryImportComicInfoReadList + ` = $6,
		` + db.ColLibraryImportComicInfoSeriesAppendVol + ` = $7,
		` + db.ColLibraryImportEpubBook + ` = $8,
		` + db.ColLibraryImportEpubSeries + ` = $9,
		` + db.ColLibraryImportMylarSeries + ` = $10,
		` + db.ColLibraryImportLocalArtwork + ` = $11,
		` + db.ColLibraryImportBarcodeIsbn + ` = $12,
		` + db.ColLibraryScanForceModifiedTime + ` = $13,
		` + db.ColLibraryScanInterval + ` = $14,
		` + db.ColLibraryScanOnStartup + ` = $15,
		` + db.ColLibraryScanCbx + ` = $16,
		` + db.ColLibraryScanPdf + ` = $17,
		` + db.ColLibraryScanEpub + ` = $18,
		` + db.ColLibraryScanDirectoryExclusions + ` = $19,
		` + db.ColLibraryHashFiles + ` = $20,
		` + db.ColLibraryHashPages + ` = $21,
		` + db.ColLibraryHashKoreader + ` = $22,
		` + db.ColLibraryHashType + ` = $23,
		` + db.ColLibraryRepairExtensions + ` = $24,
		` + db.ColLibraryConvertToCbz + ` = $25,
		` + db.ColLibraryEmptyTrashAfterScan + ` = $26,
		` + db.ColLibraryAnalyzeDimensions + ` = $27,
		` + db.ColLibrarySeriesCover + ` = $28,
		` + db.ColLibraryOneshotsDirectory + ` = $29,
		` + db.ColLibraryUnavailableDate + ` = $30,
		` + db.ColUpdatedAt + ` = $31
	WHERE ` + db.ColID + ` = $32`
	_, err := r.database.ExecContext(ctx, query,
		library.Name, library.Root,
		library.ImportComicInfoBook, library.ImportComicInfoSeries, library.ImportComicInfoCollection,
		library.ImportComicInfoReadList, library.ImportComicInfoSeriesAppendVolume,
		library.ImportEpubBook, library.ImportEpubSeries,
		library.ImportMylarSeries, library.ImportLocalArtwork, library.ImportBarcodeIsbn,
		library.ScanForceModifiedTime, library.ScanInterval, library.ScanOnStartup,
		library.ScanCbx, library.ScanPdf, library.ScanEpub,
		library.ScanDirectoryExclusions,
		library.HashFiles, library.HashPages, library.HashKoreader, library.HashType,
		library.RepairExtensions, library.ConvertToCbz, library.EmptyTrashAfterScan,
		library.AnalyzeDimensions, library.SeriesCover, library.OneshotsDirectory,
		library.UnavailableDate,
		library.UpdatedAt, library.ID)
	return err
}

func (r *LibraryRepositoryImpl) Delete(ctx context.Context, id string) error {
	query := `DELETE FROM ` + db.TableLibrary + ` WHERE ` + db.ColID + ` = $1`
	_, err := r.database.ExecContext(ctx, query, id)
	return err
}

func (r *LibraryRepositoryImpl) FindByID(ctx context.Context, id string) (*model.Library, error) {
	var library model.Library
	query := `SELECT * FROM ` + db.TableLibrary + ` WHERE ` + db.ColID + ` = $1`
	err := r.database.GetContext(ctx, &library, query, id)
	if err == sql.ErrNoRows {
		return nil, model.ErrLibraryNotFound
	}
	if err != nil {
		return nil, err
	}
	return &library, nil
}

func (r *LibraryRepositoryImpl) FindByName(ctx context.Context, name string) (*model.Library, error) {
	var library model.Library
	query := `SELECT * FROM ` + db.TableLibrary + ` WHERE ` + db.ColName + ` = $1`
	err := r.database.GetContext(ctx, &library, query, name)
	if err == sql.ErrNoRows {
		return nil, model.ErrLibraryNotFound
	}
	if err != nil {
		return nil, err
	}
	return &library, nil
}

func (r *LibraryRepositoryImpl) FindAll(ctx context.Context) ([]*model.Library, error) {
	var libraries []*model.Library
	query := `SELECT * FROM ` + db.TableLibrary + ` ORDER BY ` + db.ColName
	err := r.database.SelectContext(ctx, &libraries, query)
	return libraries, err
}

func (r *LibraryRepositoryImpl) FindAllByIDs(ctx context.Context, ids []string) ([]*model.Library, error) {
	if len(ids) == 0 {
		return []*model.Library{}, nil
	}
	var libraries []*model.Library
	query, args, err := sqlx.In(`SELECT * FROM `+db.TableLibrary+` WHERE `+db.ColID+` IN (?)`, ids)
	if err != nil {
		return nil, err
	}
	query = r.database.Rebind(query)
	err = r.database.SelectContext(ctx, &libraries, query, args...)
	return libraries, err
}

func (r *LibraryRepositoryImpl) ExistsByName(ctx context.Context, name string) (bool, error) {
	var count int
	query := `SELECT COUNT(*) FROM ` + db.TableLibrary + ` WHERE ` + db.ColName + ` = $1`
	err := r.database.GetContext(ctx, &count, query, name)
	return count > 0, err
}

func (r *LibraryRepositoryImpl) Count(ctx context.Context) (int64, error) {
	var count int64
	query := `SELECT COUNT(*) FROM ` + db.TableLibrary
	err := r.database.GetContext(ctx, &count, query)
	return count, err
}

func (r *LibraryRepositoryImpl) DeleteAll(ctx context.Context) error {
	query := `DELETE FROM ` + db.TableLibrary
	_, err := r.database.ExecContext(ctx, query)
	return err
}
