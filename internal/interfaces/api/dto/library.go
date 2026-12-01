package dto

import "github.com/ha1baraOnly/komga-next/internal/domain/model"

// boolValue 安全获取布尔指针的值，nil 返回 false
func boolValue(b *bool) bool {
	if b == nil {
		return false
	}
	return *b
}

func boolValueDefaultTrue(b *bool) bool {
	if b == nil {
		return true
	}
	return *b
}

// boolPtr 返回布尔值的指针
func boolPtr(b bool) *bool {
	return &b
}

// scanIntervalValue 安全获取 ScanInterval 指针的值，nil 返回空字符串
func scanIntervalValue(s *model.ScanInterval) string {
	if s == nil {
		return ""
	}
	return string(*s)
}

// scanIntervalPtr 返回 ScanInterval 值的指针
func scanIntervalPtr(s model.ScanInterval) *model.ScanInterval {
	return &s
}

// seriesCoverValue 安全获取 SeriesCover 指针的值，nil 返回空字符串
func seriesCoverValue(s *model.SeriesCover) string {
	if s == nil {
		return ""
	}
	return string(*s)
}

// seriesCoverPtr 返回 SeriesCover 值的指针
func seriesCoverPtr(s model.SeriesCover) *model.SeriesCover {
	return &s
}

func assignBoolPtr(src *bool, dst **bool) {
	if src != nil {
		*dst = src
	}
}

func assignStringIfNotEmpty(src string, dst *string) {
	if src != "" {
		*dst = src
	}
}

func assignScanInterval(src string, dst **model.ScanInterval) {
	if src == "" {
		return
	}
	interval := model.ScanInterval(src)
	*dst = &interval
}

func assignSeriesCover(src string, dst **model.SeriesCover) {
	if src == "" {
		return
	}
	cover := model.SeriesCover(src)
	*dst = &cover
}

func assignStringSliceIfPresent(src []string, dst *model.StringSlice) {
	if src != nil {
		*dst = src
	}
}

func assignStringPtrIfPresent(src *string, dst **string) {
	if src != nil {
		*dst = src
	}
}

// LibraryDTO 图书馆 DTO - 完全匹配原版 Kotlin LibraryDto
type LibraryDTO struct {
	ID                                string   `json:"id"`
	Name                              string   `json:"name"`
	Root                              string   `json:"root"`
	ImportComicInfoBook               bool     `json:"importComicInfoBook"`
	ImportComicInfoSeries             bool     `json:"importComicInfoSeries"`
	ImportComicInfoCollection         bool     `json:"importComicInfoCollection"`
	ImportComicInfoReadList           bool     `json:"importComicInfoReadList"`
	ImportComicInfoSeriesAppendVolume bool     `json:"importComicInfoSeriesAppendVolume"`
	ImportEpubBook                    bool     `json:"importEpubBook"`
	ImportEpubSeries                  bool     `json:"importEpubSeries"`
	ImportMylarSeries                 bool     `json:"importMylarSeries"`
	ImportLocalArtwork                bool     `json:"importLocalArtwork"`
	ImportBarcodeIsbn                 bool     `json:"importBarcodeIsbn"`
	ScanForceModifiedTime             bool     `json:"scanForceModifiedTime"`
	ScanInterval                      string   `json:"scanInterval"` // 枚举值: DISABLED, HOURLY, EVERY_6H, EVERY_12H, DAILY, WEEKLY
	ScanOnStartup                     bool     `json:"scanOnStartup"`
	ScanCbx                           bool     `json:"scanCbx"`
	ScanPdf                           bool     `json:"scanPdf"`
	ScanEpub                          bool     `json:"scanEpub"`
	ScanDirectoryExclusions           []string `json:"scanDirectoryExclusions"`
	RepairExtensions                  bool     `json:"repairExtensions"`
	ConvertToCbz                      bool     `json:"convertToCbz"`
	EmptyTrashAfterScan               bool     `json:"emptyTrashAfterScan"`
	SeriesCover                       string   `json:"seriesCover"` // 枚举值: FIRST, FIRST_UNREAD_OR_FIRST, FIRST_UNREAD_OR_LAST, LAST
	HashFiles                         bool     `json:"hashFiles"`
	HashPages                         bool     `json:"hashPages"`
	HashKoreader                      bool     `json:"hashKoreader"`
	AnalyzeDimensions                 bool     `json:"analyzeDimensions"`
	OneshotsDirectory                 *string  `json:"oneshotsDirectory"`
	Unavailable                       bool     `json:"unavailable"`
}

// ToLibraryDTO 转换为 DTO
func ToLibraryDTO(library *model.Library) LibraryDTO {
	return LibraryDTO{
		ID:                                library.ID,
		Name:                              library.Name,
		Root:                              library.Root,
		ImportComicInfoBook:               boolValue(library.ImportComicInfoBook),
		ImportComicInfoSeries:             boolValue(library.ImportComicInfoSeries),
		ImportComicInfoCollection:         boolValue(library.ImportComicInfoCollection),
		ImportComicInfoReadList:           boolValue(library.ImportComicInfoReadList),
		ImportComicInfoSeriesAppendVolume: boolValue(library.ImportComicInfoSeriesAppendVolume),
		ImportEpubBook:                    boolValue(library.ImportEpubBook),
		ImportEpubSeries:                  boolValue(library.ImportEpubSeries),
		ImportMylarSeries:                 boolValue(library.ImportMylarSeries),
		ImportLocalArtwork:                boolValue(library.ImportLocalArtwork),
		ImportBarcodeIsbn:                 boolValueDefaultTrue(library.ImportBarcodeIsbn),
		ScanForceModifiedTime:             boolValue(library.ScanForceModifiedTime),
		ScanInterval:                      scanIntervalValue(library.ScanInterval),
		ScanOnStartup:                     boolValue(library.ScanOnStartup),
		ScanCbx:                           boolValue(library.ScanCbx),
		ScanPdf:                           boolValue(library.ScanPdf),
		ScanEpub:                          boolValue(library.ScanEpub),
		ScanDirectoryExclusions:           library.ScanDirectoryExclusions,
		RepairExtensions:                  boolValue(library.RepairExtensions),
		ConvertToCbz:                      boolValue(library.ConvertToCbz),
		EmptyTrashAfterScan:               boolValue(library.EmptyTrashAfterScan),
		SeriesCover:                       seriesCoverValue(library.SeriesCover),
		HashFiles:                         boolValue(library.HashFiles),
		HashPages:                         boolValue(library.HashPages),
		HashKoreader:                      boolValue(library.HashKoreader),
		AnalyzeDimensions:                 boolValue(library.AnalyzeDimensions),
		OneshotsDirectory:                 library.OneshotsDirectory,
		Unavailable:                       library.UnavailableDate != nil,
	}
}

// ToLibraryDTOList 转换为 DTO 列表
func ToLibraryDTOList(libraries []*model.Library) []LibraryDTO {
	result := make([]LibraryDTO, len(libraries))
	for i, lib := range libraries {
		result[i] = ToLibraryDTO(lib)
	}
	return result
}

// CreateLibraryRequest 创建图书馆请求
type CreateLibraryRequest struct {
	Name                              string   `json:"name" binding:"required"`
	Root                              string   `json:"root" binding:"required"`
	ImportComicInfoBook               *bool    `json:"importComicInfoBook"`
	ImportComicInfoSeries             *bool    `json:"importComicInfoSeries"`
	ImportComicInfoCollection         *bool    `json:"importComicInfoCollection"`
	ImportComicInfoReadList           *bool    `json:"importComicInfoReadList"`
	ImportComicInfoSeriesAppendVolume *bool    `json:"importComicInfoSeriesAppendVolume"`
	ImportEpubBook                    *bool    `json:"importEpubBook"`
	ImportEpubSeries                  *bool    `json:"importEpubSeries"`
	ImportMylarSeries                 *bool    `json:"importMylarSeries"`
	ImportLocalArtwork                *bool    `json:"importLocalArtwork"`
	ImportBarcodeIsbn                 *bool    `json:"importBarcodeIsbn"`
	ScanForceModifiedTime             *bool    `json:"scanForceModifiedTime"`
	ScanInterval                      string   `json:"scanInterval"`
	ScanOnStartup                     *bool    `json:"scanOnStartup"`
	ScanCbx                           *bool    `json:"scanCbx"`
	ScanPdf                           *bool    `json:"scanPdf"`
	ScanEpub                          *bool    `json:"scanEpub"`
	ScanDirectoryExclusions           []string `json:"scanDirectoryExclusions"`
	RepairExtensions                  *bool    `json:"repairExtensions"`
	ConvertToCbz                      *bool    `json:"convertToCbz"`
	EmptyTrashAfterScan               *bool    `json:"emptyTrashAfterScan"`
	HashFiles                         *bool    `json:"hashFiles"`
	HashPages                         *bool    `json:"hashPages"`
	HashKoreader                      *bool    `json:"hashKoreader"`
	AnalyzeDimensions                 *bool    `json:"analyzeDimensions"`
	SeriesCover                       string   `json:"seriesCover"`
	OneshotsDirectory                 *string  `json:"oneshotsDirectory"`
}

// ToLibrary 转换为模型
func (r *CreateLibraryRequest) ToLibrary() *model.Library {
	library := &model.Library{
		Name:                              r.Name,
		Root:                              r.Root,
		ImportComicInfoBook:               boolPtr(true),
		ImportComicInfoSeries:             boolPtr(true),
		ImportComicInfoCollection:         boolPtr(true),
		ImportComicInfoReadList:           boolPtr(true),
		ImportComicInfoSeriesAppendVolume: boolPtr(true),
		ImportEpubBook:                    boolPtr(true),
		ImportEpubSeries:                  boolPtr(true),
		ImportMylarSeries:                 boolPtr(true),
		ImportLocalArtwork:                boolPtr(true),
		ImportBarcodeIsbn:                 boolPtr(false),
		ScanInterval:                      scanIntervalPtr(model.ScanIntervalDisabled),
		ScanCbx:                           boolPtr(true),
		ScanPdf:                           boolPtr(true),
		ScanEpub:                          boolPtr(true),
		RepairExtensions:                  boolPtr(false),
		ConvertToCbz:                      boolPtr(false),
		HashFiles:                         boolPtr(false),
		HashPages:                         boolPtr(false),
		AnalyzeDimensions:                 boolPtr(true),
		SeriesCover:                       seriesCoverPtr(model.SeriesCoverFirst),
		ScanDirectoryExclusions:           []string{"@eaDir", "#recycle", "@Recycle"},
	}

	r.applyOptionalLibraryFields(library)

	return library
}

// Patch 更新现有的 Library 模型 (PATCH 语义)
func (r *CreateLibraryRequest) Patch(library *model.Library) {
	assignStringIfNotEmpty(r.Name, &library.Name)
	assignStringIfNotEmpty(r.Root, &library.Root)
	r.applyOptionalLibraryFields(library)
}

func (r *CreateLibraryRequest) applyOptionalLibraryFields(library *model.Library) {
	assignBoolPtr(r.ImportComicInfoBook, &library.ImportComicInfoBook)
	assignBoolPtr(r.ImportComicInfoSeries, &library.ImportComicInfoSeries)
	assignBoolPtr(r.ImportComicInfoCollection, &library.ImportComicInfoCollection)
	assignBoolPtr(r.ImportComicInfoReadList, &library.ImportComicInfoReadList)
	assignBoolPtr(r.ImportComicInfoSeriesAppendVolume, &library.ImportComicInfoSeriesAppendVolume)
	assignBoolPtr(r.ImportEpubBook, &library.ImportEpubBook)
	assignBoolPtr(r.ImportEpubSeries, &library.ImportEpubSeries)
	assignBoolPtr(r.ImportMylarSeries, &library.ImportMylarSeries)
	assignBoolPtr(r.ImportLocalArtwork, &library.ImportLocalArtwork)
	assignBoolPtr(r.ImportBarcodeIsbn, &library.ImportBarcodeIsbn)
	assignBoolPtr(r.ScanForceModifiedTime, &library.ScanForceModifiedTime)
	assignScanInterval(r.ScanInterval, &library.ScanInterval)
	assignBoolPtr(r.ScanOnStartup, &library.ScanOnStartup)
	assignBoolPtr(r.ScanCbx, &library.ScanCbx)
	assignBoolPtr(r.ScanPdf, &library.ScanPdf)
	assignBoolPtr(r.ScanEpub, &library.ScanEpub)
	assignStringSliceIfPresent(r.ScanDirectoryExclusions, &library.ScanDirectoryExclusions)
	assignBoolPtr(r.HashFiles, &library.HashFiles)
	assignBoolPtr(r.HashPages, &library.HashPages)
	assignBoolPtr(r.HashKoreader, &library.HashKoreader)
	assignBoolPtr(r.RepairExtensions, &library.RepairExtensions)
	assignBoolPtr(r.ConvertToCbz, &library.ConvertToCbz)
	assignBoolPtr(r.EmptyTrashAfterScan, &library.EmptyTrashAfterScan)
	assignBoolPtr(r.AnalyzeDimensions, &library.AnalyzeDimensions)
	assignSeriesCover(r.SeriesCover, &library.SeriesCover)
	assignStringPtrIfPresent(r.OneshotsDirectory, &library.OneshotsDirectory)
}

// LibraryUpdateDTO 更新图书馆请求
type LibraryUpdateDTO struct {
	Name                              *string  `json:"name"`
	Root                              *string  `json:"root"`
	ImportComicInfoBook               *bool    `json:"importComicInfoBook"`
	ImportComicInfoSeries             *bool    `json:"importComicInfoSeries"`
	ImportComicInfoCollection         *bool    `json:"importComicInfoCollection"`
	ImportComicInfoReadList           *bool    `json:"importComicInfoReadList"`
	ImportComicInfoSeriesAppendVolume *bool    `json:"importComicInfoSeriesAppendVolume"`
	ImportEpubBook                    *bool    `json:"importEpubBook"`
	ImportEpubSeries                  *bool    `json:"importEpubSeries"`
	ImportMylarSeries                 *bool    `json:"importMylarSeries"`
	ImportLocalArtwork                *bool    `json:"importLocalArtwork"`
	ImportBarcodeIsbn                 *bool    `json:"importBarcodeIsbn"`
	ScanForceModifiedTime             *bool    `json:"scanForceModifiedTime"`
	ScanInterval                      *string  `json:"scanInterval"`
	ScanOnStartup                     *bool    `json:"scanOnStartup"`
	ScanCbx                           *bool    `json:"scanCbx"`
	ScanPdf                           *bool    `json:"scanPdf"`
	ScanEpub                          *bool    `json:"scanEpub"`
	ScanDirectoryExclusions           []string `json:"scanDirectoryExclusions"`
	RepairExtensions                  *bool    `json:"repairExtensions"`
	ConvertToCbz                      *bool    `json:"convertToCbz"`
	EmptyTrashAfterScan               *bool    `json:"emptyTrashAfterScan"`
	HashFiles                         *bool    `json:"hashFiles"`
	HashPages                         *bool    `json:"hashPages"`
	HashKoreader                      *bool    `json:"hashKoreader"`
	AnalyzeDimensions                 *bool    `json:"analyzeDimensions"`
	SeriesCover                       *string  `json:"seriesCover"`
	OneshotsDirectory                 *string  `json:"oneshotsDirectory"`
}

// ScanLibraryRequest 扫描图书馆请求
type ScanLibraryRequest struct {
	Deep         bool `json:"deep"`         // 深度扫描
	ForceAnalyze bool `json:"forceAnalyze"` // 强制重新分析所有书籍
}
