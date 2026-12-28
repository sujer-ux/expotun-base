package storage

import (
	"database/sql"
	"errors"
	"time"
)

func (s *Storage) ListConnections(userID string) ([]Connection, error) {
	rows, err := s.db.Query(`
		SELECT id, user_id, panel_client_id, name, link, hwid_limit
		FROM connections
		WHERE user_id = ?
		ORDER BY id
	`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var connections []Connection

	for rows.Next() {
		var c Connection

		if err := rows.Scan(
			&c.ID,
			&c.UserID,
			&c.PanelClientID,
			&c.Name,
			&c.Link,
			&c.HwidLimit,
		); err != nil {
			return nil, err
		}

		connections = append(connections, c)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return connections, nil
}

func (s *Storage) GetConnection(userID string, connectionID int64) (Connection, error) {
	var c Connection

	err := s.db.QueryRow(`
		SELECT id, user_id, panel_client_id, name, link, hwid_limit
		FROM connections
		WHERE id = ? AND user_id = ?
	`, connectionID, userID).Scan(
		&c.ID,
		&c.UserID,
		&c.PanelClientID,
		&c.Name,
		&c.Link,
		&c.HwidLimit,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return Connection{}, ErrNotFound
	}
	if err != nil {
		return Connection{}, err
	}

	return c, nil
}

func (s *Storage) DeleteConnection(userID string, connectionID int64) error {
	res, err := s.db.Exec(`
		DELETE FROM connections
		WHERE id = ? AND user_id = ?
	`, connectionID, userID)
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

// CanAddConnection checks whether the user can reserve the requested
// amount of device slots. It does not modify the database.
func (s *Storage) CanAddConnection(userID string, hwidLimit int) error {
	if hwidLimit <= 0 {
		return ErrLimit
	}

	u, err := s.GetUser(userID)
	if err != nil {
		return err
	}

	if !u.ExpiresAt.After(time.Now()) {
		return ErrExpired
	}

	var allocated int
	err = s.db.QueryRow(`
		SELECT COALESCE(SUM(hwid_limit), 0)
		FROM connections
		WHERE user_id = ?
	`, userID).Scan(&allocated)
	if err != nil {
		return err
	}

	if allocated+hwidLimit > u.DeviceLimit {
		return ErrLimit
	}

	return nil
}

// AddConnection atomically creates a connection only if the user
// has an active subscription and enough unallocated device slots.
func (s *Storage) AddConnection(c Connection) (int64, error) {
	if c.HwidLimit <= 0 {
		return 0, ErrLimit
	}

	now := time.Now().Unix()

	res, err := s.db.Exec(`
		INSERT INTO connections (
			user_id,
			panel_client_id,
			name,
			link,
			hwid_limit
		)
		SELECT
			u.id,
			?,
			?,
			?,
			?
		FROM users u
		WHERE u.id = ?
		  AND u.expires_at > ?
		  AND (
			SELECT COALESCE(SUM(c.hwid_limit), 0)
			FROM connections c
			WHERE c.user_id = u.id
		  ) + ? <= u.device_limit
	`,
		c.PanelClientID,
		c.Name,
		c.Link,
		c.HwidLimit,
		c.UserID,
		now,
		c.HwidLimit,
	)
	if err != nil {
		return 0, err
	}

	n, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}

	if n == 1 {
		return res.LastInsertId()
	}

	// Determine why the conditional INSERT did not insert anything.
	err = s.CanAddConnection(c.UserID, c.HwidLimit)
	if err != nil {
		return 0, err
	}

	return 0, ErrLimit
}
