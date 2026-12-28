package config

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"
)

type Listener struct {
	Profile string `json:"profile"`
	Address string `json:"address"`
}

type Config struct {
	Catalog   string     `json:"catalog"`
	Listeners []Listener `json:"listeners"`
	Fallback  string     `json:"fallback_upstream"`
	Timeout   int        `json:"timeout_ms"`
	CacheTTL  int        `json:"cache_ttl_seconds"`
	CacheSize int        `json:"cache_size"`
}

func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	cfg.defaults()

	if !filepath.IsAbs(cfg.Catalog) {
		cfg.Catalog = filepath.Join(filepath.Dir(path), cfg.Catalog)
	}

	if err := validateAddr(cfg.Fallback); err != nil {
		return nil, fmt.Errorf("config: fallback_upstream: %w", err)
	}
	if len(cfg.Listeners) == 0 {
		return nil, fmt.Errorf("config: no listeners defined")
	}
	for i, l := range cfg.Listeners {
		if l.Profile == "" {
			return nil, fmt.Errorf("config: listener %d has no profile", i)
		}
		if err := validateAddr(l.Address); err != nil {
			return nil, fmt.Errorf("config: listener %q: %w", l.Profile, err)
		}
	}
	return &cfg, nil
}

func (c *Config) defaults() {
	if c.Catalog == "" {
		c.Catalog = "catalog/catalog.json"
	}
	if c.Fallback == "" {
		c.Fallback = "1.1.1.1:53"
	}
	if c.Timeout <= 0 {
		c.Timeout = 3000
	}
	if c.CacheTTL <= 0 {
		c.CacheTTL = 60
	}
	if c.CacheSize <= 0 {
		c.CacheSize = 4096
	}
}

func (c *Config) TimeoutDuration() time.Duration {
	return time.Duration(c.Timeout) * time.Millisecond
}

func (c *Config) CacheTTLDuration() time.Duration {
	return time.Duration(c.CacheTTL) * time.Second
}

func validateAddr(addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil || host == "" || port == "" {
		return fmt.Errorf("invalid address %q (want host:port)", addr)
	}
	return nil
}
