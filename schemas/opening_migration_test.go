package schemas

import (
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type legacyOpening struct {
	gorm.Model
	Role     string
	Company  string
	Location string
	Remote   bool
	Link     string
	Salary   int64
}

func (legacyOpening) TableName() string { return "openings" }

func TestOpeningAutoMigratePreservesLegacyRowsAndIsIdempotent(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:opening_migration?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&legacyOpening{}); err != nil {
		t.Fatal(err)
	}
	deletedAt := time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC)
	legacy := []legacyOpening{
		{Model: gorm.Model{ID: 11, CreatedAt: deletedAt, UpdatedAt: deletedAt}, Role: "Analyst", Company: "Manual Co", Location: "Remote", Remote: false, Link: "https://example.org/11", Salary: 85000},
		{Model: gorm.Model{ID: 12, CreatedAt: deletedAt, UpdatedAt: deletedAt, DeletedAt: gorm.DeletedAt{Time: deletedAt, Valid: true}}, Role: "Hidden", Company: "Manual Co", Location: "Office", Remote: true, Link: "https://example.org/12", Salary: 70000},
	}
	if err := db.Create(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&Opening{}); err != nil {
		t.Fatal(err)
	}
	if err := BackfillSearchText(db); err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&Opening{}); err != nil {
		t.Fatal(err)
	}

	var migrated Opening
	if err := db.First(&migrated, 11).Error; err != nil {
		t.Fatal(err)
	}
	if migrated.ID != 11 || migrated.Role != "Analyst" || migrated.Company != "Manual Co" || migrated.Salary == nil || *migrated.Salary != 85000 {
		t.Fatalf("legacy row changed during migration: %+v", migrated)
	}
	if migrated.Remote == nil || *migrated.Remote || migrated.Source != "manual" || !migrated.Active || migrated.RoleNormalized != "analyst" || migrated.CompanyNormalized != "manual co" || migrated.LocationNormalized != "remote" {
		t.Fatalf("legacy origin/defaults not preserved: %+v", migrated)
	}
	if !migrated.CreatedAt.Equal(deletedAt) || !migrated.UpdatedAt.Equal(deletedAt) {
		t.Fatalf("legacy timestamps changed: created=%s updated=%s", migrated.CreatedAt, migrated.UpdatedAt)
	}
	if err := db.First(&Opening{}, 12).Error; err == nil {
		t.Fatal("soft-deleted legacy row became visible")
	}
	var deleted Opening
	if err := db.Unscoped().First(&deleted, 12).Error; err != nil || !deleted.DeletedAt.Valid {
		t.Fatalf("soft-deleted row was not preserved: deleted=%+v error=%v", deleted, err)
	}
}
