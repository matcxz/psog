package dns

import (
	"encoding/binary"
	"net"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"psog/internal/catalog"
)

func encodeName(name string) []byte {
	var out []byte
	for _, label := range strings.Split(name, ".") {
		out = append(out, byte(len(label)))
		out = append(out, label...)
	}
	return append(out, 0)
}

func buildQuery(id uint16, name string) []byte {
	header := make([]byte, 12)
	binary.BigEndian.PutUint16(header[0:2], id)
	binary.BigEndian.PutUint16(header[2:4], 0x0100)
	binary.BigEndian.PutUint16(header[4:6], 1)
	q := append(header, encodeName(name)...)
	return append(q, 0x00, 0x01, 0x00, 0x01)
}

func buildAnswer(query []byte, ip string) []byte {
	_, _, qend, err := parseQuestion(query)
	if err != nil {
		return nil
	}
	out := make([]byte, 0, qend+16)
	out = append(out, query[:2]...)
	out = append(out, 0x81, 0x80)
	out = append(out, 0x00, 0x01)
	out = append(out, 0x00, 0x01)
	out = append(out, 0x00, 0x00, 0x00, 0x00)
	out = append(out, query[12:qend]...)
	out = append(out, 0xC0, 0x0C, 0x00, 0x01, 0x00, 0x01, 0x00, 0x00, 0x00, 0x3C, 0x00, 0x04)
	for _, part := range strings.Split(ip, ".") {
		v, _ := strconv.Atoi(part)
		out = append(out, byte(v))
	}
	return out
}

func startFakeUpstream(t *testing.T, answerIP string) (string, *int32) {
	t.Helper()
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })

	var count int32
	go func() {
		buf := make([]byte, 4096)
		for {
			n, addr, err := conn.ReadFrom(buf)
			if err != nil {
				return
			}
			atomic.AddInt32(&count, 1)
			resp := buildAnswer(buf[:n], answerIP)
			if resp != nil {
				conn.WriteTo(resp, addr)
			}
		}
	}()
	return conn.LocalAddr().String(), &count
}

func startServer(t *testing.T, profile string, zones []catalog.Zone, fallback string) *Server {
	t.Helper()
	s, err := New(Options{
		Profile:   profile,
		Address:   "127.0.0.1:0",
		Zones:     zones,
		Fallback:  fallback,
		Timeout:   2 * time.Second,
		CacheTTL:  time.Minute,
		CacheSize: 16,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func queryUDP(t *testing.T, addr string, id uint16, name string) []byte {
	t.Helper()
	conn, err := net.Dial("udp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := conn.Write(buildQuery(id, name)); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4096)
	n, err := conn.Read(buf)
	if err != nil {
		t.Fatal(err)
	}
	return buf[:n]
}

func answerIP(t *testing.T, resp []byte) string {
	t.Helper()
	_, _, qend, err := parseQuestion(resp)
	if err != nil {
		t.Fatalf("parseQuestion on response: %v", err)
	}
	rr := resp[qend:]
	if len(rr) < 16 || rr[0] != 0xC0 || rr[1] != 0x0C {
		t.Fatalf("unexpected answer section: %x", rr)
	}
	if binary.BigEndian.Uint16(rr[2:4]) != 1 {
		t.Fatalf("answer type is not A: %d", binary.BigEndian.Uint16(rr[2:4]))
	}
	if binary.BigEndian.Uint16(rr[10:12]) != 4 {
		t.Fatalf("bad rdlength: %d", binary.BigEndian.Uint16(rr[10:12]))
	}
	return net.IP(rr[12:16]).String()
}

func TestZoneForwardAndCache(t *testing.T) {
	upstream, count := startFakeUpstream(t, "9.9.9.9")
	s := startServer(t, "default", []catalog.Zone{
		{Suffix: "example.test", Upstream: upstream},
	}, "1.1.1.1:53")

	resp := queryUDP(t, s.Addr(), 0x1111, "host.example.test")
	if ip := answerIP(t, resp); ip != "9.9.9.9" {
		t.Fatalf("answer IP: got %s", ip)
	}
	if binary.BigEndian.Uint16(resp[0:2]) != 0x1111 {
		t.Fatalf("transaction ID mismatch: %x", resp[0:2])
	}
	if got := atomic.LoadInt32(count); got != 1 {
		t.Fatalf("upstream queries: got %d want 1", got)
	}

	resp2 := queryUDP(t, s.Addr(), 0x2222, "host.example.test")
	if ip := answerIP(t, resp2); ip != "9.9.9.9" {
		t.Fatalf("cached answer IP: got %s", ip)
	}
	if binary.BigEndian.Uint16(resp2[0:2]) != 0x2222 {
		t.Fatalf("cached transaction ID mismatch: %x", resp2[0:2])
	}
	if got := atomic.LoadInt32(count); got != 1 {
		t.Fatalf("cache miss, upstream queries: got %d want 1", got)
	}
}

func TestFallbackForward(t *testing.T) {
	_, count := startFakeUpstream(t, "9.9.9.9")
	fallback, fallbackCount := startFakeUpstream(t, "8.8.8.8")
	s := startServer(t, "default", []catalog.Zone{
		{Suffix: "example.test", Upstream: "127.0.0.1:1"},
	}, fallback)

	resp := queryUDP(t, s.Addr(), 0x3333, "other.org")
	if ip := answerIP(t, resp); ip != "8.8.8.8" {
		t.Fatalf("fallback answer IP: got %s", ip)
	}
	if got := atomic.LoadInt32(count); got != 0 {
		t.Fatalf("zone upstream must not be queried: got %d", got)
	}
	if got := atomic.LoadInt32(fallbackCount); got != 1 {
		t.Fatalf("fallback queries: got %d want 1", got)
	}
}

func TestTCPQuery(t *testing.T) {
	upstream, _ := startFakeUpstream(t, "7.7.7.7")
	s := startServer(t, "default", []catalog.Zone{
		{Suffix: "example.test", Upstream: upstream},
	}, "1.1.1.1:53")

	conn, err := net.DialTimeout("tcp", s.Addr(), 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(2 * time.Second))

	query := buildQuery(0x4444, "host.example.test")
	out := make([]byte, 2+len(query))
	binary.BigEndian.PutUint16(out, uint16(len(query)))
	copy(out[2:], query)
	if _, err := conn.Write(out); err != nil {
		t.Fatal(err)
	}

	lenBuf := make([]byte, 2)
	if _, err := readFull(conn, lenBuf); err != nil {
		t.Fatal(err)
	}
	resp := make([]byte, binary.BigEndian.Uint16(lenBuf))
	if _, err := readFull(conn, resp); err != nil {
		t.Fatal(err)
	}
	if ip := answerIP(t, resp); ip != "7.7.7.7" {
		t.Fatalf("tcp answer IP: got %s", ip)
	}
}
