package dns

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"psog/internal/catalog"
)

type Options struct {
	Profile   string
	Address   string
	Zones     []catalog.Zone
	Fallback  string
	Timeout   time.Duration
	CacheTTL  time.Duration
	CacheSize int
}

type Server struct {
	opts    Options
	profile catalog.Profile
	udp     *net.UDPConn
	tcp     net.Listener
	cache   *cache
	closeCh chan struct{}
	once    sync.Once
}

func New(opts Options) (*Server, error) {
	if opts.Timeout <= 0 {
		return nil, errors.New("dns: timeout must be positive")
	}
	return &Server{
		opts:    opts,
		profile: catalog.Profile{Zones: opts.Zones},
		cache:   newCache(opts.CacheTTL, opts.CacheSize),
		closeCh: make(chan struct{}),
	}, nil
}

func (s *Server) Start() error {
	udpAddr, err := net.ResolveUDPAddr("udp", s.opts.Address)
	if err != nil {
		return fmt.Errorf("dns: %s: %w", s.opts.Address, err)
	}
	udp, err := net.ListenUDP("udp", udpAddr)
	if err != nil {
		return fmt.Errorf("dns: udp %s: %w", s.opts.Address, err)
	}
	local := udp.LocalAddr().(*net.UDPAddr)
	tcp, err := net.Listen("tcp", local.String())
	if err != nil {
		udp.Close()
		return fmt.Errorf("dns: tcp %s: %w", s.opts.Address, err)
	}
	s.udp = udp
	s.tcp = tcp
	go s.serveUDP()
	go s.serveTCP()
	return nil
}

func (s *Server) Addr() string {
	if s.udp != nil {
		return s.udp.LocalAddr().String()
	}
	return s.opts.Address
}

func (s *Server) Close() error {
	var err error
	s.once.Do(func() {
		close(s.closeCh)
		if s.udp != nil {
			err = s.udp.Close()
		}
		if s.tcp != nil {
			s.tcp.Close()
		}
	})
	return err
}

func (s *Server) serveUDP() {
	buf := make([]byte, 65535)
	for {
		n, client, err := s.udp.ReadFromUDP(buf)
		if err != nil {
			return
		}
		query := make([]byte, n)
		copy(query, buf[:n])
		go func() {
			if resp := s.handle(query); resp != nil {
				s.udp.WriteToUDP(resp, client)
			}
		}()
	}
}

func (s *Server) serveTCP() {
	for {
		conn, err := s.tcp.Accept()
		if err != nil {
			return
		}
		go s.handleTCP(conn)
	}
}

func (s *Server) handleTCP(conn net.Conn) {
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(s.opts.Timeout))
	lenBuf := make([]byte, 2)
	if _, err := readFull(conn, lenBuf); err != nil {
		return
	}
	query := make([]byte, binary.BigEndian.Uint16(lenBuf))
	if _, err := readFull(conn, query); err != nil {
		return
	}
	resp := s.handle(query)
	if resp == nil {
		return
	}
	out := make([]byte, 2+len(resp))
	binary.BigEndian.PutUint16(out, uint16(len(resp)))
	copy(out[2:], resp)
	conn.Write(out)
}

func readFull(conn net.Conn, buf []byte) (int, error) {
	total := 0
	for total < len(buf) {
		n, err := conn.Read(buf[total:])
		if err != nil {
			return total, err
		}
		total += n
	}
	return total, nil
}

func (s *Server) handle(query []byte) []byte {
	name, qtype, _, err := parseQuestion(query)
	if err != nil {
		return nil
	}

	upstream, ok := s.profile.UpstreamFor(name)
	if !ok {
		upstream = s.opts.Fallback
	}

	cacheable := binary.BigEndian.Uint16(query[4:6]) == 1
	key := ""
	if cacheable {
		key = s.opts.Profile + "\x00" + NormalizeKey(name) + "\x00" + strconv.Itoa(int(qtype))
		if resp, ok := s.cache.get(key); ok {
			out := make([]byte, len(resp))
			copy(out, resp)
			copy(out[:2], query[:2])
			return out
		}
	}

	resp, err := forward(upstream, query, s.opts.Timeout)
	if err != nil {
		return nil
	}
	if cacheable {
		s.cache.set(key, resp)
	}
	return resp
}

func NormalizeKey(name string) string {
	return catalog.Normalize(name)
}

func forward(addr string, query []byte, timeout time.Duration) ([]byte, error) {
	resp, err := forwardUDP(addr, query, timeout)
	if err != nil {
		return nil, err
	}
	if len(resp) >= 4 && resp[2]&0x02 != 0 {
		if tcpResp, tcpErr := forwardTCP(addr, query, timeout); tcpErr == nil {
			return tcpResp, nil
		}
	}
	return resp, nil
}

func forwardUDP(addr string, query []byte, timeout time.Duration) ([]byte, error) {
	conn, err := net.Dial("udp", addr)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(timeout))
	if _, err := conn.Write(query); err != nil {
		return nil, err
	}
	buf := make([]byte, 65535)
	n, err := conn.Read(buf)
	if err != nil {
		return nil, err
	}
	resp := make([]byte, n)
	copy(resp, buf[:n])
	return resp, nil
}

func forwardTCP(addr string, query []byte, timeout time.Duration) ([]byte, error) {
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(timeout))
	out := make([]byte, 2+len(query))
	binary.BigEndian.PutUint16(out, uint16(len(query)))
	copy(out[2:], query)
	if _, err := conn.Write(out); err != nil {
		return nil, err
	}
	lenBuf := make([]byte, 2)
	if _, err := readFull(conn, lenBuf); err != nil {
		return nil, err
	}
	resp := make([]byte, binary.BigEndian.Uint16(lenBuf))
	if _, err := readFull(conn, resp); err != nil {
		return nil, err
	}
	return resp, nil
}

func parseQuestion(packet []byte) (name string, qtype uint16, end int, err error) {
	if len(packet) < 12 {
		return "", 0, 0, errors.New("dns: packet shorter than header")
	}
	if binary.BigEndian.Uint16(packet[4:6]) == 0 {
		return "", 0, 0, errors.New("dns: no question")
	}
	name, end, err = readName(packet, 12)
	if err != nil {
		return "", 0, 0, err
	}
	if end+4 > len(packet) {
		return "", 0, 0, errors.New("dns: truncated question")
	}
	qtype = binary.BigEndian.Uint16(packet[end : end+2])
	return name, qtype, end + 4, nil
}

func readName(packet []byte, offset int) (string, int, error) {
	labels := []string{}
	jumps := 0
	jumped := false
	next := offset

	for {
		if offset >= len(packet) {
			return "", 0, errors.New("dns: name out of bounds")
		}
		length := int(packet[offset])
		if length == 0 {
			if !jumped {
				next = offset + 1
			}
			break
		}
		if length&0xC0 == 0xC0 {
			if offset+1 >= len(packet) {
				return "", 0, errors.New("dns: truncated pointer")
			}
			ptr := ((length & 0x3F) << 8) | int(packet[offset+1])
			if !jumped {
				next = offset + 2
				jumped = true
			}
			jumps++
			if jumps > 128 || ptr >= len(packet) {
				return "", 0, errors.New("dns: pointer loop")
			}
			offset = ptr
			continue
		}
		offset++
		if offset+length > len(packet) {
			return "", 0, errors.New("dns: label out of bounds")
		}
		labels = append(labels, string(packet[offset:offset+length]))
		offset += length
	}

	return strings.Join(labels, "."), next, nil
}
