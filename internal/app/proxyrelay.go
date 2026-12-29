package app

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Per-window upstream proxy: the game process cannot speak an
// authenticated proxy, so each slot gets an anonymous loopback relay
// (127.0.0.1:<port>, passed to the game as DS_SOCKS) that accepts plain
// SOCKS5 or HTTP CONNECT from the game and forwards through the real
// upstream proxy — which may require user:pass auth.
//
// Slot config format: "host:port" or "host:port:user:pass".

type proxyUpstream struct {
	addr string
	user string
	pass string
}

type slotRelay struct {
	ln   net.Listener
	up   proxyUpstream
	slot string
}

var relays = struct {
	sync.Mutex
	m map[string]*slotRelay
}{m: map[string]*slotRelay{}}

// parseProxySpec reads "host:port" or "host:port:user:pass" (the pass
// may itself contain colons — it is the remainder after the third ':').
func parseProxySpec(s string) (proxyUpstream, error) {
	var u proxyUpstream
	parts := strings.SplitN(strings.TrimSpace(s), ":", 4)
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return u, fmt.Errorf("proxy format host:port[:user:pass]")
	}
	u.addr = net.JoinHostPort(parts[0], parts[1])
	if len(parts) > 2 {
		u.user = parts[2]
		u.pass = parts[3]
	}
	return u, nil
}

// ensureRelay starts (or reuses) this slot's loopback relay and returns
// its port. A changed upstream restarts the relay.
func ensureRelay(slot, spec string) (int, error) {
	up, err := parseProxySpec(spec)
	if err != nil {
		return 0, err
	}
	relays.Lock()
	defer relays.Unlock()
	if r := relays.m[slot]; r != nil && r.up == up {
		return r.ln.Addr().(*net.TCPAddr).Port, nil
	}
	stopRelayLocked(slot)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	r := &slotRelay{ln: ln, up: up, slot: slot}
	relays.m[slot] = r
	go r.accept()
	return ln.Addr().(*net.TCPAddr).Port, nil
}

func stopRelayLocked(slot string) {
	if r := relays.m[slot]; r != nil {
		r.ln.Close()
		delete(relays.m, slot)
	}
}

func (r *slotRelay) accept() {
	for {
		c, err := r.ln.Accept()
		if err != nil {
			return
		}
		go r.serve(c)
	}
}

// serve speaks SOCKS5 or HTTP CONNECT on the game side (no auth — only
// loopback can reach it), then dials the target through the upstream.
func (r *slotRelay) serve(c net.Conn) {
	defer c.Close()
	br := bufio.NewReader(c)
	b, err := br.Peek(1)
	if err != nil {
		return
	}
	var target string
	replyOK := func() {}
	replyFail := func() {}
	if b[0] == 0x05 {
		t, terr := socks5Ingress(c, br)
		if terr != nil {
			return
		}
		target = t
		replyOK = func() { socks5Reply(c, 0x00) }
		replyFail = func() { socks5Reply(c, 0x05) }
	} else {
		t, terr := httpConnectIngress(br)
		if terr != nil {
			return
		}
		target = t
		replyOK = func() { io.WriteString(c, "HTTP/1.1 200 Connection established\r\n\r\n") }
		replyFail = func() { io.WriteString(c, "HTTP/1.1 502 Bad Gateway\r\n\r\n") }
	}
	up, err := upstreamDial(r.up, target)
	if err != nil {
		logEvent("%s    proxy fail %s via %s: %s", r.slot, target, r.up.addr, err)
		replyFail()
		return
	}
	defer up.Close()
	replyOK()
	logEvent("%s    proxy %s -> %s", r.slot, target, r.up.addr)
	// Whichever direction ends first must close the other side — a dead
	// game conn with a keepalived upstream would otherwise leak the
	// goroutine + socket forever (this froze the app after long uptime).
	go func() {
		io.Copy(up, br)
		up.Close()
	}()
	n, _ := io.Copy(c, up)
	logEvent("%s    proxy closed %s (%d bytes)", r.slot, target, n)
}

// ---------- game side: anonymous SOCKS5 ----------

func socks5Ingress(c net.Conn, br *bufio.Reader) (string, error) {
	h := make([]byte, 2)
	if _, err := io.ReadFull(br, h); err != nil || h[0] != 0x05 {
		return "", fmt.Errorf("bad socks5 greeting")
	}
	methods := make([]byte, int(h[1]))
	if _, err := io.ReadFull(br, methods); err != nil {
		return "", err
	}
	if _, err := c.Write([]byte{0x05, 0x00}); err != nil { // no auth required
		return "", err
	}
	// request: ver cmd rsv atyp addr port
	h4 := make([]byte, 4)
	if _, err := io.ReadFull(br, h4); err != nil || h4[1] != 0x01 {
		return "", fmt.Errorf("only CONNECT supported")
	}
	host, err := readAddr(br, h4[3])
	if err != nil {
		return "", err
	}
	var p [2]byte
	if _, err := io.ReadFull(br, p[:]); err != nil {
		return "", err
	}
	return net.JoinHostPort(host, strconv.Itoa(int(binary.BigEndian.Uint16(p[:])))), nil
}

func socks5Reply(c net.Conn, rep byte) {
	c.Write([]byte{0x05, rep, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
}

// ---------- game side: HTTP CONNECT ----------

func httpConnectIngress(br *bufio.Reader) (string, error) {
	line, err := br.ReadString('\n')
	if err != nil {
		return "", err
	}
	f := strings.Fields(line)
	if len(f) < 2 || !strings.EqualFold(f[0], "CONNECT") {
		return "", fmt.Errorf("not a CONNECT request")
	}
	for { // drain headers
		l, err := br.ReadString('\n')
		if err != nil || l == "\r\n" || l == "\n" {
			return f[1], err
		}
	}
}

// ---------- shared addr reader ----------

func readAddr(br io.Reader, atyp byte) (string, error) {
	switch atyp {
	case 0x01: // IPv4
		b := make([]byte, 4)
		if _, err := io.ReadFull(br, b); err != nil {
			return "", err
		}
		return net.IP(b).String(), nil
	case 0x03: // domain
		var lb [1]byte
		if _, err := io.ReadFull(br, lb[:]); err != nil {
			return "", err
		}
		b := make([]byte, int(lb[0]))
		if _, err := io.ReadFull(br, b); err != nil {
			return "", err
		}
		return string(b), nil
	case 0x04: // IPv6
		b := make([]byte, 16)
		if _, err := io.ReadFull(br, b); err != nil {
			return "", err
		}
		return net.IP(b).String(), nil
	}
	return "", fmt.Errorf("unknown atyp %d", atyp)
}

// ---------- upstream side: SOCKS5 with optional auth ----------

func upstreamDial(up proxyUpstream, target string) (net.Conn, error) {
	c, err := net.DialTimeout("tcp", up.addr, 10*time.Second)
	if err != nil {
		return nil, err
	}
	// keep the upstream link alive through NAT/proxy idle timeouts —
	// game sockets stay open for the whole session and silent drops
	// look like kicks to the player.
	if tc, ok := c.(*net.TCPConn); ok {
		tc.SetKeepAlive(true)
		tc.SetKeepAlivePeriod(30 * time.Second)
	}
	fail := func(e error) (net.Conn, error) {
		c.Close()
		return nil, e
	}
	// greeting: offer no-auth and user/pass
	if _, err := c.Write([]byte{0x05, 0x02, 0x00, 0x02}); err != nil {
		return fail(err)
	}
	sel := make([]byte, 2)
	if _, err := io.ReadFull(c, sel); err != nil || sel[0] != 0x05 {
		return fail(fmt.Errorf("bad upstream greeting"))
	}
	if sel[1] == 0x02 {
		if up.user == "" {
			return fail(fmt.Errorf("upstream requires auth"))
		}
		msg := append([]byte{0x01, byte(len(up.user))}, up.user...)
		msg = append(msg, byte(len(up.pass)))
		msg = append(msg, up.pass...)
		if _, err := c.Write(msg); err != nil {
			return fail(err)
		}
		st := make([]byte, 2)
		if _, err := io.ReadFull(c, st); err != nil || st[1] != 0x00 {
			return fail(fmt.Errorf("upstream auth rejected"))
		}
	} else if sel[1] != 0x00 {
		return fail(fmt.Errorf("upstream accepts no offered auth"))
	}
	host, port, err := net.SplitHostPort(target)
	if err != nil {
		return fail(err)
	}
	pn, _ := strconv.Atoi(port)
	req := []byte{0x05, 0x01, 0x00}
	if ip := net.ParseIP(host); ip != nil && ip.To4() != nil {
		req = append(req, 0x01)
		req = append(req, ip.To4()...)
	} else {
		req = append(req, 0x03, byte(len(host)))
		req = append(req, host...)
	}
	var pb [2]byte
	binary.BigEndian.PutUint16(pb[:], uint16(pn))
	req = append(req, pb[:]...)
	if _, err := c.Write(req); err != nil {
		return fail(err)
	}
	rep := make([]byte, 4)
	if _, err := io.ReadFull(c, rep); err != nil || rep[1] != 0x00 {
		return fail(fmt.Errorf("upstream connect refused (rep %d)", rep[1]))
	}
	if _, err := readAddr(c, rep[3]); err != nil {
		return fail(err)
	}
	var sk [2]byte
	if _, err := io.ReadFull(c, sk[:]); err != nil {
		return fail(err)
	}
	return c, nil
}

// ---------- check what public IP a slot exits on ----------

// checkPublicIP resolves which public IP a slot's traffic exits on. The
// proxy/bind values come from the settings form (unsaved edits count),
// falling back to the saved config when the form omitted them.
func checkPublicIP(slot, proxy string, bind bool, adapter string) (string, string, error) {
	mu.Lock()
	cfg := slots[slot]
	mu.Unlock()
	if proxy == "" && cfg != nil {
		proxy = cfg.Proxy
	}
	if adapter == "" && cfg != nil {
		bind = cfg.Bind
		adapter = cfg.AdapterGUID
	}
	if proxy != "" {
		up, err := parseProxySpec(proxy)
		if err != nil {
			return "", "", err
		}
		ip, err := fetchIP(upstreamDialer(up))
		return ip, "proxy " + up.addr, err
	}
	if bind && adapter != "" {
		local := backend.AdapterIPv4(adapter)
		if local == "" {
			return "", "", fmt.Errorf("adapter has no IPv4")
		}
		d := func(addr string) (net.Conn, error) {
			return (&net.Dialer{
				LocalAddr: &net.TCPAddr{IP: net.ParseIP(local)},
				Timeout:   8 * time.Second,
			}).Dial("tcp", addr)
		}
		ip, err := fetchIP(d)
		return ip, "bind " + local, err
	}
	ip, err := fetchIP(func(addr string) (net.Conn, error) {
		return net.DialTimeout("tcp", addr, 8*time.Second)
	})
	return ip, "direct", err
}

type dialFunc func(addr string) (net.Conn, error)

func upstreamDialer(up proxyUpstream) dialFunc {
	return func(addr string) (net.Conn, error) { return upstreamDial(up, addr) }
}

func fetchIP(dial dialFunc) (string, error) {
	c, err := dial("api.ipify.org:80")
	if err != nil {
		return "", err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(8 * time.Second))
	io.WriteString(c, "GET / HTTP/1.1\r\nHost: api.ipify.org\r\nConnection: close\r\n\r\n")
	b, err := io.ReadAll(c)
	if err != nil {
		return "", err
	}
	body := string(b)
	if i := strings.Index(body, "\r\n\r\n"); i >= 0 {
		body = body[i+4:]
	}
	return strings.TrimSpace(body), nil
}
