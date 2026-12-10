package db

import (
	"database/sql"
	"fmt"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

var DB *gorm.DB

const sqliteDSN = "file:database.db?_journal_mode=WAL&_busy_timeout=5000&_synchronous=NORMAL&_cache_size=-20000&_foreign_keys=ON&_txlock=immediate"

func Connect() error {
	db, err := gorm.Open(sqlite.Open(sqliteDSN), &gorm.Config{
		PrepareStmt:            true,
		TranslateError:         true,
		SkipDefaultTransaction: true,
	})
	if err != nil {
		return err
	}

	sqlDB, err := db.DB()
	if err != nil {
		return err
	}

	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)

	if err := db.Exec("PRAGMA temp_store = MEMORY").Error; err != nil {
		return fmt.Errorf("error setting PRAGMA temp_store: %w", err)
	}

	DB = db
	return nil
}

func CloseDB() {
	if DB != nil {
		if err := DB.Exec("PRAGMA optimize").Error; err != nil {
			fmt.Println("Error running PRAGMA optimize:", err)
		}

		sqlDB, err := DB.DB()
		if err != nil {
			fmt.Println("Error closing database:", err)
			return
		}
		sqlDB.Close()
	}
}

func GetSQLDB() (*sql.DB, error) {
	if DB == nil {
		return nil, fmt.Errorf("database connection is not initialized")
	}
	sqlDB, err := DB.DB()
	if err != nil {
		return nil, err
	}
	return sqlDB, nil
}
