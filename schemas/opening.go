package schemas

import (
	"strings"
	"time"

	"gorm.io/gorm"
)

type Opening struct {
	gorm.Model
	Role               string
	Company            string
	Location           *string
	Remote             *bool
	Link               string
	Salary             *int64
	Source             string  `gorm:"not null;default:manual;uniqueIndex:idx_openings_external,priority:1"`
	Board              *string `gorm:"uniqueIndex:idx_openings_external,priority:2"`
	ExternalID         *string `gorm:"uniqueIndex:idx_openings_external,priority:3"`
	Active             bool    `gorm:"not null;default:true;index"`
	FirstSeenAt        *time.Time
	LastSeenAt         *time.Time
	ClosedAt           *time.Time
	PublishedAt        *time.Time
	SourceUpdatedAt    *time.Time
	Modality           *string
	Seniority          *string
	RoleNormalized     string `gorm:"not null;default:''" json:"-"`
	CompanyNormalized  string `gorm:"not null;default:'';index" json:"-"`
	LocationNormalized string `gorm:"not null;default:''" json:"-"`
}

func (o *Opening) SetSearchText() {
	if o.Source == "manual" {
		o.Modality = nil
		if o.Remote != nil && *o.Remote {
			mode := "remote"
			o.Modality = &mode
		}
	}
	o.RoleNormalized = normalize(o.Role)
	o.CompanyNormalized = normalize(o.Company)
	o.LocationNormalized = normalize(stringValue(o.Location))
}

func BackfillSearchText(db *gorm.DB) error {
	if err := db.Model(&Opening{}).Where("source = ? AND remote = ? AND modality IS NULL", "manual", true).
		UpdateColumn("modality", "remote").Error; err != nil {
		return err
	}
	var lastID uint
	for {
		var batch []Opening
		err := db.Select("id", "role", "company", "location").
			Where("id > ? AND (role_normalized = '' OR company_normalized = '' OR (location IS NOT NULL AND location_normalized = ''))", lastID).
			Order("id ASC").Limit(500).Find(&batch).Error
		if err != nil || len(batch) == 0 {
			return err
		}
		lastID = batch[len(batch)-1].ID
		for i := range batch {
			batch[i].SetSearchText()
			if err := db.Model(&Opening{}).Where("id = ?", batch[i].ID).UpdateColumns(map[string]any{
				"role_normalized":     batch[i].RoleNormalized,
				"company_normalized":  batch[i].CompanyNormalized,
				"location_normalized": batch[i].LocationNormalized,
			}).Error; err != nil {
				return err
			}
		}
	}
}

type OpeningResponse struct {
	ID              uint       `json:"ID"`
	CreatedAt       time.Time  `json:"CreatedAt"`
	UpdatedAt       time.Time  `json:"UpdatedAt"`
	DeletedAt       *time.Time `json:"DeletedAt,omitempty"`
	Role            string     `json:"Role"`
	Company         string     `json:"Company"`
	Location        *string    `json:"Location"`
	Remote          *bool      `json:"Remote"`
	Link            string     `json:"Link"`
	Salary          *int64     `json:"Salary"`
	Source          string     `json:"Source"`
	Board           *string    `json:"Board"`
	ExternalID      *string    `json:"ExternalID"`
	Active          bool       `json:"Active"`
	PublishedAt     *time.Time `json:"PublishedAt"`
	Modality        *string    `json:"Modality"`
	Seniority       *string    `json:"Seniority"`
	FirstSeenAt     *time.Time `json:"FirstSeenAt"`
	LastSeenAt      *time.Time `json:"LastSeenAt"`
	SourceUpdatedAt *time.Time `json:"SourceUpdatedAt"`
	ClosedAt        *time.Time `json:"ClosedAt"`
}

type BoardSyncState struct {
	Board      string `gorm:"primaryKey"`
	Generation uint64 `gorm:"not null;default:0"`
}

func normalize(value string) string { return strings.ToLower(strings.TrimSpace(value)) }

func stringValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
