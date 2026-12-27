package app

import (
	"errors"
	"fmt"
	"strings"

	"expotun-base/internal/config"
)

func (a *App) AddPanel(url, token string) error {
	url = strings.TrimSpace(url)
	token = strings.TrimSpace(token)

	if url == "" {
		return errors.New("panel URL cannot be empty")
	}

	if token == "" {
		return errors.New("panel token cannot be empty")
	}

	previous := a.Config.Panel

	a.Config.Panel = &config.PanelConfig{
		URL:   url,
		Token: token,
	}

	if err := config.Save(a.ConfigPath, a.Config); err != nil {
		a.Config.Panel = previous
		return fmt.Errorf("save panel config: %w", err)
	}

	return nil
}

func (a *App) RemovePanel() error {
	previous := a.Config.Panel

	a.Config.Panel = nil

	if err := config.Save(a.ConfigPath, a.Config); err != nil {
		a.Config.Panel = previous
		return fmt.Errorf("save panel config: %w", err)
	}

	return nil
}
