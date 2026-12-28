package proxy

import (
	"fmt"
	"io"
	"net"
	"sync"

	"psog/internal/catalog"
	"psog/internal/config"
)

type Proxy struct {
	listen  string
	target  string
	ln      net.Listener
	closeCh chan struct{}
	once    sync.Once
}

func New(cfg config.Proxy, cat *catalog.Catalog) (*Proxy, error) {
	revival, ok := cat.RevivalByName(cfg.Revival)
	if !ok {
		return nil, fmt.Errorf("proxy: revival %q not found in catalog", cfg.Revival)
	}

	return &Proxy{
		listen:  fmt.Sprintf("%s:%d", cfg.Listen, cfg.Port),
		target:  net.JoinHostPort(revival.Host, fmt.Sprintf("%d", revival.Port)),
		closeCh: make(chan struct{}),
	}, nil
}

func (p *Proxy) Start() error {
	ln, err := net.Listen("tcp", p.listen)
	if err != nil {
		return fmt.Errorf("proxy: listen on %s: %w", p.listen, err)
	}
	p.ln = ln
	go p.serve()
	return nil
}

func (p *Proxy) Addr() string {
	return p.ln.Addr().String()
}

func (p *Proxy) Close() error {
	p.once.Do(func() { close(p.closeCh) })
	return p.ln.Close()
}

func (p *Proxy) serve() {
	for {
		client, err := p.ln.Accept()
		if err != nil {
			select {
			case <-p.closeCh:
				return
			default:
				continue
			}
		}
		go p.forward(client)
	}
}

func (p *Proxy) forward(client net.Conn) {
	upstream, err := net.Dial("tcp", p.target)
	if err != nil {
		client.Close()
		return
	}

	done := make(chan struct{}, 2)
	go pipe(upstream, client, done)
	go pipe(client, upstream, done)

	<-done
	<-done
	client.Close()
	upstream.Close()
}

func pipe(dst net.Conn, src net.Conn, done chan<- struct{}) {
	io.Copy(dst, src)
	if c, ok := dst.(*net.TCPConn); ok {
		c.CloseWrite()
	}
	done <- struct{}{}
}
