package app

import (
	"errors"
	"expotun-base/internal/config"
	"expotun-base/internal/flags"
	"expotun-base/internal/storage"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/hashicorp/go-hclog"
)

const SYSCONFIG = "/etc/expotun/config.toml"
const SYSDATADIR = "/var/lib/expotun"
const DBFILE = "expotun.db"

type App struct {
	Logger     hclog.Logger
	Store      *storage.Storage
	ConfigPath string

	config.Config
}

func New() (*App, error) {
	var err error
	f := flags.Get()

	configPath := f.Config
	if configPath == "" {
		configPath, err = resolvePath(SYSCONFIG, "config.toml")
		if err != nil {
			return nil, err
		}
	}

	cfg, found, err := config.Get(configPath)
	if err != nil {
		return nil, err
	}
	if !found && f.Config != "" {
		return nil, fmt.Errorf("config file not found: %s", f.Config)
	}

	level := cfg.LogLevel
	if f.LogLevel != "" {
		level = f.LogLevel
	}

	logger := hclog.New(&hclog.LoggerOptions{
		Name:  "expotun",
		Level: hclog.LevelFromString(level),
		Color: hclog.AutoColor,
	})

	if !found {
		logger.Warn("config file not found, using defaults", "path", configPath)
	}

	databasePath, err := resolveDBPath(cfg.DBPath)
	if err != nil {
		return nil, err
	}

	logger.Info("using paths", "config", configPath, "database", databasePath)

	store, err := storage.Open(databasePath, logger.Named("storage"))
	if err != nil {
		return nil, err
	}

	cfg.DBPath = databasePath

	return &App{
		Config:     cfg,
		Store:      store,
		Logger:     logger,
		ConfigPath: configPath,
	}, nil
}

func (a *App) Close() error {
	return a.Store.Close()
}

func resolveDBPath(configured string) (string, error) {
	if configured != "" {
		return configured, nil
	}

	dir, err := resolvePath(SYSDATADIR, ".")
	if err != nil {
		return "", err
	}

	return filepath.Join(dir, DBFILE), nil
}

func resolvePath(def string, dev string) (string, error) {
	_, err := os.Stat(def)
	if err == nil {
		return def, nil
	}

	if errors.Is(err, fs.ErrNotExist) {
		return dev, nil
	}

	return "", err
}
