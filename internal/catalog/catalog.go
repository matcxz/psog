package catalog

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"strings"
)

type Zone struct {
	Suffix   string `json:"suffix"`
	Upstream string `json:"upstream"`
}

type Profile struct {
	Zones []Zone `json:"zones"`
}

type file struct {
	Profiles map[string]Profile `json:"profiles"`
}

type Catalog struct {
	profiles map[string]Profile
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
	if len(f.Profiles) == 0 {
		return nil, fmt.Errorf("catalog: no profiles defined")
	}

	c := &Catalog{profiles: make(map[string]Profile, len(f.Profiles))}
	for name, p := range f.Profiles {
		if name == "" {
			return nil, fmt.Errorf("catalog: profile with empty name")
		}
		if len(p.Zones) == 0 {
			return nil, fmt.Errorf("catalog: profile %q has no zones", name)
		}
		for i, z := range p.Zones {
			z.Suffix = Normalize(z.Suffix)
			if z.Suffix == "" {
				return nil, fmt.Errorf("catalog: profile %q zone %d has empty suffix", name, i)
			}
			host, port, err := net.SplitHostPort(z.Upstream)
			if err != nil || host == "" || port == "" {
				return nil, fmt.Errorf("catalog: profile %q zone %q has invalid upstream %q", name, z.Suffix, z.Upstream)
			}
			p.Zones[i] = z
		}
		c.profiles[name] = p
	}
	return c, nil
}

func (c *Catalog) Profile(name string) (Profile, bool) {
	p, ok := c.profiles[name]
	return p, ok
}

func (c *Catalog) ProfileNames() []string {
	names := make([]string, 0, len(c.profiles))
	for n := range c.profiles {
		names = append(names, n)
	}
	return names
}

func Normalize(name string) string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(name), "."))
}

func (p Profile) UpstreamFor(name string) (string, bool) {
	normalized := Normalize(name)
	best := ""
	bestLen := -1
	for _, z := range p.Zones {
		if z.Suffix == normalized {
			return z.Upstream, true
		}
		if strings.HasSuffix(normalized, "."+z.Suffix) && len(z.Suffix) > bestLen {
			best = z.Upstream
			bestLen = len(z.Suffix)
		}
	}
	if bestLen >= 0 {
		return best, true
	}
	return "", false
}
