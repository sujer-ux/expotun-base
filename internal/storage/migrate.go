package storage

import (
	"database/sql"
	"embed"
	"fmt"
	"time"

	"github.com/hashicorp/go-hclog"
)

//go:embed migrations/*.sql
var migrations embed.FS

func migrate(db *sql.DB, dbPath string, logger hclog.Logger) error {
	var version int

	err := db.QueryRow(
		"PRAGMA user_version",
	).Scan(&version)

	if err != nil {
		return err
	}

	logger.Info("database version", "version", version)

	list, err := migrations.ReadDir("migrations")
	if err != nil {
		return err
	}

	if version > 0 && version < len(list) {
		if err := backup(db, dbPath, version, logger); err != nil {
			return err
		}
	}

	for i, migration := range list {
		number := i + 1
		if number <= version {
			continue
		}

		logger.Info("applying migration", "file", migration.Name())

		err = applyMigration(db, migration.Name(), number)
		if err != nil {
			return fmt.Errorf("migration %s: %w", migration.Name(), err)
		}

		logger.Info("migration done", "file", migration.Name())
	}

	return nil
}

func applyMigration(db *sql.DB, name string, number int) error {
	res, err := migrations.ReadFile("migrations/" + name)
	if err != nil {
		return err
	}

	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	_, err = tx.Exec(string(res))
	if err != nil {
		return err
	}

	_, err = tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", number))
	if err != nil {
		return err
	}

	return tx.Commit()
}

func backup(db *sql.DB, path string, version int, logger hclog.Logger) error {
	name := fmt.Sprintf("%s.v%d-%s.db", path, version, time.Now().Format("20060102-150405"))

	_, err := db.Exec("VACUUM INTO ?", name)
	if err != nil {
		return fmt.Errorf("backup before migration: %w", err)
	}

	logger.Info("backup created", "path", name, "version", version)
	return nil
}
