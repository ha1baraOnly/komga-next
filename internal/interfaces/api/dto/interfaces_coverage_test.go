package dto

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

func TestCommonDTOUtilities(t *testing.T) {
	t.Run("utc time marshal/unmarshal", func(t *testing.T) {
		zero, err := UTCTime(time.Time{}).MarshalJSON()
		if err != nil || string(zero) != "null" {
			t.Fatalf("zero marshal=%s err=%v", string(zero), err)
		}

		now := time.Date(2026, 2, 12, 10, 20, 30, 0, time.UTC)
		b, err := UTCTime(now).MarshalJSON()
		if err != nil {
			t.Fatalf("marshal err=%v", err)
		}
		if string(b) != `"2026-02-12T10:20:30Z"` {
			t.Fatalf("marshal got=%s", string(b))
		}

		var parsed UTCTime
		if err := parsed.UnmarshalJSON([]byte(`"2026-02-12T10:20:30Z"`)); err != nil {
			t.Fatalf("unmarshal err=%v", err)
		}
		if !parsed.Time().Equal(now) {
			t.Fatalf("parsed=%v", parsed.Time())
		}

		if err := parsed.UnmarshalJSON([]byte(`""`)); err != nil {
			t.Fatalf("empty unmarshal err=%v", err)
		}
	})

	t.Run("float number marshal/unmarshal", func(t *testing.T) {
		b, _ := FloatNumber(1).MarshalJSON()
		if string(b) != "1.0" {
			t.Fatalf("marshal int got=%s", string(b))
		}
		b, _ = FloatNumber(1.25).MarshalJSON()
		if string(b) != "1.25" {
			t.Fatalf("marshal float got=%s", string(b))
		}

		var f FloatNumber
		if err := f.UnmarshalJSON([]byte("2.5")); err != nil {
			t.Fatalf("unmarshal err=%v", err)
		}
		if float64(f) != 2.5 {
			t.Fatalf("f=%v", f)
		}
	})

	t.Run("page request and page response", func(t *testing.T) {
		pr := PageRequest{Page: -1, Size: 200}
		if pr.GetPage() != 0 || pr.GetSize() != 100 {
			t.Fatalf("page/size=%d/%d", pr.GetPage(), pr.GetSize())
		}
		pr = PageRequest{Page: 3, Size: 0}
		if pr.GetSize() != 20 {
			t.Fatalf("default size=%d", pr.GetSize())
		}

		resp := NewPageResponse([]int{1, 2}, 21, 1, 10)
		if resp.TotalPages != 3 || resp.Number != 1 || resp.NumberOfElements != 2 || resp.First {
			t.Fatalf("resp=%+v", resp)
		}
		if resp.Pageable.Offset != 10 || !resp.Last && resp.TotalPages == 0 {
			t.Fatalf("pageable=%+v", resp.Pageable)
		}

		unpaged := NewPageResponse([]int{1, 2, 3}, 3, -1, -1)
		if unpaged.TotalPages != 1 || unpaged.Number != 0 || unpaged.Size != 3 {
			t.Fatalf("unpaged resp=%+v", unpaged)
		}
		if !unpaged.First || !unpaged.Last || unpaged.Pageable.Paged || !unpaged.Pageable.Unpaged {
			t.Fatalf("unpaged flags=%+v", unpaged.Pageable)
		}
		if unpaged.Pageable.PageSize != 3 || unpaged.Pageable.Offset != 0 {
			t.Fatalf("unpaged pageable=%+v", unpaged.Pageable)
		}

		emptyUnpaged := NewPageResponse([]int{}, 0, -1, -1)
		if emptyUnpaged.TotalPages != 0 || !emptyUnpaged.Empty || !emptyUnpaged.Pageable.Unpaged {
			t.Fatalf("empty unpaged resp=%+v", emptyUnpaged)
		}

		sorted := NewPageResponseWithSort([]int{1}, 1, 0, 10, true)
		if !sorted.Sort.Sorted || sorted.Sort.Unsorted {
			t.Fatalf("sort=%+v", sorted.Sort)
		}
	})

	t.Run("responses and validation", func(t *testing.T) {
		s := SuccessResponse(map[string]int{"ok": 1})
		if s.Code != 200 {
			t.Fatalf("success=%+v", s)
		}
		e := ErrorResponse(400, "bad")
		if e.Code != 400 || e.Message != "bad" {
			t.Fatalf("error=%+v", e)
		}

		v := NewValidationErrorResponse([]Violation{{FieldName: "a", Message: "m"}})
		if len(v.Violations) != 1 {
			t.Fatalf("violations=%+v", v)
		}
		single := NewSingleValidationError("f", "x")
		if single.Violations[0].FieldName != "f" {
			t.Fatalf("single=%+v", single)
		}
	})

	t.Run("task/read progress/util funcs", func(t *testing.T) {
		now := time.Date(2026, 2, 12, 1, 2, 3, 0, time.UTC)
		progress := &model.ReadProgress{Page: 5, Completed: true, ReadDate: now, CreatedAt: now, UpdatedAt: now}
		rp := ToReadProgressDTO(progress)
		if rp == nil || rp.Page != 5 || !rp.Completed {
			t.Fatalf("rp=%+v", rp)
		}
		if ToReadProgressDTO(nil) != nil {
			t.Fatalf("nil progress should return nil")
		}

		gid := "g1"
		task := &model.Task{ID: "t1", Type: model.TaskTypeScanLibrary, Status: model.TaskStatusPending, Priority: 3, GroupID: &gid, Message: "m", CreatedAt: now}
		td := ToTaskDTO(task)
		if td.ID != "t1" || td.GroupID != "g1" || td.Priority != "3" {
			t.Fatalf("td=%+v", td)
		}

		if formatFileSize(500) != "500 B" || ByteCountSI(1200) == "" {
			t.Fatalf("format funcs")
		}
		if nilIfEmpty("") != nil || stringPtr("") != nil {
			t.Fatalf("nil helpers")
		}
		if p := parseDate(nil); p != nil {
			t.Fatalf("parseDate nil")
		}
		d := "2026-02-12"
		if p := parseDate(&d); p == nil || p.Format("2006-01-02") != d {
			t.Fatalf("parseDate=%v", p)
		}
		if s := formatDatePtr(nil); s != nil {
			t.Fatalf("formatDatePtr nil")
		}
		if s := formatDatePtr(&now); s == nil || *s != "2026-02-12" {
			t.Fatalf("formatDatePtr=%v", s)
		}
		if !parseTimeUTC("not-a-time").Time().IsZero() {
			t.Fatalf("parseTimeUTC invalid should be zero")
		}
		if getFileName("/a/b/c.txt") != "c.txt" || getFileName("c.txt") != "c.txt" {
			t.Fatalf("getFileName")
		}
	})

	t.Run("utc helpers and size boundaries", func(t *testing.T) {
		now := time.Date(2026, 2, 12, 1, 2, 3, 0, time.UTC)

		ut := ToUTCTime(now)
		if !ut.Time().Equal(now) {
			t.Fatalf("ToUTCTime=%v", ut.Time())
		}

		if ptr := ToUTCTimePtr(nil); ptr != nil {
			t.Fatalf("ToUTCTimePtr nil should return nil")
		}
		ptr := ToUTCTimePtr(&now)
		if ptr == nil || !ptr.Time().Equal(now) {
			t.Fatalf("ToUTCTimePtr=%v", ptr)
		}

		if got := formatFileSize(1024); got != "1.0 KiB" {
			t.Fatalf("formatFileSize 1KiB=%s", got)
		}
		if got := formatFileSize(1024 * 1024); got != "1.0 MiB" {
			t.Fatalf("formatFileSize 1MiB=%s", got)
		}

		if got := ByteCountSI(999); got != "999 B" {
			t.Fatalf("ByteCountSI 999=%s", got)
		}
		if got := ByteCountSI(1000); got != "1.0 kB" {
			t.Fatalf("ByteCountSI 1000=%s", got)
		}
		if got := ByteCountSI(1500); got != "1.5 kB" {
			t.Fatalf("ByteCountSI 1500=%s", got)
		}
	})
}

func TestLibraryUserCollectionThumbnailDTOs(t *testing.T) {
	t.Run("library helpers and conversion", func(t *testing.T) {
		if boolValue(nil) {
			t.Fatalf("boolValue nil")
		}
		if !boolValueDefaultTrue(nil) {
			t.Fatalf("boolValueDefaultTrue nil")
		}
		if !*boolPtr(true) {
			t.Fatalf("boolPtr")
		}
		if scanIntervalValue(nil) != "" || seriesCoverValue(nil) != "" {
			t.Fatalf("nil enum values")
		}
		interval := model.ScanIntervalDaily
		cover := model.SeriesCoverLast
		if *scanIntervalPtr(interval) != interval || *seriesCoverPtr(cover) != cover {
			t.Fatalf("enum ptrs")
		}

		unavailable := time.Now()
		lib := &model.Library{
			ID: "l1", Name: "Main", Root: "/tmp",
			ImportComicInfoBook: boolPtr(true),
			ScanInterval:        &interval,
			SeriesCover:         &cover,
			UnavailableDate:     &unavailable,
		}
		d := ToLibraryDTO(lib)
		if d.ID != "l1" || d.ScanInterval != string(interval) || d.SeriesCover != string(cover) || !d.Unavailable || !d.ImportBarcodeIsbn {
			t.Fatalf("dto=%+v", d)
		}
		if len(ToLibraryDTOList([]*model.Library{lib})) != 1 {
			t.Fatalf("ToLibraryDTOList")
		}
	})

	t.Run("create request to library + patch", func(t *testing.T) {
		falseVal := false
		trueVal := true
		oneshot := "oneshots"
		req := &CreateLibraryRequest{
			Name:                    "N",
			Root:                    "/data",
			ImportEpubBook:          &falseVal,
			ScanInterval:            string(model.ScanIntervalWeekly),
			ScanDirectoryExclusions: []string{"a", "b"},
			SeriesCover:             string(model.SeriesCoverFirstUnreadLast),
			OneshotsDirectory:       &oneshot,
		}
		lib := req.ToLibrary()
		if lib.Name != "N" || lib.Root != "/data" || *lib.ImportEpubBook || *lib.ScanInterval != model.ScanIntervalWeekly || lib.ImportBarcodeIsbn == nil || *lib.ImportBarcodeIsbn {
			t.Fatalf("to library=%+v", lib)
		}
		if lib.SeriesCover == nil || *lib.SeriesCover != model.SeriesCoverFirstUnreadLast {
			t.Fatalf("seriesCover=%v", lib.SeriesCover)
		}

		patchReq := &CreateLibraryRequest{Name: "NEW", ScanCbx: &trueVal}
		patchReq.Patch(lib)
		if lib.Name != "NEW" || lib.ScanCbx == nil || !*lib.ScanCbx {
			t.Fatalf("patched=%+v", lib)
		}
	})

	t.Run("user and api key dto", func(t *testing.T) {
		age := 18
		cond := "EXCLUDE"
		sharedAll := false
		user := &model.KomgaUser{
			ID:                 "u1",
			Email:              "u@example.com",
			Roles:              model.UserRoles{model.UserRoleAdmin, model.UserRolePageStreaming},
			SharedAllLibraries: &sharedAll,
			SharedLibraryIDs:   model.StringSlice{"l1"},
			LabelsAllow:        model.StringSlice{"safe"},
			LabelsExclude:      model.StringSlice{"ban"},
			AgeRestriction:     &age,
			AgeCondition:       &cond,
		}
		u := ToUserDTO(user)
		if u.ID != "u1" || len(u.Roles) != 2 || u.AgeRestriction == nil || u.AgeRestriction.Restriction != "EXCLUDE" {
			t.Fatalf("user dto=%+v", u)
		}
		if len(ToUserDTOList([]*model.KomgaUser{user})) != 1 {
			t.Fatalf("user dto list")
		}

		req := &CreateUserRequest{Roles: []string{"ADMIN"}}
		if len(req.GetRoles()) != 1 || req.GetRoles()[0] != model.UserRoleAdmin {
			t.Fatalf("roles=%v", req.GetRoles())
		}
		req = &CreateUserRequest{}
		if len(req.GetRoles()) != 2 {
			t.Fatalf("default roles=%v", req.GetRoles())
		}

		now := time.Date(2026, 2, 12, 12, 0, 0, 0, time.UTC)
		apiKey := &model.ApiKey{ID: "k1", UserID: "u1", Key: "abc", Comment: "c", CreatedAt: now, LastModifiedDate: now}
		ak := ToApiKeyDTO(apiKey)
		if ak.ID != "k1" || ak.Key != "abc" {
			t.Fatalf("api key dto=%+v", ak)
		}
		if red := ak.Redacted(); red.Key != "******" {
			t.Fatalf("redacted=%+v", red)
		}

		email := "u@example.com"
		source := "Password"
		act := &model.AuthenticationActivity{Email: &email, Success: true, Source: &source, DateTime: now}
		ad := ToAuthenticationActivityDTO(act)
		if !ad.Success || ad.Email == nil || *ad.Email != email {
			t.Fatalf("auth dto=%+v", ad)
		}
		if len(ToAuthenticationActivityDTOList([]*model.AuthenticationActivity{act})) != 1 {
			t.Fatalf("activity list")
		}
	})

	t.Run("collection and thumbnails dto", func(t *testing.T) {
		now := time.Now()
		c := &model.SeriesCollection{ID: "c1", Name: "C", Ordered: true, CreatedAt: now, UpdatedAt: now}
		cd := ToCollectionDTO(c)
		if cd.ID != "c1" || cd.SeriesIDs == nil {
			t.Fatalf("collection dto=%+v", cd)
		}
		if len(ToCollectionDTOList([]*model.SeriesCollection{c})) != 1 {
			t.Fatalf("collection list")
		}

		rl := &model.ReadList{ID: "r1", Name: "R", Summary: "S", Ordered: true, BookIDs: []string{"b1"}, CreatedAt: now, UpdatedAt: now}
		rd := ToReadListDTO(rl)
		if rd.ID != "r1" || len(rd.BookIDs) != 1 {
			t.Fatalf("readlist dto=%+v", rd)
		}
		if len(ToReadListDTOList([]*model.ReadList{rl})) != 1 {
			t.Fatalf("readlist list")
		}

		ts := &model.ThumbnailSeries{ID: "s1", SeriesID: "ss", Type: model.ThumbnailSeriesTypeUserUploaded, Selected: true, MediaType: "image/jpeg", FileSize: 1, Dimension: model.Dimension{Width: 10, Height: 20}}
		if ToThumbnailSeriesDTO(ts).ID != "s1" {
			t.Fatalf("series thumb")
		}
		tb := &model.ThumbnailBook{ID: "b1", BookID: "bb", Type: model.ThumbnailBookTypeGenerated, Selected: true, MediaType: "image/jpeg", FileSize: 1, Dimension: model.Dimension{Width: 10, Height: 20}}
		if ToThumbnailBookDTO(tb).ID != "b1" {
			t.Fatalf("book thumb")
		}
		tc := &model.ThumbnailCollection{ID: "c1", CollectionID: "cc", Type: model.ThumbnailCollectionTypeUserUploaded, Selected: true, MediaType: "image/jpeg", FileSize: 1, Dimension: model.Dimension{Width: 10, Height: 20}}
		if ToThumbnailCollectionDTO(tc).ID != "c1" {
			t.Fatalf("collection thumb")
		}
		tr := &model.ThumbnailReadList{ID: "r1", ReadListID: "rr", Type: model.ThumbnailReadListTypeUserUploaded, Selected: true, MediaType: "image/jpeg", FileSize: 1, Dimension: model.Dimension{Width: 10, Height: 20}}
		if ToThumbnailReadListDTO(tr).ID != "r1" {
			t.Fatalf("readlist thumb")
		}
	})
}

func TestDTOJSONCompatibilitySmoke(t *testing.T) {
	val := map[string]any{"a": 1, "b": "x"}
	resp := SuccessResponse(val)
	if _, err := json.Marshal(resp); err != nil {
		t.Fatalf("marshal success response: %v", err)
	}
}
