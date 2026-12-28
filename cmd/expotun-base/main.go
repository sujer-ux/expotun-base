package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"expotun-base/internal/app"
	"expotun-base/internal/panel"
	"expotun-base/internal/panel/xui"
)

func main() {
	a, err := app.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "startup failed:", err)
		os.Exit(1)
	}
	defer a.Close()

	if a.Config.Panel == nil {
		a.Logger.Error("panel configuration is missing")
		os.Exit(1)
	}

	p, err := xui.New(xui.Config{
		BaseURL:   a.Config.Panel.URL,
		Token:     a.Config.Panel.Token,
		InboundID: 1,
	})
	if err != nil {
		a.Logger.Error("panel initialization failed", "error", err)
		os.Exit(1)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	// 1. Panel status
	a.Logger.Info("=== PANEL STATUS ===")
	status, err := p.Status(ctx)
	if err != nil {
		a.Logger.Error("status failed", "error", err)
		return
	}
	a.Logger.Info("panel status",
		"version", status.PanelVersion,
		"xray", status.XrayState,
		"uptime", status.Uptime,
		"upload", status.Upload,
		"download", status.Download,
	)

	// 2. Panel logs
	a.Logger.Info("=== PANEL LOGS ===")
	logs, err := p.Logs(ctx, 10)
	if err != nil {
		a.Logger.Error("logs failed", "error", err)
	} else {
		for i, line := range logs {
			a.Logger.Info("panel log", "index", i, "line", line)
		}
	}

	// 3. Create an isolated test client
	testID := fmt.Sprintf("probe-%d@expotun.local", time.Now().UnixNano())
	a.Logger.Info("=== CREATE TEST CLIENT ===", "id", testID)

	client, err := p.CreateClient(ctx, panel.CreateRequest{
		Name:      testID,
		ExpiresAt: time.Now().Add(time.Hour),
	})
	if err != nil {
		a.Logger.Error("create client failed", "error", err)

		// Creation might have succeeded even if reading its link failed.
		if cleanupErr := p.DeleteClient(ctx, testID); cleanupErr != nil {
			a.Logger.Error("cleanup after failed creation", "error", cleanupErr)
		}
		return
	}

	a.Logger.Info("client created",
		"id", client.ID,
		"link", client.Link,
	)

	// Always attempt cleanup, including after intermediate failures.
	deleted := false
	defer func() {
		if !deleted {
			if err := p.DeleteClient(context.Background(), testID); err != nil {
				a.Logger.Error("test client cleanup failed",
					"id", testID,
					"error", err,
				)
			}
		}
	}()

	// 4. Read client
	a.Logger.Info("=== GET TEST CLIENT ===")
	info, err := p.GetClient(ctx, client.ID)
	if err != nil {
		a.Logger.Error("get client failed", "error", err)
		return
	}
	a.Logger.Info("client info",
		"enabled", info.Enabled,
		"online", info.Online,
		"expires", info.ExpiresAt,
		"upload", info.Upload,
		"download", info.Download,
		"last_online", info.LastOnline,
		"devices", len(info.Devices),
	)

	// 5. Update expiry
	a.Logger.Info("=== UPDATE EXPIRY ===")
	newExpiry := time.Now().Add(2 * time.Hour)
	if err := p.SetExpiry(ctx, client.ID, newExpiry); err != nil {
		a.Logger.Error("set expiry failed", "error", err)
		return
	}

	// Verify updated expiry
	info, err = p.GetClient(ctx, client.ID)
	if err != nil {
		a.Logger.Error("get client after update failed", "error", err)
		return
	}
	a.Logger.Info("updated expiry", "expires", info.ExpiresAt)

	// 6. Delete test client
	a.Logger.Info("=== DELETE TEST CLIENT ===")
	if err := p.DeleteClient(ctx, client.ID); err != nil {
		a.Logger.Error("delete client failed", "error", err)
		return
	}
	deleted = true

	a.Logger.Info("=== PANEL PROBE FINISHED ===")
}
