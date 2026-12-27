package core

import (
	"encoding/binary"
	"io"
	"net"
	"strconv"
	"sync"
	"time"
)

// Balancer is the single-port SOCKS5 frontend spreading connections over
// healthy tunnels with per-connection failover (port of the manager design).
type Balancer struct {
	bind    string
	port    int
	mgr     *Manager
	user    string
	pass    string
	alive   bool
	healthy []string
	mu      sync.Mutex
	stop    chan struct{}
	ln      net.Listener
	rr      int
}

type BalancerState struct {
	Port    int      `json:"port"`
	Bind    string   `json:"bind"`
	Running bool     `json:"running"`
	Healthy []string `json:"healthy"`
}

func NewBalancer(bind string, port int, mgr *Manager, user, pass string) *Balancer {
	return &Balancer{bind: bind, port: port, mgr: mgr, user: user, pass: pass,
		stop: make(chan struct{})}
}

func (b *Balancer) State() BalancerState {
	return BalancerState{Port: b.port, Bind: b.bind, Running: b.alive, Healthy: b.healthy}
}

func (b *Balancer) Start() {
	go b.serve()
}

func (b *Balancer) Stop() {
	select {
	case <-b.stop:
		return
	default:
		close(b.stop)
	}
	if b.ln != nil {
		_ = b.ln.Close()
	}
	b.mu.Lock()
	b.alive = false
	b.mu.Unlock()
}

func (b *Balancer) serve() {
	ln, err := net.Listen("tcp", b.bind+":"+strconv.Itoa(b.port))
	if err != nil {
		return
	}
	b.ln = ln
	b.mu.Lock()
	b.alive = true
	b.mu.Unlock()
	for {
		conn, err := ln.Accept()
		if err != nil {
			select {
			case <-b.stop:
				return
			default:
			}
			continue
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
	names := []string{}
	for n, i := range m.instances {
		if i.Mode == "run" && (i.Status == "online" || i.Status == "unhealthy") && !exclude[n] {
			healthy = append(healthy, i)
			names = append(names, n)
		}
	}
	if len(healthy) == 0 {
		return nil
	}
	b.healthy = names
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
