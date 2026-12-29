package core

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// SOCKS5 client helpers + lightweight probes (port of the manager design).

func recvExact(conn net.Conn, n int) ([]byte, error) {
	buf := make([]byte, n)
	_, err := io.ReadFull(conn, buf)
	return buf, err
}

func writeFull(conn net.Conn, data []byte) error {
	for len(data) > 0 {
		n, err := conn.Write(data)
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		data = data[n:]
	}
	return nil
}

// DialSOCKS5 opens a CONNECT tunnel through a local engine instance.
func DialSOCKS5(proxyHost string, proxyPort int, targetHost string, targetPort int,
	timeout time.Duration, user, password string) (net.Conn, error) {
	if targetHost == "" || len(targetHost) > 255 || targetPort < 1 || targetPort > 65535 {
		return nil, fmt.Errorf("invalid SOCKS5 destination")
	}
	if len(user) > 255 || len(password) > 255 {
		return nil, fmt.Errorf("SOCKS5 credentials exceed 255 bytes")
	}
	d := net.Dialer{Timeout: timeout}
	conn, err := d.Dial("tcp", net.JoinHostPort(proxyHost, strconv.Itoa(proxyPort)))
	if err != nil {
		return nil, err
	}
	if err := conn.SetDeadline(time.Now().Add(timeout)); err != nil {
		conn.Close()
		return nil, err
	}
	nm := []byte{5, 1, 0}
	if user != "" && password != "" {
		nm = []byte{5, 2, 0, 2}
	}
	if err = writeFull(conn, nm); err != nil {
		conn.Close()
		return nil, err
	}
	r, err := recvExact(conn, 2)
	if err != nil || r[0] != 5 {
		conn.Close()
		return nil, fmt.Errorf("bad socks version")
	}
	if r[1] == 2 {
		u, p := []byte(user), []byte(password)
		req := append([]byte{1, byte(len(u))}, u...)
		req = append(req, byte(len(p)))
		req = append(req, p...)
		if err = writeFull(conn, req); err != nil {
			conn.Close()
			return nil, err
		}
		ra, err := recvExact(conn, 2)
		if err != nil || ra[1] != 0 {
			conn.Close()
			return nil, fmt.Errorf("socks auth failed")
		}
	} else if r[1] != 0 {
		conn.Close()
		return nil, fmt.Errorf("socks method rejected: %d", r[1])
	}
	host := targetHost
	var addr []byte
	if ip := net.ParseIP(host); ip != nil && ip.To4() != nil {
		addr = append([]byte{1}, ip.To4()...)
	} else if ip := net.ParseIP(host); ip != nil {
		addr = append([]byte{4}, ip.To16()...)
	} else {
		addr = append([]byte{3, byte(len(host))}, []byte(host)...)
	}
	req := append([]byte{5, 1, 0}, addr...)
	var portB [2]byte
	binary.BigEndian.PutUint16(portB[:], uint16(targetPort))
	req = append(req, portB[:]...)
	if err = writeFull(conn, req); err != nil {
		conn.Close()
		return nil, err
	}
	r, err = recvExact(conn, 4)
	if err != nil || r[1] != 0 {
		conn.Close()
		if err == nil {
			err = fmt.Errorf("socks connect failed (code %d)", r[1])
		}
		return nil, err
	}
	switch r[3] {
	case 1:
		if _, err = recvExact(conn, 6); err != nil {
			conn.Close()
			return nil, err
		}
	case 4:
		if _, err = recvExact(conn, 18); err != nil {
			conn.Close()
			return nil, err
		}
	case 3:
		nb, readErr := recvExact(conn, 1)
		if readErr != nil {
			conn.Close()
			return nil, readErr
		}
		if _, err = recvExact(conn, int(nb[0])+2); err != nil {
			conn.Close()
			return nil, err
		}
	default:
		conn.Close()
		return nil, fmt.Errorf("invalid SOCKS5 address type: %d", r[3])
	}
	if err := conn.SetDeadline(time.Time{}); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

// ProbeHTTP performs a small HTTP GET through an open connection.
// Returns status code and elapsed ms.
func ProbeHTTP(conn net.Conn, host, path string, timeout time.Duration) (int, float64, error) {
	start := time.Now()
	if err := conn.SetDeadline(time.Now().Add(timeout)); err != nil {
		return 0, 0, err
	}
	req := fmt.Sprintf("GET %s HTTP/1.1\r\nHost: %s\r\nUser-Agent: dnsforge-probe/1\r\nConnection: close\r\n\r\n", path, host)
	if err := writeFull(conn, []byte(req)); err != nil {
		return 0, 0, err
	}
	buf := make([]byte, 4096)
	head := make([]byte, 0, 8192)
	for !strings.Contains(string(head), "\r\n\r\n") && len(head) < 16384 {
		n, readErr := conn.Read(buf)
		if n > 0 {
			head = append(head, buf[:n]...)
		}
		if readErr != nil {
			return 0, float64(time.Since(start).Microseconds()) / 1000, readErr
		}
	}
	ms := float64(time.Since(start).Microseconds()) / 1000.0
	line := string(head)
	if i := strings.Index(line, "\r\n"); i >= 0 {
		line = line[:i]
	}
	fields := strings.Fields(line)
	if len(fields) < 2 {
		return 0, ms, fmt.Errorf("invalid HTTP status line: %s", line)
	}
	status, parseErr := strconv.Atoi(fields[1])
	if parseErr != nil || (status != 200 && status != 204) {
		return 0, ms, fmt.Errorf("unexpected status: %s", line)
	}
	return status, ms, nil
}

func atoi(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

// ProbeViaSocks = Dial + Probe. ok, latency-ms.
func ProbeViaSocks(port int, host, path string, timeout time.Duration) (bool, float64) {
	deadline := time.Now().Add(timeout)
	conn, err := DialSOCKS5("127.0.0.1", port, host, 80, timeout, "", "")
	if err != nil {
		return false, 0
	}
	defer conn.Close()
	remaining := time.Until(deadline)
	if remaining <= 0 {
		return false, float64(timeout.Microseconds()) / 1000
	}
	status, ms, err := ProbeHTTP(conn, host, path, remaining)
	return err == nil && (status == 200 || status == 204), ms
}

// DownloadViaSocks fetches up to maxBytes through the tunnel. ok, bytes, seconds.
func DownloadViaSocks(port int, host, path string, maxBytes int, timeout time.Duration) (bool, int64, float64) {
	deadline := time.Now().Add(timeout)
	conn, err := DialSOCKS5("127.0.0.1", port, host, 80, timeout, "", "")
	if err != nil {
		return false, 0, 0
	}
	defer conn.Close()
	start := time.Now()
	if err := conn.SetDeadline(deadline); err != nil {
		return false, 0, 0
	}
	req := fmt.Sprintf("GET %s HTTP/1.1\r\nHost: %s\r\nUser-Agent: dnsforge-probe/1\r\nConnection: close\r\n\r\n", path, host)
	if err = writeFull(conn, []byte(req)); err != nil {
		return false, 0, 0
	}
	head := make([]byte, 0, 8192)
	chunk := make([]byte, 4096)
	for !strings.Contains(string(head), "\r\n\r\n") && len(head) < 16384 {
		n, err := conn.Read(chunk)
		head = append(head, chunk[:n]...)
		if err != nil {
			break
		}
	}
	parts := strings.SplitN(string(head), "\r\n\r\n", 2)
	if len(parts) != 2 {
		return false, 0, 0
	}
	statusLine := strings.SplitN(parts[0], "\r\n", 2)[0]
	statusFields := strings.Fields(statusLine)
	if len(statusFields) < 2 || statusFields[1] != "200" {
		return false, 0, 0
	}
	body := int64(len(parts[1]))
	for body < int64(maxBytes) {
		n, err := conn.Read(chunk)
		body += int64(n)
		if err != nil {
			break
		}
	}
	secs := time.Since(start).Seconds()
	return body >= int64(maxBytes)*95/100, body, secs
}

// DNSAlive performs a cheap UDP DNS reachability check (phase-1 prefilter).
func DNSAlive(ip string, port int, domain string, timeout time.Duration) bool {
	qid := uint16(time.Now().UnixNano() & 0xffff)
	labels := ""
	for _, p := range strings.Split(strings.Trim(domain, "."), ".") {
		labels += string(rune(len(p))) + p
	}
	q := labels + "\x00"
	pkt := make([]byte, 0, 512)
	var hdr [12]byte
	binary.BigEndian.PutUint16(hdr[0:2], qid)
	binary.BigEndian.PutUint16(hdr[2:4], 0x0100)
	binary.BigEndian.PutUint16(hdr[4:6], 1)
	pkt = append(pkt, hdr[:]...)
	pkt = append(pkt, []byte(q)...)
	pkt = append(pkt, 0x00, 0x01, 0x00, 0x01)

	d := net.Dialer{Timeout: timeout}
	conn, err := d.Dial("udp", net.JoinHostPort(ip, strconv.Itoa(port)))
	if err != nil {
		return false
	}
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(timeout))
	if _, err = conn.Write(pkt); err != nil {
		return false
	}
	buf := make([]byte, 4096)
	n, err := conn.Read(buf)
	if err != nil || n < 12 {
		return false
	}
	rid := binary.BigEndian.Uint16(buf[0:2])
	flags := binary.BigEndian.Uint16(buf[2:4])
	return rid == qid && (flags&0x8000) != 0
}

// ParseResolverEntry handles IP, IP:PORT, [v6]:PORT, bare v6, CIDR(:PORT).
func ParseResolverEntry(entry string) (string, int, bool) {
	entry = strings.TrimSpace(entry)
	if entry == "" || strings.HasPrefix(entry, "#") {
		return "", 0, false
	}
	port := 53
	host := entry
	if m := bracketRe.FindStringSubmatch(host); m != nil {
		host, port = m[1], atoi(m[2])
	} else if strings.Count(host, ":") == 1 {
		i := strings.LastIndex(host, ":")
		if p := host[i+1:]; isDigits(p) {
			host, port = host[:i], atoi(p)
		}
	}
	host = strings.Trim(host, "[]")
	if i := strings.Index(host, "/"); i >= 0 {
		host = host[:i]
	}
	if host == "" {
		return "", 0, false
	}
	return host, port, true
}

var bracketRe = regexp.MustCompile(`^\[(.+)\]:(\d+)$`)

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}
