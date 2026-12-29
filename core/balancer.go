package core

import (
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"net"
	"sort"
	"strconv"
	"sync"
	"time"
)

// Balancer is the single-port SOCKS5 frontend spreading connections over
// healthy tunnels with per-connection failover (port of the manager design).
type Balancer struct {
	bind string
	port int
	mgr  *Manager
	user string
	pass string

	mu      sync.Mutex // guards alive, stopped, ln
	alive   bool
	stopped bool
	ln      net.Listener
	clients map[net.Conn]struct{}
	sem     chan struct{}
	rr      int // round-robin cursor; only touched under mgr.mu in pick
}

type BalancerState struct {
	Port    int      `json:"port"`
	Bind    string   `json:"bind"`
	Running bool     `json:"running"`
	Healthy []string `json:"healthy"`
}

func NewBalancer(bind string, port int, mgr *Manager, user, pass string) *Balancer {
	return &Balancer{bind: bind, port: port, mgr: mgr, user: user, pass: pass, clients: map[net.Conn]struct{}{}, sem: make(chan struct{}, 256)}
}

func (b *Balancer) State() BalancerState {
	b.mu.Lock()
	defer b.mu.Unlock()
	return BalancerState{Port: b.port, Bind: b.bind, Running: b.alive}
}

// Start binds the port synchronously, so a busy port is reported to the caller
// instead of leaving a balancer that claims to run.
func (b *Balancer) Start() error {
	ln, err := net.Listen("tcp", net.JoinHostPort(b.bind, strconv.Itoa(b.port)))
	if err != nil {
		return err
	}
	b.mu.Lock()
	if b.stopped {
		b.mu.Unlock()
		_ = ln.Close()
		return nil
	}
	b.ln = ln
	b.alive = true
	b.mu.Unlock()
	go b.accept(ln)
	return nil
}

func (b *Balancer) Stop() {
	b.mu.Lock()
	if b.stopped {
		b.mu.Unlock()
		return
	}
	b.stopped = true
	b.alive = false
	ln := b.ln
	clients := make([]net.Conn, 0, len(b.clients))
	for conn := range b.clients {
		clients = append(clients, conn)
	}
	b.mu.Unlock()
	if ln != nil {
		_ = ln.Close()
	}
	for _, conn := range clients {
		_ = conn.Close()
	}
}

func (b *Balancer) accept(ln net.Listener) {
	backoff := 50 * time.Millisecond
	for {
		conn, err := ln.Accept()
		if err != nil {
			b.mu.Lock()
			stopped := b.stopped
			if stopped {
				b.alive = false
			}
			b.mu.Unlock()
			if stopped || errors.Is(err, net.ErrClosed) {
				return
			}
			if ne, ok := err.(net.Error); ok && ne.Temporary() {
				time.Sleep(backoff)
				if backoff < time.Second {
					backoff *= 2
				}
				continue
			}
			b.mu.Lock()
			b.alive = false
			b.mu.Unlock()
			return
		}
		backoff = 50 * time.Millisecond
		select {
		case b.sem <- struct{}{}:
		default:
			_ = conn.Close()
			continue
		}
		b.mu.Lock()
		if b.stopped {
			b.mu.Unlock()
			<-b.sem
			_ = conn.Close()
			return
		}
		b.clients[conn] = struct{}{}
		b.mu.Unlock()
		go func(c net.Conn) {
			defer func() {
				b.mu.Lock()
				delete(b.clients, c)
				b.mu.Unlock()
				<-b.sem
			}()
			b.handle(c)
		}(conn)
	}
}

// pick chooses the next healthy run-mode instance (round-robin).
func (b *Balancer) pick(exclude map[string]bool) *Instance {
	m := b.mgr
	m.mu.Lock()
	defer m.mu.Unlock()
	var healthy []*Instance
	for n, i := range m.instances {
		if i.Mode == "run" && i.Status == "online" && !exclude[n] {
			healthy = append(healthy, i)
		}
	}
	if len(healthy) == 0 {
		return nil
	}
	// stable order so round-robin does not depend on map iteration
	sort.Slice(healthy, func(a, c int) bool { return healthy[a].Name < healthy[c].Name })
	b.rr++
	return healthy[b.rr%len(healthy)]
}

func (b *Balancer) handle(client net.Conn) {
	defer client.Close()
	deadline := time.Now().Add(20 * time.Second)
	if err := client.SetDeadline(deadline); err != nil {
		return
	}
	// greeting
	g, err := recvExact(client, 2)
	if err != nil || len(g) != 2 || g[0] != 5 || g[1] == 0 {
		return
	}
	methods, err := recvExact(client, int(g[1]))
	if err != nil {
		return
	}
	needAuth := b.user != "" || b.pass != ""
	if needAuth {
		if b.user == "" || b.pass == "" || !containsByte(methods, 2) {
			_ = writeFull(client, []byte{5, 0xff})
			return
		}
		if err = writeFull(client, []byte{5, 2}); err != nil {
			return
		}
		auth, err := recvExact(client, 2)
		if err != nil || len(auth) != 2 || auth[0] != 1 || auth[1] == 0 {
			return
		}
		ulen, err := recvExact(client, 1)
		if err != nil || len(ulen) != 1 || ulen[0] == 0 {
			return
		}
		uname, err := recvExact(client, int(ulen[0]))
		if err != nil {
			return
		}
		plen, err := recvExact(client, 1)
		if err != nil || len(plen) != 1 || plen[0] == 0 {
			return
		}
		pw, err := recvExact(client, int(plen[0]))
		if err != nil {
			return
		}
		userOK := subtle.ConstantTimeCompare(uname, []byte(b.user))
		passOK := subtle.ConstantTimeCompare(pw, []byte(b.pass))
		if userOK&passOK != 1 {
			_ = writeFull(client, []byte{1, 1})
			return
		}
		if err = writeFull(client, []byte{1, 0}); err != nil {
			return
		}
	} else {
		if !containsByte(methods, 0) {
			_ = writeFull(client, []byte{5, 0xff})
			return
		}
		if err = writeFull(client, []byte{5, 0}); err != nil {
			return
		}
	}
	// request
	r, err := recvExact(client, 4)
	if err != nil || len(r) != 4 || r[0] != 5 || r[2] != 0 || r[1] != 1 {
		_ = writeFull(client, []byte{5, 7, 0, 1, 0, 0, 0, 0, 0, 0})
		return
	}
	var host string
	switch r[3] {
	case 1:
		b4, readErr := recvExact(client, 4)
		if readErr != nil || len(b4) != 4 {
			return
		}
		host = net.IP(b4).String()
	case 3:
		nb, readErr := recvExact(client, 1)
		if readErr != nil || len(nb) != 1 || nb[0] == 0 {
			return
		}
		hb, readErr := recvExact(client, int(nb[0]))
		if readErr != nil || len(hb) != int(nb[0]) {
			return
		}
		host = string(hb)
	case 4:
		b16, readErr := recvExact(client, 16)
		if readErr != nil || len(b16) != 16 {
			return
		}
		host = net.IP(b16).String()
	default:
		_ = writeFull(client, []byte{5, 8, 0, 1, 0, 0, 0, 0, 0, 0})
		return
	}
	pb, err := recvExact(client, 2)
	if err != nil || len(pb) != 2 {
		return
	}
	port := int(binary.BigEndian.Uint16(pb))
	if host == "" || len(host) > 255 || port == 0 {
		_ = writeFull(client, []byte{5, 1, 0, 1, 0, 0, 0, 0, 0, 0})
		return
	}
	// failover across up to 3 healthy upstreams
	tried := map[string]bool{}
	var upstream *Instance
	var uconn net.Conn
	for attempt := 0; attempt < 3; attempt++ {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			break
		}
		attemptTimeout := 5 * time.Second
		if remaining < attemptTimeout {
			attemptTimeout = remaining
		}
		cand := b.pick(tried)
		if cand == nil {
			break
		}
		tried[cand.Name] = true
		c, err := DialSOCKS5("127.0.0.1", cand.Port, host, port, attemptTimeout, "", "")
		if err != nil {
			continue
		}
		upstream, uconn = cand, c
		break
	}
	if uconn == nil {
		_ = writeFull(client, []byte{5, 1, 0, 1, 0, 0, 0, 0, 0, 0})
		return
	}
	defer uconn.Close()
	var portOut [2]byte
	binary.BigEndian.PutUint16(portOut[:], uint16(b.port))
	if err := writeFull(client, append([]byte{5, 0, 0, 1, 0, 0, 0, 0}, portOut[:]...)); err != nil {
		return
	}
	if err := client.SetDeadline(time.Time{}); err != nil {
		return
	}
	relay(client, uconn, upstream.Name)
}

func containsByte(b []byte, c byte) bool {
	for _, v := range b {
		if v == c {
			return true
		}
	}
	return false
}

func relay(a, b net.Conn, name string) {
	done := make(chan struct{}, 2)
	var deadlineMu sync.Mutex
	touch := func() {
		deadlineMu.Lock()
		deadline := time.Now().Add(2 * time.Minute)
		_ = a.SetDeadline(deadline)
		_ = b.SetDeadline(deadline)
		deadlineMu.Unlock()
	}
	pump := func(src, dst net.Conn) {
		defer func() { done <- struct{}{} }()
		buf := make([]byte, 32*1024)
		for {
			n, err := src.Read(buf)
			if n > 0 {
				touch()
				if werr := writeFull(dst, buf[:n]); werr != nil {
					break
				}
			}
			if err != nil {
				break
			}
		}
		if cw, ok := dst.(interface{ CloseWrite() error }); ok {
			_ = cw.CloseWrite()
		}
	}
	_ = a.SetDeadline(time.Now().Add(2 * time.Minute))
	_ = b.SetDeadline(time.Now().Add(2 * time.Minute))
	go pump(a, b)
	go pump(b, a)
	<-done
	<-done
	_ = a.Close()
	_ = b.Close()
}
