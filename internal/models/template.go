package models

import "time"

// Template is ...
type Template struct {
	ID             string `json:"id"`
	FolderID       string `json:"folder_id"`
	OrganizationID string `json:"organization_id,omitempty"`
	Name           string `json:"name"`
	// SubmitterCount is only in the list of templates.
	SubmitterCount int `json:"submitter_count,omitempty"`
	// UsageCount is how many documents were made from the template. It is only in the list too.
	UsageCount *int       `json:"usage_count,omitempty"`
	Documents  []Document `json:"documents"`
	Category   string     `json:"category,omitempty"`
	IsFavorite bool       `json:"is_favorite"` // of the user who asks
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
}

// Document is ...
type Document struct {
	ID            string          `json:"id"`
	Metadata      DocMetadata     `json:"metadata"`
	PreviewImages []PreviewImages `json:"preview_images"`
	CreatedAt     time.Time       `json:"created_at"`
}

// DocMetadata is ...
type DocMetadata struct {
	Pdf Pdf `json:"pdf"`
}

// Pdf is ...
type Pdf struct {
	NumberOfPages int `json:"number_of_pages"`
}

// PreviewImages is ...
type PreviewImages struct {
	ID       string      `json:"id"`
	Metadata ImgMetadata `json:"metadata"`
	FileName string      `json:"filename"`
	URL      string      `json:"url"`       // ready addresses of the preview and of the thumbnail,
	ThumbURL string      `json:"thumb_url"` // which hold for one to two hours
}

// ImgMetadata is ...
type ImgMetadata struct {
	Width  int `json:"width"`
	Height int `json:"height"`
}

// TemplateFolder represents a folder for organizing templates
type TemplateFolder struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	ParentID       *string   `json:"parent_id,omitempty"` // For nested folders
	OrganizationID string    `json:"organization_id"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}
