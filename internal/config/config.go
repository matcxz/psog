package config

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
)

type DNS struct {
	Listen   string `json:"listen"`
	Port     int    `json:"port"`
	AnswerIP string `json:"answer_ip"`
	Upstream string `json:"upstream"`
}

type Proxy struct {
	Listen  string `json:"listen"`
	Port    int    `json:"port"`
	Revival string `json:"revival"`
}

type Config struct {
	Catalog string `json:"catalog"`
	DNS     DNS    `json:"dns"`
	Proxy   Proxy  `json:"proxy"`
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

	if net.ParseIP(cfg.DNS.AnswerIP).To4() == nil {
		return nil, fmt.Errorf("config: invalid dns.answer_ip %q (must be IPv4)", cfg.DNS.AnswerIP)
	}
	if cfg.DNS.Port < 1 || cfg.DNS.Port > 65535 {
		return nil, fmt.Errorf("config: invalid dns.port %d", cfg.DNS.Port)
	}

	return &cfg, nil
}

func (c *Config) defaults() {
	if c.Catalog == "" {
		c.Catalog = "catalog/games.json"
	}
	if c.DNS.Listen == "" {
		c.DNS.Listen = "0.0.0.0"
	}
	if c.DNS.Port == 0 {
		c.DNS.Port = 53
	}
	if c.DNS.AnswerIP == "" {
		c.DNS.AnswerIP = "127.0.0.1"
	}
	if c.DNS.Upstream == "" {
		c.DNS.Upstream = "1.1.1.1:53"
	}
	if c.Proxy.Listen == "" {
		c.Proxy.Listen = "0.0.0.0"
	}
	if c.Proxy.Port == 0 {
		c.Proxy.Port = 10000
	}
}
