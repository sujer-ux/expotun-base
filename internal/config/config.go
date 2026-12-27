package config

import (
	"bytes"
	"errors"
	"io/fs"
	"os"

	"github.com/BurntSushi/toml"
)

type Config struct {
	DBPath   string       `toml:"db_path"`
	LogLevel string       `toml:"log_level"`
	Panel    *PanelConfig `toml:"panel"`
}

type PanelConfig struct {
	URL       string `toml:"url"`
	Token     string `toml:"token"`
	InboundID int64  `toml:"inbound_id"`
}

func Get(path string) (Config, bool, error) {
	cfg := Config{LogLevel: "info"}
	_, err := toml.DecodeFile(path, &cfg)
	if errors.Is(err, fs.ErrNotExist) {
		return cfg, false, nil
	}
	if err != nil {
		return Config{}, false, err
	}
	return cfg, true, nil
}
func Save(path string, cfg Config) error {
	var buf bytes.Buffer
	if err := toml.NewEncoder(&buf).Encode(cfg); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, buf.Bytes(), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
