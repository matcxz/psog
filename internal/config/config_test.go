package config

import (
	"os"
	"path/filepath"
	"testing"
)

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadAppliesDefaults(t *testing.T) {
	path := writeConfig(t, `{"listeners": [{"profile": "default", "address": "127.0.0.1:5353"}]}`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	wantCatalog := filepath.Join(filepath.Dir(path), "catalog", "catalog.json")
	if cfg.Catalog != wantCatalog {
		t.Errorf("catalog default: got %q want %q", cfg.Catalog, wantCatalog)
	}
	if cfg.Fallback != "1.1.1.1:53" {
		t.Errorf("fallback default: %q", cfg.Fallback)
	}
	if cfg.TimeoutDuration().Milliseconds() != 3000 {
		t.Errorf("timeout default: %v", cfg.TimeoutDuration())
	}
	if cfg.CacheTTLDuration().Seconds() != 60 {
		t.Errorf("cache ttl default: %v", cfg.CacheTTLDuration())
	}
}

func TestLoadKeepsAbsoluteCatalogPath(t *testing.T) {
	path := writeConfig(t, `{
		"catalog": "/etc/psog/catalog.json",
		"listeners": [{"profile": "a", "address": "127.0.0.1:53"}]
	}`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Catalog != "/etc/psog/catalog.json" {
		t.Errorf("absolute catalog path: %q", cfg.Catalog)
	}
}

func TestLoadRejectsNoListeners(t *testing.T) {
	path := writeConfig(t, `{}`)
	if _, err := Load(path); err == nil {
		t.Fatal("expected error for no listeners")
	}
}

func TestLoadRejectsBadAddress(t *testing.T) {
	path := writeConfig(t, `{"listeners": [{"profile": "a", "address": "no-port"}]}`)
	if _, err := Load(path); err == nil {
		t.Fatal("expected error for invalid listener address")
	}
}

func TestLoadRejectsListenerWithoutProfile(t *testing.T) {
	path := writeConfig(t, `{"listeners": [{"address": "127.0.0.1:53"}]}`)
	if _, err := Load(path); err == nil {
		t.Fatal("expected error for listener without profile")
	}
}
