package syncer

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/PataroLucas/api-vagas/schemas"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var boardToken = regexp.MustCompile(`^[a-z0-9_-]{1,80}$`)

type JobSource interface {
	Fetch(context.Context, string, string) ([]schemas.Opening, error)
}

type Summary struct {
	Board       string        `json:"board"`
	Total       int           `json:"total"`
	Created     int           `json:"created"`
	Updated     int           `json:"updated"`
	Unchanged   int           `json:"unchanged"`
	Reactivated int           `json:"reactivated"`
	Closed      int           `json:"closed"`
	Duration    time.Duration `json:"duration"`
}

type Synchronizer struct {
	db     *gorm.DB
	source JobSource
	now    func() time.Time
}

func New(db *gorm.DB, source JobSource) *Synchronizer {
	return newSynchronizer(db, source, time.Now)
}

func newSynchronizer(db *gorm.DB, source JobSource, now func() time.Time) *Synchronizer {
	return &Synchronizer{db: db, source: source, now: now}
}

func (s *Synchronizer) Sync(ctx context.Context, board, company string) (Summary, error) {
	started := s.now()
	if !boardToken.MatchString(board) {
		return Summary{}, errors.New("invalid Greenhouse board token")
	}
	generation, err := s.reserveGeneration(ctx, board)
	if err != nil {
		return Summary{}, fmt.Errorf("reserve board sync: %w", err)
	}
	jobs, err := s.source.Fetch(ctx, board, company)
	if err != nil {
		return Summary{}, err
	}
	if len(jobs) == 0 {
		return Summary{}, errors.New("empty Greenhouse snapshot; existing openings were preserved")
	}
	seen := make(map[string]struct{}, len(jobs))
	for i := range jobs {
		job := &jobs[i]
		if job.Source != "greenhouse" || job.Board == nil || *job.Board != board || job.ExternalID == nil || *job.ExternalID == "" {
			return Summary{}, fmt.Errorf("job %d has an invalid source key", i)
		}
		if _, duplicate := seen[*job.ExternalID]; duplicate {
			return Summary{}, fmt.Errorf("duplicate external job id %s", *job.ExternalID)
		}
		seen[*job.ExternalID] = struct{}{}
		job.SetSearchText()
	}

	summary := Summary{Board: board, Total: len(jobs)}
	err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var state schemas.BoardSyncState
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&state, "board = ?", board).Error; err != nil {
			return err
		}
		if state.Generation != generation {
			return errors.New("superseded Greenhouse sync snapshot")
		}
		observed := s.now().UTC()
		for i := range jobs {
			job := jobs[i]
			var current schemas.Opening
			err := tx.Where("source = ? AND board = ? AND external_id = ?", "greenhouse", board, *job.ExternalID).First(&current).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				job.Active = true
				job.FirstSeenAt = timePointer(observed)
				job.LastSeenAt = timePointer(observed)
				job.ClosedAt = nil
				if err := tx.Create(&job).Error; err != nil {
					return err
				}
				summary.Created++
				continue
			}
			if err != nil {
				return err
			}
			if !current.Active {
				summary.Reactivated++
			} else if openingChanged(current, job) {
				summary.Updated++
			} else {
				summary.Unchanged++
			}
			updates := map[string]any{
				"role": job.Role, "company": job.Company, "location": job.Location,
				"remote": job.Remote, "link": job.Link, "salary": job.Salary,
				"active": true, "closed_at": nil, "last_seen_at": observed,
				"published_at": job.PublishedAt, "source_updated_at": job.SourceUpdatedAt,
				"modality": job.Modality, "seniority": job.Seniority,
				"role_normalized": job.RoleNormalized, "company_normalized": job.CompanyNormalized,
				"location_normalized": job.LocationNormalized,
			}
			if err := tx.Model(&schemas.Opening{}).Where("id = ?", current.ID).Updates(updates).Error; err != nil {
				return err
			}
		}

		var active []schemas.Opening
		if err := tx.Where("source = ? AND board = ? AND active = ?", "greenhouse", board, true).Find(&active).Error; err != nil {
			return err
		}
		for _, current := range active {
			if _, exists := seen[value(current.ExternalID)]; exists {
				continue
			}
			if err := tx.Model(&schemas.Opening{}).Where("id = ?", current.ID).Updates(map[string]any{
				"active": false, "closed_at": observed,
			}).Error; err != nil {
				return err
			}
			summary.Closed++
		}
		return nil
	})
	if err != nil {
		return Summary{}, fmt.Errorf("apply Greenhouse snapshot: %w", err)
	}
	summary.Duration = s.now().Sub(started)
	return summary, nil
}

func (s *Synchronizer) reserveGeneration(ctx context.Context, board string) (uint64, error) {
	var generation uint64
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		state := schemas.BoardSyncState{Board: board}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&state).Error; err != nil {
			return err
		}
		if err := tx.Model(&schemas.BoardSyncState{}).Where("board = ?", board).
			UpdateColumn("generation", gorm.Expr("generation + 1")).Error; err != nil {
			return err
		}
		if err := tx.First(&state, "board = ?", board).Error; err != nil {
			return err
		}
		generation = state.Generation
		return nil
	})
	return generation, err
}

func openingChanged(current, incoming schemas.Opening) bool {
	return current.Role != incoming.Role || current.Company != incoming.Company ||
		!same(current.Location, incoming.Location) || !same(current.Remote, incoming.Remote) ||
		current.Link != incoming.Link || !same(current.Salary, incoming.Salary) ||
		!sameTime(current.PublishedAt, incoming.PublishedAt) ||
		!sameTime(current.SourceUpdatedAt, incoming.SourceUpdatedAt) ||
		!same(current.Modality, incoming.Modality) || !same(current.Seniority, incoming.Seniority)
}

func same[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func sameTime(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Equal(*b)
}

func timePointer(value time.Time) *time.Time { return &value }

func value(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}
