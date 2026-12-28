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
	"psog/internal/proxy"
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

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dnsServer, err := dns.New(cfg.DNS, cat)
	if err != nil {
		return err
	}
	dnsServer.Start()
	fmt.Fprintf(os.Stderr, "psog: dns listening on %s (answering %s for catalog games)\n", dnsServer.Addr(), cfg.DNS.AnswerIP)
	defer dnsServer.Close()

	var proxyServer *proxy.Proxy
	if cfg.Proxy.Revival != "" {
		proxyServer, err = proxy.New(cfg.Proxy, cat)
		if err != nil {
			return err
		}
		if err := proxyServer.Start(); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "psog: proxy listening on %s (revival %s)\n", proxyServer.Addr(), cfg.Proxy.Revival)
		defer proxyServer.Close()
	}

	<-ctx.Done()
	return nil
}
