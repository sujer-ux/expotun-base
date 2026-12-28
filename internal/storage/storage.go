package storage

import (
	"database/sql"
	"errors"
	"time"

	"github.com/hashicorp/go-hclog"
	_ "modernc.org/sqlite"
)

var (
	ErrNotFound = errors.New("not found")
	ErrExpired  = errors.New("subscription expired")
	ErrLimit    = errors.New("device limit reached")
)

type Storage struct {
	db *sql.DB
}

type User struct {
	ID          string
	Email       string
	ExpiresAt   time.Time
	DeviceLimit int
}

type Connection struct {
	ID            int64
	UserID        string
	PanelClientID string
	Name          string
	Link          string
	HwidLimit     int
}

func Open(path string, logger hclog.Logger) (*Storage, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}

	db.SetMaxOpenConns(1)

	if err := migrate(db, path, logger); err != nil {
		db.Close()
		return nil, err
	}

	return &Storage{db: db}, nil
}

func (s *Storage) Close() error {
	return s.db.Close()
}
