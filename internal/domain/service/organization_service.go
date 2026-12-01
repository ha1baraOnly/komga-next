package service

import (
	"context"
	"errors"
	"log"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ha1baraOnly/komga-next/internal/app/events"
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
)

// CollectionService 合集服务接口
type CollectionService interface {
	// Create 创建合集
	Create(ctx context.Context, name string, ordered bool, seriesIDs []string) (*model.SeriesCollection, error)

	// Update 更新合集
	Update(ctx context.Context, collection *model.SeriesCollection) error

	// Delete 删除合集
	Delete(ctx context.Context, id string) error

	// FindByID 根据 ID 查找合集
	FindByID(ctx context.Context, id string) (*model.SeriesCollection, error)

	// FindAll 查找所有合集
	FindAll(ctx context.Context, page, size int, libraryIDs []string) ([]*model.SeriesCollection, int64, error)

	// Search 搜索合集
	Search(ctx context.Context, query string, page, size int, libraryIDs []string) ([]*model.SeriesCollection, int64, error)

	// AddSeries 添加系列到合集
	AddSeries(ctx context.Context, collectionID, seriesID string) error

	// RemoveSeries 从合集移除系列
	RemoveSeries(ctx context.Context, collectionID, seriesID string) error

	// FindBySeriesID 根据系列 ID 查找包含该系列的合集
	FindBySeriesID(ctx context.Context, seriesID string) ([]*model.SeriesCollection, error)
}

// CollectionVisibilityService is the authorized read surface for user requests.
type CollectionVisibilityService interface {
	FindVisibleByID(ctx context.Context, id string, scope model.SearchContext) (*model.SeriesCollection, error)
	FindAllVisible(ctx context.Context, search string, page, size int, scope model.SearchContext, belongsLibraryIDs []string) ([]*model.SeriesCollection, int64, error)
	FindVisibleBySeriesID(ctx context.Context, seriesID string, scope model.SearchContext) ([]*model.SeriesCollection, error)
	GetVisibleSeries(ctx context.Context, id string, page, size int, scope model.SearchContext) ([]*model.Series, int64, error)
}

// CollectionServiceImpl 合集服务实现
type CollectionServiceImpl struct {
	collectionRepo repository.CollectionRepository
	seriesRepo     repository.SeriesRepository
	eventBus       *events.EventBus
}

// NewCollectionService 创建合集服务实例
func NewCollectionService(
	collectionRepo repository.CollectionRepository,
	seriesRepo repository.SeriesRepository,
	eventBus *events.EventBus,
) CollectionService {
	return &CollectionServiceImpl{
		collectionRepo: collectionRepo,
		seriesRepo:     seriesRepo,
		eventBus:       eventBus,
	}
}

func (s *CollectionServiceImpl) Create(ctx context.Context, name string, ordered bool, seriesIDs []string) (*model.SeriesCollection, error) {
	now := time.Now().UTC()
	collection := &model.SeriesCollection{
		ID:        uuid.NewString(),
		Name:      name,
		Ordered:   ordered,
		SeriesIDs: seriesIDs,
		CreatedAt: now,
		UpdatedAt: now,
	}

	if err := s.collectionRepo.Upsert(ctx, collection); err != nil {
		return nil, err
	}

	if s.eventBus != nil {
		s.eventBus.Publish(ctx, model.NewDomainEvent(model.DomainEventCollectionAdded, map[string]interface{}{
			"collectionId": collection.ID,
			"seriesIds":    collection.SeriesIDs,
		}))
	}

	return collection, nil
}

func (s *CollectionServiceImpl) Update(ctx context.Context, collection *model.SeriesCollection) error {
	if err := s.collectionRepo.Upsert(ctx, collection); err != nil {
		return err
	}
	if s.eventBus != nil {
		s.eventBus.Publish(ctx, model.NewDomainEvent(model.DomainEventCollectionUpdated, map[string]interface{}{
			"collectionId": collection.ID,
			"seriesIds":    collection.SeriesIDs,
		}))
	}
	return nil
}

func (s *CollectionServiceImpl) Delete(ctx context.Context, id string) error {
	collection, _ := s.collectionRepo.FindByID(ctx, id)
	if err := s.collectionRepo.Delete(ctx, id); err != nil {
		return err
	}
	if s.eventBus != nil && collection != nil {
		s.eventBus.Publish(ctx, model.NewDomainEvent(model.DomainEventCollectionDeleted, map[string]interface{}{
			"collectionId": collection.ID,
			"seriesIds":    collection.SeriesIDs,
		}))
	}
	return nil
}

func (s *CollectionServiceImpl) FindByID(ctx context.Context, id string) (*model.SeriesCollection, error) {
	return s.collectionRepo.FindByID(ctx, id)
}

func (s *CollectionServiceImpl) FindAll(ctx context.Context, page, size int, libraryIDs []string) ([]*model.SeriesCollection, int64, error) {
	return s.collectionRepo.FindAll(ctx, page, size, libraryIDs)
}

func (s *CollectionServiceImpl) Search(ctx context.Context, query string, page, size int, libraryIDs []string) ([]*model.SeriesCollection, int64, error) {
	return s.collectionRepo.Search(ctx, query, page, size, libraryIDs)
}

func (s *CollectionServiceImpl) AddSeries(ctx context.Context, collectionID, seriesID string) error {
	collection, err := s.collectionRepo.FindByID(ctx, collectionID)
	if err != nil {
		return err
	}

	// 检查系列是否存在
	_, err = s.seriesRepo.FindByID(ctx, seriesID)
	if err != nil {
		return err
	}

	// 检查是否已在合集中
	for _, id := range collection.SeriesIDs {
		if id == seriesID {
			return nil // 已存在，无需添加
		}
	}

	collection.SeriesIDs = append(collection.SeriesIDs, seriesID)
	collection.UpdatedAt = time.Now().UTC()
	return s.collectionRepo.Upsert(ctx, collection)
}

func (s *CollectionServiceImpl) RemoveSeries(ctx context.Context, collectionID, seriesID string) error {
	collection, err := s.collectionRepo.FindByID(ctx, collectionID)
	if err != nil {
		return err
	}

	// 移除系列
	newSeriesIDs := make([]string, 0)
	for _, id := range collection.SeriesIDs {
		if id != seriesID {
			newSeriesIDs = append(newSeriesIDs, id)
		}
	}

	collection.SeriesIDs = newSeriesIDs
	collection.UpdatedAt = time.Now().UTC()
	return s.collectionRepo.Upsert(ctx, collection)
}

func (s *CollectionServiceImpl) FindBySeriesID(ctx context.Context, seriesID string) ([]*model.SeriesCollection, error) {
	return s.collectionRepo.FindBySeriesID(ctx, seriesID)
}

func (s *CollectionServiceImpl) visibilityRepository(scope model.SearchContext) (repository.CollectionVisibilityRepository, error) {
	repo, ok := s.collectionRepo.(repository.CollectionVisibilityRepository)
	if !ok || strings.TrimSpace(scope.UserID) == "" {
		return nil, model.ErrAuthorizationUnavailable
	}
	return repo, nil
}

func (s *CollectionServiceImpl) FindVisibleByID(ctx context.Context, id string, scope model.SearchContext) (*model.SeriesCollection, error) {
	repo, err := s.visibilityRepository(scope)
	if err != nil {
		return nil, err
	}
	return repo.FindVisibleByID(ctx, id, scope)
}

func (s *CollectionServiceImpl) FindAllVisible(ctx context.Context, search string, page, size int, scope model.SearchContext, belongsLibraryIDs []string) ([]*model.SeriesCollection, int64, error) {
	repo, err := s.visibilityRepository(scope)
	if err != nil {
		return nil, 0, err
	}
	return repo.FindAllVisible(ctx, search, page, size, scope, belongsLibraryIDs)
}

func (s *CollectionServiceImpl) FindVisibleBySeriesID(ctx context.Context, seriesID string, scope model.SearchContext) ([]*model.SeriesCollection, error) {
	repo, err := s.visibilityRepository(scope)
	if err != nil {
		return nil, err
	}
	return repo.FindVisibleBySeriesID(ctx, seriesID, scope)
}

func (s *CollectionServiceImpl) GetVisibleSeries(ctx context.Context, id string, page, size int, scope model.SearchContext) ([]*model.Series, int64, error) {
	collection, err := s.FindVisibleByID(ctx, id, scope)
	if err != nil {
		return nil, 0, err
	}
	if collection == nil {
		return nil, 0, model.ErrCollectionNotFound
	}
	ids := pageVisibleIDs(collection.SeriesIDs, page, size)
	if len(ids) == 0 {
		return []*model.Series{}, int64(len(collection.SeriesIDs)), nil
	}
	if s.seriesRepo == nil {
		return nil, 0, model.ErrAuthorizationUnavailable
	}
	seriesList, err := s.seriesRepo.FindAllByIDs(ctx, ids)
	if err != nil {
		return nil, 0, err
	}
	byID := make(map[string]*model.Series, len(seriesList))
	for _, series := range seriesList {
		if series != nil {
			byID[series.ID] = series
		}
	}
	ordered := make([]*model.Series, 0, len(ids))
	for _, seriesID := range ids {
		if series := byID[seriesID]; series != nil {
			ordered = append(ordered, series)
		}
	}
	return ordered, int64(len(collection.SeriesIDs)), nil
}

// ReadListService 阅读列表服务接口
type ReadListService interface {
	// Create 创建阅读列表
	Create(ctx context.Context, name, summary string, bookIDs []string) (*model.ReadList, error)

	// Update 更新阅读列表
	Update(ctx context.Context, readList *model.ReadList) error

	// Delete 删除阅读列表
	Delete(ctx context.Context, id string) error

	// FindByID 根据 ID 查找阅读列表
	FindByID(ctx context.Context, id string) (*model.ReadList, error)

	// FindAll 查找所有阅读列表
	FindAll(ctx context.Context, page, size int, libraryIDs []string) ([]*model.ReadList, int64, error)

	// Search 搜索阅读列表
	Search(ctx context.Context, query string, page, size int, libraryIDs []string) ([]*model.ReadList, int64, error)

	// AddBook 添加书籍到阅读列表
	AddBook(ctx context.Context, readListID, bookID string) error

	// AddBookToReadList adds a book to a read list by name, creating the read list if needed.
	AddBookToReadList(ctx context.Context, readListName string, book *model.Book, numberInList *int) error

	// RemoveBook 从阅读列表移除书籍
	RemoveBook(ctx context.Context, readListID, bookID string) error

	// GetBooks 获取阅读列表中的书籍
	GetBooks(ctx context.Context, readListID string, page, size int) ([]*model.Book, int64, error)

	// MatchComicRack 匹配 ComicRack 阅读列表
	MatchComicRack(ctx context.Context, requests []ReadListMatchRequest) ([]ReadListMatchResult, error)

	// MatchComicRackRequest matches a parsed ComicRack CBL request.
	MatchComicRackRequest(ctx context.Context, request *model.ComicRackReadListRequest) (*model.ReadListRequestMatch, error)
}

// ReadListVisibilityService requires an explicit scope for every user read.
type ReadListVisibilityService interface {
	FindVisibleByID(ctx context.Context, id string, scope model.SearchContext) (*model.ReadList, error)
	FindAllVisible(ctx context.Context, search string, page, size int, scope model.SearchContext, belongsLibraryIDs []string) ([]*model.ReadList, int64, error)
	FindVisibleByBookID(ctx context.Context, bookID string, scope model.SearchContext) ([]*model.ReadList, error)
	GetVisibleBooks(ctx context.Context, id string, page, size int, scope model.SearchContext) ([]*model.Book, int64, error)
	GetVisibleNextBook(ctx context.Context, id, bookID string, scope model.SearchContext) (*model.Book, error)
	GetVisiblePreviousBook(ctx context.Context, id, bookID string, scope model.SearchContext) (*model.Book, error)
	GetVisibleBooksToMark(ctx context.Context, id string, lastBookRead int, scope model.SearchContext) ([]*model.Book, error)
}

// ReadListMatchRequest 阅读列表匹配请求
type ReadListMatchRequest struct {
	Name  string
	Books []ReadListBookEntry
}

// ReadListMatchResult 阅读列表匹配结果
type ReadListMatchResult struct {
	Name    string
	Matches []MatchResult
}

// ReadListServiceImpl 阅读列表服务实现
type ReadListServiceImpl struct {
	readListRepo        repository.ReadListRepository
	readListRequestRepo repository.ReadListRequestRepository
	bookRepo            repository.BookRepository
	seriesRepo          repository.SeriesRepository
	bookMetadataRepo    repository.BookMetadataRepository
	mediaRepo           repository.MediaRepository
	eventBus            *events.EventBus
}

// ReadListServiceOption configures optional read list service dependencies.
type ReadListServiceOption func(*ReadListServiceImpl)

// WithReadListRequestRepository injects the repository-backed ComicRack matcher.
func WithReadListRequestRepository(repo repository.ReadListRequestRepository) ReadListServiceOption {
	return func(s *ReadListServiceImpl) {
		s.readListRequestRepo = repo
	}
}

// WithReadListBookMetadataRepository injects the book metadata repository used to
// enrich books returned by read list endpoints.
func WithReadListBookMetadataRepository(repo repository.BookMetadataRepository) ReadListServiceOption {
	return func(s *ReadListServiceImpl) {
		s.bookMetadataRepo = repo
	}
}

// WithReadListMediaRepository injects the media repository used to
// enrich books returned by read list endpoints.
func WithReadListMediaRepository(repo repository.MediaRepository) ReadListServiceOption {
	return func(s *ReadListServiceImpl) {
		s.mediaRepo = repo
	}
}

// NewReadListService 创建阅读列表服务实例
func NewReadListService(
	readListRepo repository.ReadListRepository,
	bookRepo repository.BookRepository,
	seriesRepo repository.SeriesRepository,
	eventBus *events.EventBus,
	opts ...ReadListServiceOption,
) ReadListService {
	s := &ReadListServiceImpl{
		readListRepo: readListRepo,
		bookRepo:     bookRepo,
		seriesRepo:   seriesRepo,
		eventBus:     eventBus,
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

func (s *ReadListServiceImpl) Create(ctx context.Context, name, summary string, bookIDs []string) (*model.ReadList, error) {
	now := time.Now()
	readList := &model.ReadList{
		ID:        uuid.New().String(),
		Name:      name,
		Summary:   summary,
		BookIDs:   bookIDs,
		Ordered:   true,
		CreatedAt: now,
		UpdatedAt: now,
	}

	if err := s.readListRepo.Upsert(ctx, readList); err != nil {
		return nil, err
	}

	if s.eventBus != nil {
		s.eventBus.Publish(ctx, model.ReadListAddedEvent(readList))
	}

	return readList, nil
}

func (s *ReadListServiceImpl) Update(ctx context.Context, readList *model.ReadList) error {
	if err := s.readListRepo.Upsert(ctx, readList); err != nil {
		return err
	}
	if s.eventBus != nil {
		s.eventBus.Publish(ctx, model.ReadListUpdatedEvent(readList))
	}
	return nil
}

func (s *ReadListServiceImpl) Delete(ctx context.Context, id string) error {
	readList, err := s.readListRepo.FindByID(ctx, id)
	if err != nil {
		return err
	}

	if err := s.readListRepo.Delete(ctx, id); err != nil {
		return err
	}

	s.eventBus.Publish(ctx, model.ReadListDeletedEvent(readList))
	return nil
}

func (s *ReadListServiceImpl) FindByID(ctx context.Context, id string) (*model.ReadList, error) {
	return s.readListRepo.FindByID(ctx, id)
}

func (s *ReadListServiceImpl) FindAll(ctx context.Context, page, size int, libraryIDs []string) ([]*model.ReadList, int64, error) {
	return s.readListRepo.FindAll(ctx, page, size, libraryIDs)
}

func (s *ReadListServiceImpl) Search(ctx context.Context, query string, page, size int, libraryIDs []string) ([]*model.ReadList, int64, error) {
	return s.readListRepo.Search(ctx, query, page, size, libraryIDs)
}

func (s *ReadListServiceImpl) visibilityRepository(scope model.SearchContext) (repository.ReadListVisibilityRepository, error) {
	repo, ok := s.readListRepo.(repository.ReadListVisibilityRepository)
	if !ok || strings.TrimSpace(scope.UserID) == "" {
		return nil, model.ErrAuthorizationUnavailable
	}
	return repo, nil
}

func (s *ReadListServiceImpl) FindVisibleByID(ctx context.Context, id string, scope model.SearchContext) (*model.ReadList, error) {
	repo, err := s.visibilityRepository(scope)
	if err != nil {
		return nil, err
	}
	return repo.FindVisibleByID(ctx, id, scope)
}

func (s *ReadListServiceImpl) FindAllVisible(ctx context.Context, search string, page, size int, scope model.SearchContext, belongsLibraryIDs []string) ([]*model.ReadList, int64, error) {
	repo, err := s.visibilityRepository(scope)
	if err != nil {
		return nil, 0, err
	}
	return repo.FindAllVisible(ctx, search, page, size, scope, belongsLibraryIDs)
}

func (s *ReadListServiceImpl) FindVisibleByBookID(ctx context.Context, bookID string, scope model.SearchContext) ([]*model.ReadList, error) {
	repo, err := s.visibilityRepository(scope)
	if err != nil {
		return nil, err
	}
	return repo.FindVisibleByBookID(ctx, bookID, scope)
}

func (s *ReadListServiceImpl) GetVisibleBooks(ctx context.Context, id string, page, size int, scope model.SearchContext) ([]*model.Book, int64, error) {
	readList, err := s.FindVisibleByID(ctx, id, scope)
	if err != nil {
		return nil, 0, err
	}
	if readList == nil {
		return nil, 0, model.ErrReadListNotFound
	}
	books, err := s.loadVisibleBooks(ctx, pageVisibleIDs(readList.BookIDs, page, size))
	if err != nil {
		return nil, 0, err
	}
	return books, int64(len(readList.BookIDs)), nil
}

func (s *ReadListServiceImpl) loadVisibleBooks(ctx context.Context, ids []string) ([]*model.Book, error) {
	if len(ids) == 0 {
		return []*model.Book{}, nil
	}
	if s.bookRepo == nil {
		return nil, model.ErrAuthorizationUnavailable
	}
	books, err := s.bookRepo.FindAllByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	// Upstream parity: list endpoints return fully hydrated books. Without this the
	// DTOs fall back to raw file names, empty metadata numbers and UNKNOWN media,
	// which breaks the read list jump menu (series/number/title) and card rendering.
	if len(books) > 0 && (s.bookMetadataRepo != nil || s.mediaRepo != nil) {
		bookIDs := ids
		if s.bookMetadataRepo != nil {
			metadatas, metaErr := s.bookMetadataRepo.FindAllByBookIDs(ctx, bookIDs)
			if metaErr != nil {
				log.Printf("[WARN] ReadListService.loadVisibleBooks metadata degraded, err=%v", metaErr)
			}
			metadataMap := make(map[string]*model.BookMetadata)
			for _, m := range metadatas {
				metadataMap[m.BookID] = m
			}
			for _, book := range books {
				book.Metadata = metadataMap[book.ID]
			}
		}
		if s.mediaRepo != nil {
			medias, mediaErr := s.mediaRepo.FindAllByBookIDs(ctx, bookIDs)
			if mediaErr != nil {
				log.Printf("[WARN] ReadListService.loadVisibleBooks media degraded, err=%v", mediaErr)
			}
			mediaMap := make(map[string]*model.Media)
			for _, m := range medias {
				mediaMap[m.BookID] = m
			}
			for _, book := range books {
				book.Media = mediaMap[book.ID]
			}
		}
	}
	return orderBooksByIDs(books, ids), nil
}

func (s *ReadListServiceImpl) GetVisibleNextBook(ctx context.Context, id, bookID string, scope model.SearchContext) (*model.Book, error) {
	return s.getVisibleAdjacentBook(ctx, id, bookID, 1, scope)
}

func (s *ReadListServiceImpl) GetVisiblePreviousBook(ctx context.Context, id, bookID string, scope model.SearchContext) (*model.Book, error) {
	return s.getVisibleAdjacentBook(ctx, id, bookID, -1, scope)
}

func (s *ReadListServiceImpl) getVisibleAdjacentBook(ctx context.Context, id, bookID string, offset int, scope model.SearchContext) (*model.Book, error) {
	readList, err := s.FindVisibleByID(ctx, id, scope)
	if err != nil {
		return nil, err
	}
	if readList == nil {
		return nil, model.ErrReadListNotFound
	}
	for i, memberID := range readList.BookIDs {
		if memberID != bookID {
			continue
		}
		index := i + offset
		if index < 0 || index >= len(readList.BookIDs) {
			return nil, model.ErrBookNotFound
		}
		books, err := s.loadVisibleBooks(ctx, []string{readList.BookIDs[index]})
		if err != nil {
			return nil, err
		}
		if len(books) == 0 {
			return nil, model.ErrBookNotFound
		}
		return books[0], nil
	}
	return nil, model.ErrBookNotFound
}

func (s *ReadListServiceImpl) GetVisibleBooksToMark(ctx context.Context, id string, lastBookRead int, scope model.SearchContext) ([]*model.Book, error) {
	readList, err := s.FindVisibleByID(ctx, id, scope)
	if err != nil {
		return nil, err
	}
	if readList == nil {
		return nil, model.ErrReadListNotFound
	}
	if lastBookRead <= 0 {
		return []*model.Book{}, nil
	}
	return s.loadVisibleBooks(ctx, pageVisibleIDs(readList.BookIDs, 0, lastBookRead))
}

func pageVisibleIDs(ids []string, page, size int) []string {
	if size <= 0 {
		return ids
	}
	if page < 0 {
		page = 0
	}
	if page > len(ids)/size {
		return nil
	}
	start := page * size
	if start >= len(ids) {
		return nil
	}
	end := start + size
	if end < start || end > len(ids) {
		end = len(ids)
	}
	return ids[start:end]
}

func (s *ReadListServiceImpl) AddBook(ctx context.Context, readListID, bookID string) error {
	readList, err := s.readListRepo.FindByID(ctx, readListID)
	if err != nil {
		return err
	}

	_, err = s.bookRepo.FindByID(ctx, bookID)
	if err != nil {
		return err
	}

	for _, id := range readList.BookIDs {
		if id == bookID {
			return nil
		}
	}

	appendReadListBook(readList, bookID, nil)
	if err := s.readListRepo.Upsert(ctx, readList); err != nil {
		return err
	}

	if s.eventBus != nil {
		s.eventBus.Publish(ctx, model.ReadListUpdatedEvent(readList))
	}
	return nil
}

func (s *ReadListServiceImpl) AddBookToReadList(ctx context.Context, readListName string, book *model.Book, numberInList *int) error {
	readListName = strings.TrimSpace(readListName)
	if readListName == "" || book == nil || strings.TrimSpace(book.ID) == "" {
		return nil
	}

	existing, err := s.readListRepo.FindByName(ctx, readListName)
	if err != nil {
		if errors.Is(err, model.ErrReadListNotFound) {
			number := 0
			if numberInList != nil {
				number = *numberInList
			}
			now := time.Now()
			readList := &model.ReadList{
				ID:          uuid.New().String(),
				Name:        readListName,
				Summary:     "",
				BookIDs:     model.StringSlice{book.ID},
				BookNumbers: []int{number},
				Ordered:     true,
				CreatedAt:   now,
				UpdatedAt:   now,
			}
			createErr := s.readListRepo.Upsert(ctx, readList)
			if createErr == nil && s.eventBus != nil {
				s.eventBus.Publish(ctx, model.ReadListAddedEvent(readList))
			}
			return createErr
		}
		return err
	}

	for _, id := range existing.BookIDs {
		if id == book.ID {
			return nil
		}
	}

	appendReadListBook(existing, book.ID, numberInList)
	existing.UpdatedAt = time.Now()
	if err := s.readListRepo.Upsert(ctx, existing); err != nil {
		return err
	}

	if s.eventBus != nil {
		s.eventBus.Publish(ctx, model.ReadListUpdatedEvent(existing))
	}
	return nil
}

type readListBookEntry struct {
	number int
	bookID string
}

func appendReadListBook(readList *model.ReadList, bookID string, numberInList *int) {
	entries := readListBookEntries(readList)
	nextNumber := nextReadListBookNumber(entries, numberInList)
	entries = append(entries, readListBookEntry{number: nextNumber, bookID: bookID})
	sort.SliceStable(entries, func(i, j int) bool {
		return entries[i].number < entries[j].number
	})

	replaceReadListBooks(readList, entries)
}

func removeReadListBook(readList *model.ReadList, bookID string) {
	entries := readListBookEntries(readList)
	next := make([]readListBookEntry, 0, len(entries))
	for _, entry := range entries {
		if entry.bookID != bookID {
			next = append(next, entry)
		}
	}

	replaceReadListBooks(readList, next)
}

func replaceReadListBooks(readList *model.ReadList, entries []readListBookEntry) {
	readList.BookIDs = make(model.StringSlice, 0, len(entries))
	readList.BookNumbers = make([]int, 0, len(entries))
	for _, entry := range entries {
		readList.BookIDs = append(readList.BookIDs, entry.bookID)
		readList.BookNumbers = append(readList.BookNumbers, entry.number)
	}
}

func readListBookEntries(readList *model.ReadList) []readListBookEntry {
	entries := make([]readListBookEntry, 0, len(readList.BookIDs))
	for i, bookID := range readList.BookIDs {
		number := i
		if i < len(readList.BookNumbers) {
			number = readList.BookNumbers[i]
		}
		entries = append(entries, readListBookEntry{number: number, bookID: bookID})
	}
	return entries
}

func nextReadListBookNumber(entries []readListBookEntry, numberInList *int) int {
	lastNumber := -1
	occupied := make(map[int]struct{}, len(entries))
	for i, entry := range entries {
		if i == 0 || entry.number > lastNumber {
			lastNumber = entry.number
		}
		occupied[entry.number] = struct{}{}
	}

	if numberInList != nil {
		if _, ok := occupied[*numberInList]; !ok {
			return *numberInList
		}
	}
	return lastNumber + 1
}

func (s *ReadListServiceImpl) RemoveBook(ctx context.Context, readListID, bookID string) error {
	readList, err := s.readListRepo.FindByID(ctx, readListID)
	if err != nil {
		return err
	}

	removeReadListBook(readList, bookID)
	if err := s.readListRepo.Upsert(ctx, readList); err != nil {
		return err
	}

	if s.eventBus != nil {
		s.eventBus.Publish(ctx, model.ReadListUpdatedEvent(readList))
	}
	return nil
}

func (s *ReadListServiceImpl) GetBooks(ctx context.Context, readListID string, page, size int) ([]*model.Book, int64, error) {
	// 检查 ReadList 是否存在
	readList, err := s.readListRepo.FindByID(ctx, readListID)
	if err != nil {
		return nil, 0, err
	}

	// 如果没有书籍，直接返回空
	if len(readList.BookIDs) == 0 {
		return []*model.Book{}, 0, nil
	}

	// 分页处理
	start := page * size
	if start >= len(readList.BookIDs) {
		return []*model.Book{}, int64(len(readList.BookIDs)), nil
	}
	end := start + size
	if end > len(readList.BookIDs) {
		end = len(readList.BookIDs)
	}

	pagedIDs := readList.BookIDs[start:end]

	// BookRepository.FindAllByIDs 应该支持 strings argument
	books, err := s.bookRepo.FindAllByIDs(ctx, pagedIDs)
	if err != nil {
		return nil, 0, err
	}

	return orderBooksByIDs(books, pagedIDs), int64(len(readList.BookIDs)), nil
}

func (s *ReadListServiceImpl) MatchComicRack(ctx context.Context, requests []ReadListMatchRequest) ([]ReadListMatchResult, error) {
	matcher := NewReadListMatcher()
	results := make([]ReadListMatchResult, len(requests))

	for i, req := range requests {
		allCandidateBooks := s.findComicRackCandidateBooks(ctx, req.Books)
		matches := matcher.MatchBooks(req.Books, allCandidateBooks)
		results[i] = ReadListMatchResult{
			Name:    req.Name,
			Matches: matches,
		}
	}

	return results, nil
}

func orderBooksByIDs(books []*model.Book, ids []string) []*model.Book {
	byID := make(map[string]*model.Book, len(books))
	for _, book := range books {
		if book != nil {
			byID[book.ID] = book
		}
	}

	ordered := make([]*model.Book, 0, len(ids))
	for _, id := range ids {
		if book := byID[id]; book != nil {
			ordered = append(ordered, book)
		}
	}
	return ordered
}

func (s *ReadListServiceImpl) MatchComicRackRequest(ctx context.Context, request *model.ComicRackReadListRequest) (*model.ReadListRequestMatch, error) {
	if request == nil {
		request = &model.ComicRackReadListRequest{}
	}

	name := strings.TrimSpace(request.Name)
	result := &model.ReadListRequestMatch{
		ReadListMatch: model.ReadListMatch{Name: name},
		Requests:      make([]model.ReadListRequestBookMatches, 0, len(request.Books)),
		ErrorCode:     "",
	}

	if s.readListRepo != nil && name != "" {
		if _, err := s.readListRepo.FindByName(ctx, name); err == nil {
			result.ReadListMatch.ErrorCode = "ERR_1009"
		} else if !errors.Is(err, model.ErrReadListNotFound) {
			return nil, err
		}
	}

	if s.readListRequestRepo != nil {
		matches, err := s.readListRequestRepo.MatchBookRequests(ctx, request.Books)
		if err != nil {
			return nil, err
		}
		result.Requests = matches
		return result, nil
	}

	for _, book := range request.Books {
		entry := ReadListBookEntry{
			Series:        firstComicRackSeries(book.Series),
			SeriesAliases: book.Series,
			Number:        book.Number,
		}
		result.Requests = append(result.Requests, model.ReadListRequestBookMatches{
			Request: book,
			Matches: s.matchComicRackBookRequest(ctx, entry),
		})
	}

	return result, nil
}

func firstComicRackSeries(series []string) string {
	for _, candidate := range series {
		if candidate = strings.TrimSpace(candidate); candidate != "" {
			return candidate
		}
	}
	return ""
}

func (s *ReadListServiceImpl) matchComicRackBookRequest(ctx context.Context, entry ReadListBookEntry) []model.ReadListRequestBookMatch {
	matcher := NewReadListMatcher()
	candidates := s.findComicRackCandidateBooks(ctx, []ReadListBookEntry{entry})
	bySeries := make(map[string]*model.ReadListRequestBookMatch)
	order := make([]string, 0)

	for _, book := range candidates {
		if !matcher.isExactMatch(entry, book) || book.Series == nil {
			continue
		}

		seriesID := book.Series.ID
		match := bySeries[seriesID]
		if match == nil {
			match = &model.ReadListRequestBookMatch{
				Series: model.ReadListRequestBookMatchSeries{
					ID:          seriesID,
					Title:       comicRackSeriesTitle(book.Series),
					ReleaseDate: nil,
				},
			}
			bySeries[seriesID] = match
			order = append(order, seriesID)
		}

		match.Books = append(match.Books, model.ReadListRequestBookMatchBook{
			ID:     book.ID,
			Number: bookNumberForComicRackMatch(book),
			Title:  comicRackBookTitle(book),
		})
	}

	matches := make([]model.ReadListRequestBookMatch, 0, len(order))
	for _, seriesID := range order {
		matches = append(matches, *bySeries[seriesID])
	}
	return matches
}

func (s *ReadListServiceImpl) findComicRackCandidateBooks(ctx context.Context, entries []ReadListBookEntry) []model.Book {
	if s.seriesRepo == nil || s.bookRepo == nil {
		return nil
	}

	orderedSeriesNames := collectComicRackSeriesNames(entries)
	var allCandidateBooks []model.Book
	seenSeries := make(map[string]struct{})
	for _, seriesName := range orderedSeriesNames {
		allCandidateBooks = append(allCandidateBooks, s.findComicRackCandidateBooksForSeries(ctx, seriesName, seenSeries)...)
	}

	return allCandidateBooks
}

func collectComicRackSeriesNames(entries []ReadListBookEntry) []string {
	seriesNames := make(map[string]struct{})
	for _, entry := range entries {
		for _, seriesName := range entry.candidateSeries() {
			seriesNames[seriesName] = struct{}{}
		}
	}
	orderedSeriesNames := make([]string, 0, len(seriesNames))
	for seriesName := range seriesNames {
		orderedSeriesNames = append(orderedSeriesNames, seriesName)
	}
	sort.Strings(orderedSeriesNames)
	return orderedSeriesNames
}

func (s *ReadListServiceImpl) findComicRackCandidateBooksForSeries(ctx context.Context, seriesName string, seenSeries map[string]struct{}) []model.Book {
	seriesList, err := s.seriesRepo.FindAllByTitleContaining(ctx, seriesName)
	if err != nil {
		return nil
	}

	var candidates []model.Book
	for _, series := range seriesList {
		if !shouldUseComicRackSeries(series, seriesName, seenSeries) {
			continue
		}
		seenSeries[series.ID] = struct{}{}
		candidates = append(candidates, s.findComicRackBooksForSeries(ctx, series)...)
	}
	return candidates
}

func shouldUseComicRackSeries(series *model.Series, candidate string, seenSeries map[string]struct{}) bool {
	if series == nil {
		return false
	}
	if _, ok := seenSeries[series.ID]; ok {
		return false
	}
	return comicRackSeriesMatches(series, candidate)
}

func (s *ReadListServiceImpl) findComicRackBooksForSeries(ctx context.Context, series *model.Series) []model.Book {
	books, err := s.bookRepo.FindAllBySeriesID(ctx, series.ID)
	if err != nil {
		return nil
	}

	candidates := make([]model.Book, 0, len(books))
	for _, b := range books {
		if b == nil {
			continue
		}
		book := *b
		book.Series = series
		if book.Metadata == nil {
			book.Metadata = &model.BookMetadata{
				BookID: book.ID,
				Title:  book.Name,
				Number: strconv.FormatFloat(book.Number, 'f', -1, 64),
			}
		}
		candidates = append(candidates, book)
	}
	return candidates
}

func comicRackSeriesMatches(series *model.Series, candidate string) bool {
	candidate = strings.TrimSpace(candidate)
	if candidate == "" || series == nil {
		return false
	}
	if strings.EqualFold(series.Name, candidate) {
		return true
	}
	return series.Metadata != nil && strings.EqualFold(series.Metadata.Title, candidate)
}

func comicRackSeriesTitle(series *model.Series) string {
	if series.Metadata != nil && strings.TrimSpace(series.Metadata.Title) != "" {
		return series.Metadata.Title
	}
	return series.Name
}

func comicRackBookTitle(book model.Book) string {
	if book.Metadata != nil && strings.TrimSpace(book.Metadata.Title) != "" {
		return book.Metadata.Title
	}
	return book.Name
}
