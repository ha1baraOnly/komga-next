package dto

import (
	"testing"
	"time"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

func TestPageHashDTOConversions(t *testing.T) {
	t.Run("known hash conversion", func(t *testing.T) {
		size := int64(2048)
		now := time.Date(2026, 2, 12, 10, 0, 0, 0, time.UTC)
		m := &model.PageHashKnown{
			Hash:        "h1",
			Size:        &size,
			Action:      model.PageHashActionDeleteManual,
			DeleteCount: 3,
			MatchCount:  7,
			CreatedAt:   now,
		}

		d := ToPageHashKnownDTO(m)
		if d.Hash != "h1" || d.Size == nil || *d.Size != size || d.Action != PageHashAction(model.PageHashActionDeleteManual) {
			t.Fatalf("known dto=%+v", d)
		}
		if !d.Created.Equal(now) || !d.LastModified.Equal(now) {
			t.Fatalf("known dto timestamps=%+v", d)
		}

		list := ToPageHashKnownDTOList([]*model.PageHashKnown{m})
		if len(list) != 1 || list[0].Hash != "h1" {
			t.Fatalf("known dto list=%+v", list)
		}
	})

	t.Run("unknown hash conversion", func(t *testing.T) {
		m := &model.PageHashUnknown{
			Hash:       "u1",
			Size:       99,
			MatchCount: 2,
		}
		d := ToPageHashUnknownDTO(m)
		if d.Hash != "u1" || d.Size == nil || *d.Size != 99 || d.MatchCount != 2 {
			t.Fatalf("unknown dto=%+v", d)
		}

		list := ToPageHashUnknownDTOList([]*model.PageHashUnknown{m})
		if len(list) != 1 || list[0].Hash != "u1" {
			t.Fatalf("unknown dto list=%+v", list)
		}
	})

	t.Run("match conversion", func(t *testing.T) {
		m := &model.PageHashMatch{
			BookID:     "b1",
			PageURL:    "/api/books/b1/pages/1",
			PageNumber: 1,
			FileName:   "1.jpg",
			FileSize:   888,
			MediaType:  "image/jpeg",
		}
		d := ToPageHashMatchDTO(m)
		if d.BookID != "b1" || d.URL != m.PageURL || d.PageNumber != 1 || d.MediaType != "image/jpeg" {
			t.Fatalf("match dto=%+v", d)
		}

		list := ToPageHashMatchDTOList([]*model.PageHashMatch{m})
		if len(list) != 1 || list[0].FileName != "1.jpg" {
			t.Fatalf("match dto list=%+v", list)
		}
	})

	t.Run("creation dto to model", func(t *testing.T) {
		size := int64(321)
		req := &PageHashCreationDTO{
			Hash:   "x1",
			Size:   &size,
			Action: PageHashActionIgnore,
		}

		m := ToPageHashCreationModel(req)
		if m == nil || m.Hash != "x1" || m.Size == nil || *m.Size != size || m.Action != model.PageHashActionIgnore {
			t.Fatalf("creation model=%+v", m)
		}
	})
}
