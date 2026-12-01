package metadata

import (
	"github.com/ha1baraOnly/komga-next/internal/domain/model"
	"github.com/ha1baraOnly/komga-next/internal/domain/repository"
)

// LocalArtworkProviderAdapter 将 LocalArtworkProvider 适配为 repository.ArtworkProvider
type LocalArtworkProviderAdapter struct {
	provider *LocalArtworkProvider
}

// NewLocalArtworkProviderAdapter 创建适配器
func NewLocalArtworkProviderAdapter() *LocalArtworkProviderAdapter {
	return &LocalArtworkProviderAdapter{
		provider: NewLocalArtworkProvider(),
	}
}

// FindSeriesArtwork 实现 repository.ArtworkProvider 接口
func (a *LocalArtworkProviderAdapter) FindSeriesArtwork(seriesDir string) (*model.LocalArtwork, error) {
	artwork, err := a.provider.FindSeriesArtwork(seriesDir)
	if err != nil {
		return nil, err
	}
	if artwork == nil {
		return nil, nil
	}
	return &model.LocalArtwork{
		Path:      artwork.Path,
		MediaType: artwork.MediaType,
	}, nil
}

// FindBookArtwork 实现 repository.ArtworkProvider 接口
func (a *LocalArtworkProviderAdapter) FindBookArtwork(bookPath string) (*model.LocalArtwork, error) {
	artwork, err := a.provider.FindBookArtwork(bookPath)
	if err != nil {
		return nil, err
	}
	if artwork == nil {
		return nil, nil
	}
	return &model.LocalArtwork{
		Path:      artwork.Path,
		MediaType: artwork.MediaType,
	}, nil
}

// Ensure LocalArtworkProviderAdapter implements repository.ArtworkProvider
var _ repository.ArtworkProvider = (*LocalArtworkProviderAdapter)(nil)
