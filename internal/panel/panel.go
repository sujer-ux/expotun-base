package panel

import (
	"context"
	"time"
)

type Panel interface {
	CreateClient(ctx context.Context, req CreateRequest) (Client, error)
	GetClient(ctx context.Context, id string) (ClientInfo, error)
	SetExpiry(ctx context.Context, id string, expiresAt time.Time) error
	DeleteClient(ctx context.Context, id string) error

	Status(ctx context.Context) (Status, error)
	Logs(ctx context.Context, count int) ([]string, error)
}

type CreateRequest struct {
	Name      string
	ExpiresAt time.Time
}

type Client struct {
	ID   string
	Link string
}

type ClientInfo struct {
	Enabled    bool
	Online     bool
	ExpiresAt  time.Time
	Upload     int64
	Download   int64
	LastOnline time.Time
	Devices    []DeviceInfo // то, что панель знает по HWID
}

type DeviceInfo struct {
	Fingerprint string // сам HWID панель не отдаёт, только отпечаток
	UserAgent   string
	OS          string
	Model       string
	LastSeen    time.Time
}

type Status struct {
	XrayState    string
	PanelVersion string
	Upload       int64 // трафик всего сервера, не только VPN
	Download     int64
	Uptime       time.Duration
}
