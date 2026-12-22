package njallatest

import (
	"encoding/binary"
	"io"
	"net"
	"strconv"
	"sync"
	"testing"
)

// SOCKS5 is a minimal SOCKS5 proxy (no authentication, CONNECT only) that
// sends connections for the host names in its routes to fixed addresses, the
// way Tor reaches an onion service, and refuses everything else. It records
// each target it was asked for, so a test can show a name was handed to the
// proxy rather than looked up locally.
type SOCKS5 struct {
	Addr string // host:port to use in a socks5h:// proxy URL

	routes map[string]string
	mu     sync.Mutex
	asked  []string
}

// NewSOCKS5 starts a proxy that connects "name:port" targets to the address
// routes gives for them. It is closed when the test ends.
func NewSOCKS5(t testing.TB, routes map[string]string) *SOCKS5 {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &SOCKS5{Addr: l.Addr().String(), routes: routes}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go s.serve(c)
		}
	}()
	return s
}

// Asked returns the targets the proxy was asked to connect to, in order. A
// target given as a name is "name:port"; one given as an address is
// "ip:port".
func (s *SOCKS5) Asked() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.asked...)
}

func (s *SOCKS5) serve(c net.Conn) {
	defer c.Close()
	buf := make([]byte, 262)
	// Greeting: version, number of methods, methods. Answer "no auth".
	if _, err := io.ReadFull(c, buf[:2]); err != nil || buf[0] != 5 {
		return
	}
	if _, err := io.ReadFull(c, buf[:buf[1]]); err != nil {
		return
	}
	if _, err := c.Write([]byte{5, 0}); err != nil {
		return
	}
	// Request: version, command, reserved, address type, address, port.
	if _, err := io.ReadFull(c, buf[:4]); err != nil || buf[1] != 1 {
		return
	}
	var host string
	switch buf[3] {
	case 1: // IPv4
		if _, err := io.ReadFull(c, buf[:4]); err != nil {
			return
		}
		host = net.IP(buf[:4]).String()
	case 3: // name
		if _, err := io.ReadFull(c, buf[:1]); err != nil {
			return
		}
		n := int(buf[0])
		if _, err := io.ReadFull(c, buf[:n]); err != nil {
			return
		}
		host = string(buf[:n])
	case 4: // IPv6
		if _, err := io.ReadFull(c, buf[:16]); err != nil {
			return
		}
		host = net.IP(buf[:16]).String()
	default:
		return
	}
	if _, err := io.ReadFull(c, buf[:2]); err != nil {
		return
	}
	target := net.JoinHostPort(host, strconv.Itoa(int(binary.BigEndian.Uint16(buf[:2]))))
	s.mu.Lock()
	s.asked = append(s.asked, target)
	s.mu.Unlock()

	addr, ok := s.routes[target]
	var up net.Conn
	var err error
	if ok {
		up, err = net.Dial("tcp", addr)
	}
	if !ok || err != nil {
		c.Write([]byte{5, 4, 0, 1, 0, 0, 0, 0, 0, 0}) // host unreachable
		return
	}
	defer up.Close()
	if _, err := c.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0}); err != nil {
		return
	}
	go io.Copy(up, c)
	io.Copy(c, up)
}
