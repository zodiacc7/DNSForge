package main

// Fake tunnel engine for tests: reads LISTEN_PORT from -config, speaks SOCKS5
// (no auth), and answers any HTTP request with 204 after CONNECT.
import (
	"bufio"
	"fmt"
	"io"
	"net"
	"os"
	"regexp"
	"strconv"
)

func main() {
	cfgPath := ""
	for i := 1; i < len(os.Args)-1; i++ {
		if os.Args[i] == "-config" {
			cfgPath = os.Args[i+1]
		}
	}
	b, err := os.ReadFile(cfgPath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	m := regexp.MustCompile(`LISTEN_PORT\s*=\s*(\d+)`).FindSubmatch(b)
	if m == nil {
		fmt.Fprintln(os.Stderr, "no LISTEN_PORT")
		os.Exit(2)
	}
	port, _ := strconv.Atoi(string(m[1]))
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(3)
	}
	for {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		go serve(c)
	}
}

func serve(c net.Conn) {
	defer c.Close()
	r := bufio.NewReader(c)
	hdr := make([]byte, 2)
	if _, err := io.ReadFull(r, hdr); err != nil {
		return
	}
	io.CopyN(io.Discard, r, int64(hdr[1]))
	c.Write([]byte{5, 0})
	req := make([]byte, 4)
	if _, err := io.ReadFull(r, req); err != nil {
		return
	}
	switch req[3] {
	case 1:
		io.CopyN(io.Discard, r, 4+2)
	case 3:
		l, _ := r.ReadByte()
		io.CopyN(io.Discard, r, int64(l)+2)
	case 4:
		io.CopyN(io.Discard, r, 16+2)
	}
	c.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
	// read the HTTP request head, then answer 204
	for {
		line, err := r.ReadString('\n')
		if err != nil || line == "\r\n" {
			break
		}
	}
	c.Write([]byte("HTTP/1.1 204 No Content\r\nConnection: close\r\n\r\n"))
}
