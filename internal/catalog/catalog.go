package catalog

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

type Revival struct {
	Name      string   `json:"name"`
	Host      string   `json:"host"`
	Port      int      `json:"port"`
	Protocols []string `json:"protocols"`
}

type Game struct {
	Serial    string   `json:"serial"`
	Title     string   `json:"title"`
	Region    string   `json:"region"`
	Protocol  string   `json:"protocol"`
	Hostnames []string `json:"hostnames"`
	Revival   string   `json:"revival"`
	Notes     string   `json:"notes"`
}

type file struct {
	Revivals []Revival `json:"revivals"`
	Games    []Game    `json:"games"`
}

type Catalog struct {
	revivals     map[string]Revival
	byHostname   map[string]Game
	bySerial     map[string]Game
}

func Load(path string) (*Catalog, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("catalog: %w", err)
	}

	var f file
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("catalog: %w", err)
	}

	c := &Catalog{
		revivals:   make(map[string]Revival, len(f.Revivals)),
		byHostname: make(map[string]Game),
		bySerial:   make(map[string]Game, len(f.Games)),
	}

	for _, r := range f.Revivals {
		if r.Name == "" || r.Host == "" || r.Port < 1 || r.Port > 65535 {
			return nil, fmt.Errorf("catalog: invalid revival entry %q", r.Name)
		}
		c.revivals[r.Name] = r
	}

	for _, g := range f.Games {
		if g.Serial == "" {
			return nil, fmt.Errorf("catalog: game %q has no serial", g.Title)
		}
		if _, ok := c.revivals[g.Revival]; !ok {
			return nil, fmt.Errorf("catalog: game %q references unknown revival %q", g.Serial, g.Revival)
		}
		c.bySerial[g.Serial] = g
		for _, h := range g.Hostnames {
			c.byHostname[normalize(h)] = g
		}
	}

	return c, nil
}

func normalize(h string) string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(h), "."))
}

func (c *Catalog) RevivalByName(name string) (Revival, bool) {
	r, ok := c.revivals[name]
	return r, ok
}

func (c *Catalog) GameByHostname(hostname string) (Game, bool) {
	g, ok := c.byHostname[normalize(hostname)]
	return g, ok
}

func (c *Catalog) GameBySerial(serial string) (Game, bool) {
	g, ok := c.bySerial[serial]
	return g, ok
}
