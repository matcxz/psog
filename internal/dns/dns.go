package dns

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"time"

	"psog/internal/catalog"
	"psog/internal/config"
)

const (
	qtypeA    = 1
	qtypeANY  = 255
	recordTTL = 60
)

type Server struct {
	cfg      config.DNS
	catalog  *catalog.Catalog
	conn     *net.UDPConn
	upstream *net.UDPAddr
}

func New(cfg config.DNS, cat *catalog.Catalog) (*Server, error) {
	ip := net.ParseIP(cfg.AnswerIP).To4()
	if ip == nil {
		return nil, fmt.Errorf("dns: answer_ip %q is not IPv4", cfg.AnswerIP)
	}

	upstream, err := net.ResolveUDPAddr("udp", cfg.Upstream)
	if err != nil {
		return nil, fmt.Errorf("dns: upstream %q: %w", cfg.Upstream, err)
	}

	addr := &net.UDPAddr{IP: net.ParseIP(cfg.Listen), Port: cfg.Port}
	conn, err := net.ListenUDP("udp", addr)
	if err != nil {
		return nil, fmt.Errorf("dns: listen on %s:%d: %w", cfg.Listen, cfg.Port, err)
	}

	return &Server{cfg: cfg, catalog: cat, conn: conn, upstream: upstream}, nil
}

func (s *Server) Start() {
	go s.serve()
}

func (s *Server) Addr() string {
	return s.conn.LocalAddr().String()
}

func (s *Server) Close() error {
	return s.conn.Close()
}

func (s *Server) serve() {
	buf := make([]byte, 4096)
	for {
		n, client, err := s.conn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		packet := make([]byte, n)
		copy(packet, buf[:n])
		go s.handle(packet, client)
	}
}

func (s *Server) handle(query []byte, client *net.UDPAddr) {
	question, qname, qtype, err := parseQuestion(query)
	if err != nil {
		return
	}

	if qtype != qtypeA && qtype != qtypeANY {
		s.forward(query, client)
		return
	}

	if _, ok := s.catalog.GameByHostname(qname); !ok {
		s.forward(query, client)
		return
	}

	s.conn.WriteToUDP(aResponse(query, question, net.ParseIP(s.cfg.AnswerIP).To4()), client)
}

func (s *Server) forward(query []byte, client *net.UDPAddr) {
	up, err := net.DialUDP("udp", nil, s.upstream)
	if err != nil {
		return
	}
	defer up.Close()

	up.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := up.Write(query); err != nil {
		return
	}

	buf := make([]byte, 4096)
	n, err := up.Read(buf)
	if err != nil {
		return
	}
	s.conn.WriteToUDP(buf[:n], client)
}

func parseQuestion(packet []byte) (question []byte, name string, qtype uint16, err error) {
	if len(packet) < 12 {
		return nil, "", 0, errors.New("dns: packet shorter than header")
	}
	if binary.BigEndian.Uint16(packet[4:6]) == 0 {
		return nil, "", 0, errors.New("dns: no question")
	}

	name, end, err := readName(packet, 12)
	if err != nil {
		return nil, "", 0, err
	}
	if end+4 > len(packet) {
		return nil, "", 0, errors.New("dns: truncated question")
	}

	qtype = binary.BigEndian.Uint16(packet[end : end+2])
	return packet[12 : end+4], name, qtype, nil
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

	return joinLabels(labels), next, nil
}

func joinLabels(labels []string) string {
	out := ""
	for i, l := range labels {
		if i > 0 {
			out += "."
		}
		out += l
	}
	return out
}

func aResponse(query, question []byte, ip net.IP) []byte {
	out := make([]byte, 0, 12+len(question)+16)
	id := query[:2]

	out = append(out, id...)
	out = append(out, 0x81, 0x80) // response, recursion available, no error
	out = append(out, 0x00, 0x01) // one question
	out = append(out, 0x00, 0x01) // one answer
	out = append(out, 0x00, 0x00) // no authority
	out = append(out, 0x00, 0x00) // no additional
	out = append(out, question...)

	out = append(out, 0xC0, 0x0C)       // name pointer to question
	out = append(out, 0x00, 0x01)       // type A
	out = append(out, 0x00, 0x01)       // class IN
	out = append(out, 0x00, 0x00, 0x00, byte(recordTTL)) // ttl
	out = append(out, 0x00, 0x04)       // rdlength
	out = append(out, ip.To4()...)

	return out
}
