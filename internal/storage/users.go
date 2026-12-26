package storage

import (
	"database/sql"
	"errors"
	"time"
)

func (s *Storage) AddUser(u User) error {
	_, err := s.db.Exec(
		"INSERT INTO users (id, email, expires_at, device_limit) VALUES (?, ?, ?, ?)",
		u.ID, u.Email, u.ExpiresAt.Unix(), u.DeviceLimit,
	)

	return err
}

func (s *Storage) GetUser(id string) (User, error) {
	var u User
	var expires int64

	err := s.db.QueryRow(
		"SELECT id, email, expires_at, device_limit FROM users WHERE id = ?", id,
	).Scan(&u.ID, &u.Email, &expires, &u.DeviceLimit)

	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}

	if err != nil {
		return User{}, err
	}

	u.ExpiresAt = time.Unix(expires, 0)
	return u, nil
}

func (s *Storage) UpdateSubscription(id string, expiresAt time.Time, limit int) error {
	res, err := s.db.Exec(
		"UPDATE users SET expires_at = ?, device_limit = ? WHERE id = ?",
		expiresAt.Unix(), limit, id,
	)

	if err != nil {
		return err
	}

	n, err := res.RowsAffected()
	if err != nil {
		return err
	}

	if n == 0 {
		return ErrNotFound
	}

	return nil
}

func (s *Storage) DeleteUser(id string) error {
	res, err := s.db.Exec(
		"DELETE FROM users WHERE id = ?", id,
	)

	if err != nil {
		return err
	}

	n, err := res.RowsAffected()
	if err != nil {
		return err
	}

	if n == 0 {
		return ErrNotFound
	}

	return nil
}
