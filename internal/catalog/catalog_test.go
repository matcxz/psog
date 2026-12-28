package catalog

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpstreamForExactWins(t *testing.T) {
	p := Profile{Zones: []Zone{
		{Suffix: "example.com", Upstream: "10.0.0.1:53"},
		{Suffix: "login.example.com", Upstream: "10.0.0.2:53"},
	}}
	got, ok := p.UpstreamFor("login.example.com")
	if !ok || got != "10.0.0.2:53" {
		t.Fatalf("exact match: got %q ok=%v", got, ok)
	}
}

func TestUpstreamForLongestSuffix(t *testing.T) {
	p := Profile{Zones: []Zone{
		{Suffix: "example.com", Upstream: "10.0.0.1:53"},
		{Suffix: "login.example.com", Upstream: "10.0.0.2:53"},
	}}
	got, ok := p.UpstreamFor("auth.login.example.com")
	if !ok || got != "10.0.0.2:53" {
		t.Fatalf("longest suffix: got %q ok=%v", got, ok)
	}
	got, ok = p.UpstreamFor("www.example.com")
	if !ok || got != "10.0.0.1:53" {
		t.Fatalf("base suffix: got %q ok=%v", got, ok)
	}
}

func TestUpstreamForNoMatch(t *testing.T) {
	p := Profile{Zones: []Zone{{Suffix: "example.com", Upstream: "10.0.0.1:53"}}}
	if _, ok := p.UpstreamFor("other.org"); ok {
		t.Fatal("expected no match for other.org")
	}
	if _, ok := p.UpstreamFor("notexample.com"); ok {
		t.Fatal("suffix must match on label boundary")
	}
}

func TestUpstreamForNormalizesCaseAndDot(t *testing.T) {
	p := Profile{Zones: []Zone{{Suffix: "gamespy.com", Upstream: "10.0.0.1:53"}}}
	got, ok := p.UpstreamFor("GPCM.Gamespy.Com.")
	if !ok || got != "10.0.0.1:53" {
		t.Fatalf("normalization: got %q ok=%v", got, ok)
	}
}

func TestLoadValidCatalog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "catalog.json")
	os.WriteFile(path, []byte(`{
		"profiles": {
			"a": {"zones": [{"suffix": "example.com", "upstream": "10.0.0.1:53"}]}
		}
	}`), 0o644)

	c, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if _, ok := c.Profile("a"); !ok {
		t.Fatal("profile a missing")
	}
	if names := c.ProfileNames(); len(names) != 1 {
		t.Fatalf("ProfileNames: %v", names)
	}
}

func TestLoadRejectsBadUpstream(t *testing.T) {
	path := filepath.Join(t.TempDir(), "catalog.json")
	os.WriteFile(path, []byte(`{
		"profiles": {
			"a": {"zones": [{"suffix": "example.com", "upstream": "no-port"}]}
		}
	}`), 0o644)
	if _, err := Load(path); err == nil {
		t.Fatal("expected error for invalid upstream")
	}
}

func TestLoadRejectsEmptyProfiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "catalog.json")
	os.WriteFile(path, []byte(`{"profiles": {}}`), 0o644)
	if _, err := Load(path); err == nil {
		t.Fatal("expected error for empty profiles")
	}
}
