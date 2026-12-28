package core

import (
	"encoding/binary"
	"io"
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
	rr      int // round-robin cursor; only touched under mgr.mu in pick
}

type BalancerState struct {
	Port    int      `json:"port"`
	Bind    string   `json:"bind"`
	Running bool     `json:"running"`
	Healthy []string `json:"healthy"`
}

func NewBalancer(bind string, port int, mgr *Manager, user, pass string) *Balancer {
	return &Balancer{bind: bind, port: port, mgr: mgr, user: user, pass: pass}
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
	b.mu.Unlock()
	if ln != nil {
		_ = ln.Close()
	}
}

func (b *Balancer) accept(ln net.Listener) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return // listener closed by Stop
		}
		go b.handle(conn)
	}
}

// pick chooses the next healthy run-mode instance (round-robin).
func (b *Balancer) pick(exclude map[string]bool) *Instance {
	m := b.mgr
	m.mu.Lock()
	defer m.mu.Unlock()
	var healthy []*Instance
	for n, i := range m.instances {
		if i.Mode == "run" && (i.Status == "online" || i.Status == "unhealthy") && !exclude[n] {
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
	client.SetDeadline(time.Now().Add(20 * time.Second))
	// greeting
	g, err := recvExact(client, 2)
	if err != nil || g[0] != 5 {
		return
	}
	nm := int(g[1])
	methods, _ := recvExact(client, nm)
	needAuth := b.user != "" && b.pass != ""
	if needAuth && containsByte(methods, 2) {
		client.Write([]byte{5, 2})
		_, _ = recvExact(client, 2)
		ulen, _ := recvExact(client, 1)
		uname, _ := recvExact(client, int(ulen[0]))
		plen, _ := recvExact(client, 1)
		pw, _ := recvExact(client, int(plen[0]))
		ok := string(uname) == b.user && string(pw) == b.pass
		if ok {
			client.Write([]byte{1, 0})
		} else {
			client.Write([]byte{1, 1})
			return
		}
	} else if containsByte(methods, 0) {
		client.Write([]byte{5, 0})
	} else {
		return
	}
	// request
	r, err := recvExact(client, 4)
	if err != nil || r[1] != 1 {
		client.Write([]byte{5, 7, 0, 1, 0, 0, 0, 0, 0, 0})
		return
	}
	var host string
	switch r[3] {
	case 1:
		b4, _ := recvExact(client, 4)
		host = net.IP(b4).String()
	case 3:
		nb, _ := recvExact(client, 1)
		hb, _ := recvExact(client, int(nb[0]))
		host = string(hb)
	case 4:
		b16, _ := recvExact(client, 16)
		host = net.IP(b16).String()
	default:
		return
	}
	pb, _ := recvExact(client, 2)
	port := int(binary.BigEndian.Uint16(pb))
	// failover across up to 3 healthy upstreams
	tried := map[string]bool{}
	var upstream *Instance
	var uconn net.Conn
	for attempt := 0; attempt < 3; attempt++ {
		cand := b.pick(tried)
		if cand == nil {
			break
		}
		tried[cand.Name] = true
		c, err := DialSOCKS5("127.0.0.1", cand.Port, host, port, 15*time.Second, "", "")
		if err != nil {
			continue
		}
		upstream, uconn = cand, c
		break
	}
	if uconn == nil {
		client.Write([]byte{5, 1, 0, 1, 0, 0, 0, 0, 0, 0})
		return
	}
	defer uconn.Close()
	var portOut [2]byte
	binary.BigEndian.PutUint16(portOut[:], uint16(b.port))
	client.Write(append([]byte{5, 0, 0, 1, 0, 0, 0, 0}, portOut[:]...))
	client.SetDeadline(time.Time{})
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
	pump := func(src, dst net.Conn) {
		defer func() { done <- struct{}{} }()
		buf := make([]byte, 65536)
		for {
			n, err := src.Read(buf)
			if n > 0 {
				if _, werr := dst.Write(buf[:n]); werr != nil {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}
	go pump(a, b)
	go pump(b, a)
	<-done
	<-done
}

var _ = io.EOF
