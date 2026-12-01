package model

import "time"

const KoboDummyID = "00000000-0000-0000-0000-000000000001"

// KoboBookMetadataDto Kobo 书籍元数据 DTO
type KoboBookMetadataDto struct {
	Categories          []string          `json:"Categories,omitempty"`
	ContributorRoles    []KoboContributor `json:"ContributorRoles,omitempty"`
	Contributors        []string          `json:"Contributors,omitempty"`
	CoverImageID        *string           `json:"CoverImageId,omitempty"`
	CrossRevisionID     string            `json:"CrossRevisionId"`
	CurrentDisplayPrice KoboAmount        `json:"CurrentDisplayPrice"`
	CurrentLovePrice    KoboAmount        `json:"CurrentLoveDisplayPrice"`
	Description         *string           `json:"Description,omitempty"`
	DownloadUrls        []KoboDownloadUrl `json:"DownloadUrls,omitempty"`
	EntitlementID       string            `json:"EntitlementId"`
	ExternalIDs         []string          `json:"ExternalIds,omitempty"`
	Genre               string            `json:"Genre"`
	IsEligibleForLove   bool              `json:"IsEligibleForKoboLove"`
	IsInternetArchive   bool              `json:"IsInternetArchive"`
	IsPreOrder          bool              `json:"IsPreOrder"`
	IsSocialEnabled     bool              `json:"IsSocialEnabled"`
	ISBN                *string           `json:"Isbn,omitempty"`
	Language            string            `json:"Language"`
	Pronunciations      map[string]string `json:"PhoneticPronunciations,omitempty"`
	PublicationDate     *time.Time        `json:"PublicationDate,omitempty"`
	Publisher           *KoboPublisher    `json:"Publisher,omitempty"`
	RevisionID          string            `json:"RevisionId"`
	Series              *KoboSeries       `json:"Series,omitempty"`
	Slug                *string           `json:"Slug,omitempty"`
	SubTitle            *string           `json:"SubTitle,omitempty"`
	Title               string            `json:"Title"`
	WorkID              string            `json:"WorkId"`

	// 内部字段（不序列化）
	IsKepub        bool  `json:"-"`
	IsPrePaginated bool  `json:"-"`
	FileSize       int64 `json:"-"`
}

// KoboContributor Kobo 贡献者
type KoboContributor struct {
	Name string `json:"Name"`
}

// KoboAmount Kobo 金额
type KoboAmount struct {
	CurrencyCode string  `json:"CurrencyCode,omitempty"`
	TotalAmount  float64 `json:"TotalAmount"`
}

// KoboDownloadUrl Kobo 下载链接
type KoboDownloadUrl struct {
	Format   string `json:"Format"`
	Size     int64  `json:"Size"`
	Platform string `json:"Platform"`
	Url      string `json:"Url"`
	DrmType  string `json:"DrmType,omitempty"`
}

// KoboPublisher Kobo 出版商
type KoboPublisher struct {
	Name string `json:"Name"`
}

// KoboSeries Kobo 系列
type KoboSeries struct {
	ID          string   `json:"Id"`
	Name        string   `json:"Name"`
	Number      string   `json:"Number,omitempty"`
	NumberFloat *float64 `json:"NumberFloat,omitempty"`
}
