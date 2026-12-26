package storage

import (
	"database/sql"
	"errors"
	"time"
)

func (s *Storage) ListDevices(userID string) ([]Device, error) {
	rows, err := s.db.Query(
		"SELECT id, user_id, client_id, name, link FROM devices WHERE user_id = ?",
		userID,
	)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	var devices []Device

	for rows.Next() {
		var d Device

		err := rows.Scan(&d.ID, &d.UserID, &d.ClientID, &d.Name, &d.Link)
		if err != nil {
			return nil, err
		}

		devices = append(devices, d)
	}

	if rows.Err() != nil {
		return nil, rows.Err()
	}

	return devices, nil
}

func (s *Storage) GetDevice(userID string, deviceID int64) (Device, error) {
	var d Device

	err := s.db.QueryRow(
		"SELECT id, user_id, client_id, name, link FROM devices WHERE id = ? AND user_id = ?", deviceID, userID,
	).Scan(&d.ID, &d.UserID, &d.ClientID, &d.Name, &d.Link)

	if errors.Is(err, sql.ErrNoRows) {
		return Device{}, ErrNotFound
	}

	if err != nil {
		return Device{}, err
	}

	return d, nil
}

func (s *Storage) DeleteDevice(userID string, deviceID int64) error {
	res, err := s.db.Exec(
		"DELETE FROM devices WHERE id = ? AND user_id = ?", deviceID, userID,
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

func (s *Storage) CanAddDevice(userID string) error {
	u, err := s.GetUser(userID)
	if err != nil {
		return err
	}

	if !u.ExpiresAt.After(time.Now()) {
		return ErrExpired
	}

	devices, err := s.ListDevices(userID)
	if err != nil {
		return err
	}

	if len(devices) >= u.DeviceLimit {
		return ErrLimit
	}

	return nil
}

func (s *Storage) AddDevice(d Device) (int64, error) {
	res, err := s.db.Exec(`
		INSERT INTO devices (user_id, client_id, name, link)
		SELECT id, ?, ?, ?
		FROM users
		WHERE id = ?
		AND expires_at > ?
		AND (SELECT COUNT(*) FROM devices WHERE user_id = users.id) < device_limit`,
		d.ClientID, d.Name, d.Link, d.UserID, time.Now().Unix(),
	)

	if err != nil {
		return 0, err
	}

	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}

	if n != 0 {
		return res.LastInsertId()
	}

	err = s.CanAddDevice(d.UserID)
	if err == nil {
		return 0, ErrLimit
	}

	return 0, err
}
