package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"sync"
	"time"
)

// SOCKS5 (RFC 1928) server: no-auth and CONNECT only. Each CONNECT is opened
// through dial (the Soar tunnel in production) and relayed both ways.

const (
	socksVersion = 0x05
	methodNoAuth = 0x00
	methodNoAcc  = 0xFF
	cmdConnect   = 0x01
	atypIPv4     = 0x01
	atypDomain   = 0x03
	atypIPv6     = 0x04
	repSucceeded = 0x00
	repFailure   = 0x01
	repCmdUnsup  = 0x07
	repAtypUnsup = 0x08
)

type dialFunc func(ctx context.Context, network, addr string) (net.Conn, error)

func serveSOCKS5(ln net.Listener, dial dialFunc, logger *slog.Logger) error {
	for {
		c, err := ln.Accept()
		if err != nil {
			if ne, ok := err.(net.Error); ok && ne.Temporary() {
				time.Sleep(100 * time.Millisecond)
				continue
			}
			return err
		}
		go func() {
			if err := handleSOCKS5(c, dial); err != nil && logger != nil {
				logger.Debug("socks5 session", "remote", c.RemoteAddr().String(), "err", err)
			}
		}()
	}
}

func handleSOCKS5(c net.Conn, dial dialFunc) error {
	defer c.Close()
	if err := c.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		return err
	}

	// greeting: VER NMETHODS METHODS...
	hdr := make([]byte, 2)
	if _, err := io.ReadFull(c, hdr); err != nil {
		return err
	}
	if hdr[0] != socksVersion {
		return fmt.Errorf("bad socks version %d", hdr[0])
	}
	methods := make([]byte, hdr[1])
	if _, err := io.ReadFull(c, methods); err != nil {
		return err
	}
	if !contains(methods, methodNoAuth) {
		_ = writeAll(c, []byte{socksVersion, methodNoAcc})
		return errors.New("client offered no auth method we support")
	}
	if err := writeAll(c, []byte{socksVersion, methodNoAuth}); err != nil {
		return err
	}

	// request: VER CMD RSV ATYP DST.ADDR DST.PORT
	req := make([]byte, 4)
	if _, err := io.ReadFull(c, req); err != nil {
		return err
	}
	if req[0] != socksVersion {
		return fmt.Errorf("bad request version %d", req[0])
	}
	if req[1] != cmdConnect {
		reply(c, repCmdUnsup)
		return fmt.Errorf("unsupported command %d", req[1])
	}

	var host string
	switch req[3] {
	case atypIPv4:
		b := make([]byte, 4)
		if _, err := io.ReadFull(c, b); err != nil {
			return err
		}
		host = net.IP(b).String()
	case atypIPv6:
		b := make([]byte, 16)
		if _, err := io.ReadFull(c, b); err != nil {
			return err
		}
		host = net.IP(b).String()
	case atypDomain:
		l := make([]byte, 1)
		if _, err := io.ReadFull(c, l); err != nil {
			return err
		}
		b := make([]byte, l[0])
		if _, err := io.ReadFull(c, b); err != nil {
			return err
		}
		host = string(b)
	default:
		reply(c, repAtypUnsup)
		return fmt.Errorf("unsupported address type %d", req[3])
	}
	pb := make([]byte, 2)
	if _, err := io.ReadFull(c, pb); err != nil {
		return err
	}
	port := binary.BigEndian.Uint16(pb)
	target := net.JoinHostPort(host, fmt.Sprint(port))

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	upstream, err := dial(ctx, "tcp", target)
	cancel()
	if err != nil {
		reply(c, repFailure)
		return fmt.Errorf("dial %s: %w", target, err)
	}
	defer upstream.Close()

	if err := reply(c, repSucceeded); err != nil {
		return err
	}
	if err := c.SetDeadline(time.Time{}); err != nil {
		return err
	}
	relay(c, upstream)
	return nil
}

// reply sends a SOCKS5 reply with a zero bound address.
func writeAll(c net.Conn, data []byte) error {
	for len(data) > 0 {
		n, err := c.Write(data)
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

func reply(c net.Conn, rep byte) error {
	return writeAll(c, []byte{socksVersion, rep, 0x00, atypIPv4, 0, 0, 0, 0, 0, 0})
}

func relay(a, b net.Conn) {
	var wg sync.WaitGroup
	var touchMu sync.Mutex
	touch := func() {
		touchMu.Lock()
		deadline := time.Now().Add(2 * time.Minute)
		_ = a.SetDeadline(deadline)
		_ = b.SetDeadline(deadline)
		touchMu.Unlock()
	}
	pump := func(dst, src net.Conn) {
		defer wg.Done()
		buf := make([]byte, 32*1024)
		for {
			n, err := src.Read(buf)
			if n > 0 {
				touch()
				if werr := writeAll(dst, buf[:n]); werr != nil {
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
	wg.Add(2)
	go pump(b, a)
	go pump(a, b)
	wg.Wait()
	_ = a.Close()
	_ = b.Close()
}

func contains(values []byte, value byte) bool {
	for _, item := range values {
		if item == value {
			return true
		}
	}
	return false
}
