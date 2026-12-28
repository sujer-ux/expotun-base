CREATE TABLE IF NOT EXISTS users (
    id TEXT PRIMARY KEY,
    email TEXT NOT NULL DEFAULT '',
    expires_at INTEGER NOT NULL,
    device_limit INTEGER NOT NULL CHECK (device_limit > 0)
);

CREATE TABLE IF NOT EXISTS connections (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,

    panel_client_id TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    link TEXT NOT NULL,

    hwid_limit INTEGER NOT NULL CHECK (hwid_limit > 0)
);

CREATE INDEX IF NOT EXISTS idx_connections_user_id
    ON connections(user_id);