package handler

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/ha1baraOnly/komga-next/internal/domain/model"
)

func TestPagesMissingDimensions(t *testing.T) {
	assert.False(t, pagesMissingDimensions(nil), "no pages means nothing to backfill")

	assert.False(t, pagesMissingDimensions(model.MediaPages{
		{FileName: "1.jpg", MediaType: "image/jpeg", Width: 800, Height: 1200},
	}), "dimensioned image pages need no backfill")

	assert.True(t, pagesMissingDimensions(model.MediaPages{
		{FileName: "1.jpg", MediaType: "image/jpeg", Width: 800, Height: 1200},
		{FileName: "2.png", MediaType: "image/png"},
	}), "any image page missing dimensions triggers backfill")

	assert.False(t, pagesMissingDimensions(model.MediaPages{
		{FileName: "1", MediaType: ""},
	}), "non-image pages (PDF/HTML) are excluded")
}
