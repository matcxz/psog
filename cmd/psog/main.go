package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"psog/internal/catalog"
	"psog/internal/config"
	"psog/internal/dns"
)

func main() {
	configPath := flag.String("config", "config.json", "path to configuration file")
	flag.Parse()

	if err := run(*configPath); err != nil {
		fmt.Fprintln(os.Stderr, "psog:", err)
		os.Exit(1)
	}
}

func run(configPath string) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}

	cat, err := catalog.Load(cfg.Catalog)
	if err != nil {
		return err
	}

	servers := make([]*dns.Server, 0, len(cfg.Listeners))
	for _, l := range cfg.Listeners {
		profile, ok := cat.Profile(l.Profile)
		if !ok {
			return fmt.Errorf("config: listener profile %q not found in catalog (available: %v)", l.Profile, cat.ProfileNames())
		}
		server, err := dns.New(dns.Options{
			Profile:   l.Profile,
			Address:   l.Address,
			Zones:     profile.Zones,
			Fallback:  cfg.Fallback,
			Timeout:   cfg.TimeoutDuration(),
			CacheTTL:  cfg.CacheTTLDuration(),
			CacheSize: cfg.CacheSize,
		})
		if err != nil {
			return err
		}
		if err := server.Start(); err != nil {
			return err
		}
		servers = append(servers, server)
		fmt.Fprintf(os.Stderr, "psog: profile %q listening on %s (%d zones, fallback %s)\n", l.Profile, server.Addr(), len(profile.Zones), cfg.Fallback)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()

	for _, s := range servers {
		s.Close()
	}
	return nil
}
