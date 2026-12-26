package config

import (
	"fmt"
	"github.com/PataroLucas/api-vagas/schemas"
	"gorm.io/driver/postgres"
	"os"

	"gorm.io/gorm"
)

var (
	db     *gorm.DB
	logger *Logger
)

func Init() error {
	var err error

	if dsn := os.Getenv("DATABASE_URL"); dsn != "" {
		db, err = gorm.Open(postgres.Open(dsn), &gorm.Config{})
		if err == nil {
			err = db.AutoMigrate(&schemas.Opening{}, &schemas.BoardSyncState{})
			if err == nil {
				err = schemas.BackfillSearchText(db)
			}
		}
	} else {
		db, err = InitializeSQLite()
	}
	if err != nil {
		return fmt.Errorf("error initializing database: %v", err)
	}

	return nil
}

func GetDatabase() *gorm.DB {
	return db
}

func GetLogger(p string) *Logger {
	logger = NewLogger(p)
	return logger
}
