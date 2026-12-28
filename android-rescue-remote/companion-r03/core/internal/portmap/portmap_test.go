package portmap

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakePMP answers PCP (if pcp) or only NAT-PMP, like a home router.
type fakePMP struct {
	conn    *net.UDPConn
	pcp     bool
	mu      sync.Mutex
	maps    map[string]uint32 // "proto/port" -> lifetime
	deletes int
}

func startPMP(t *testing.T, pcp bool) *fakePMP {
	c, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	f := &fakePMP{conn: c, pcp: pcp, maps: map[string]uint32{}}
	t.Cleanup(func() { c.Close() })
	go f.serve()
	return f
}

func (f *fakePMP) port() uint16 { return uint16(f.conn.LocalAddr().(*net.UDPAddr).Port) }

func (f *fakePMP) deleted() int { f.mu.Lock(); defer f.mu.Unlock(); return f.deletes }

func (f *fakePMP) serve() {
	buf := make([]byte, 1100)
	ext := [4]byte{203, 0, 113, 77}
	for {
		n, from, err := f.conn.ReadFromUDP(buf)
		if err != nil {
			return
		}
		b := buf[:n]
		switch {
		case b[0] == 2 && f.pcp && n >= 60 && b[1] == 1:
			life := binary.BigEndian.Uint32(b[4:8])
			port := binary.BigEndian.Uint16(b[40:42])
			proto := "UDP"
			if b[36] == 6 {
				proto = "TCP"
			}
			f.mu.Lock()
			if life == 0 {
				f.deletes++
				delete(f.maps, fmt.Sprintf("%s/%d", proto, port))
			} else {
				f.maps[fmt.Sprintf("%s/%d", proto, port)] = life
			}
			f.mu.Unlock()
			r := make([]byte, 60)
			copy(r, b[:60])
			r[1] = 0x81
			r[3] = 0
			binary.BigEndian.PutUint32(r[4:8], life)
			binary.BigEndian.PutUint16(r[42:44], port)
			copy(r[44:56], []byte{0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0xff, 0xff})
			copy(r[56:60], ext[:])
			f.conn.WriteToUDP(r, from)
		case b[0] == 2:
			f.conn.WriteToUDP([]byte{0, 0x80, 0, 1, 0, 0, 0, 0}, from) // unsupported version
		case b[0] == 0 && b[1] == 0:
			r := []byte{0, 128, 0, 0, 0, 0, 0, 1, ext[0], ext[1], ext[2], ext[3]}
			f.conn.WriteToUDP(r, from)
		case b[0] == 0 && (b[1] == 1 || b[1] == 2) && n >= 12:
			port := binary.BigEndian.Uint16(b[4:6])
			life := binary.BigEndian.Uint32(b[8:12])
			f.mu.Lock()
			if life == 0 {
				f.deletes++
			}
			f.maps[fmt.Sprintf("%d/%d", b[1], port)] = life
			f.mu.Unlock()
			r := make([]byte, 16)
			r[1] = 128 + b[1]
			binary.BigEndian.PutUint16(r[8:10], port)
			binary.BigEndian.PutUint16(r[10:12], port+1000)
			binary.BigEndian.PutUint32(r[12:16], life)
			f.conn.WriteToUDP(r, from)
		}
	}
}

func TestPCP(t *testing.T) {
	f := startPMP(t, true)
	c := &Client{Gateway: netip.MustParseAddr("127.0.0.1"), PMPPort: f.port(), SSDP: "127.0.0.1:9"}
	m, err := c.Map(context.Background(), UDP, netip.MustParseAddrPort("192.168.1.20:40000"))
	if err != nil || m.Method != "pcp" || m.External != netip.MustParseAddrPort("203.0.113.77:40000") {
		t.Fatal(m, err)
	}
	if !Usable(m.External.Addr()) {
		t.Fatal("public address judged unusable")
	}
	if err := c.Close(); err != nil || f.deleted() != 1 {
		t.Fatal("mapping not removed", err, f.deleted())
	}
}

func TestNATPMPFallback(t *testing.T) {
	f := startPMP(t, false)
	c := &Client{Gateway: netip.MustParseAddr("127.0.0.1"), PMPPort: f.port(), SSDP: "127.0.0.1:9"}
	m, err := c.Map(context.Background(), TCP, netip.MustParseAddrPort("192.168.1.20:40001"))
	if err != nil || m.Method != "nat-pmp" || m.External != netip.MustParseAddrPort("203.0.113.77:41001") {
		t.Fatal(m, err)
	}
	c.Close()
	if f.deleted() != 1 {
		t.Fatal("not removed")
	}
}

func TestNoRouterBacksOff(t *testing.T) {
	c := &Client{Gateway: netip.MustParseAddr("127.0.0.1"), PMPPort: 9, SSDP: "127.0.0.1:9"}
	start := time.Now()
	if _, err := c.Map(context.Background(), UDP, netip.MustParseAddrPort("192.168.1.20:4")); err == nil {
		t.Fatal("expected failure")
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("probe without a router took %s", d)
	}
	start = time.Now()
	if _, err := c.Map(context.Background(), UDP, netip.MustParseAddrPort("192.168.1.20:4")); err != ErrNoGateway {
		t.Fatal(err)
	}
	if time.Since(start) > 50*time.Millisecond {
		t.Fatal("did not back off")
	}
}

func TestUsable(t *testing.T) {
	for s, want := range map[string]bool{"203.0.113.7": true, "8.8.8.8": true, "100.64.3.4": false, "100.127.0.1": false,
		"10.0.0.1": false, "192.168.1.1": false, "2001:db8::1": true, "fd00::1": false, "fe80::1": false} {
		if Usable(netip.MustParseAddr(s)) != want {
			t.Error(s)
		}
	}
}

func TestGatewayParsers(t *testing.T) {
	g, err := parseRouteGet("   route to: default\ndestination: default\n       mask: default\n    gateway: 192.168.1.1\n  interface: en0\n")
	if err != nil || g != netip.MustParseAddr("192.168.1.1") {
		t.Fatal(g, err)
	}
	g, err = parseProcRoute(strings.NewReader("Iface\tDestination\tGateway\nwlan0\t00000000\t0101A8C0\t0003\n"))
	if err != nil || g != netip.MustParseAddr("192.168.1.1") {
		t.Fatal(g, err)
	}
}

// TestUPnP runs SSDP discovery, description, GetExternalIPAddress,
// AddPortMapping (with a 718 conflict) and DeletePortMapping against a
// fake IGD on loopback.
func TestUPnP(t *testing.T) {
	var mu sync.Mutex
	var actions []string
	conflicts := 1
	mux := http.NewServeMux()
	mux.HandleFunc("/desc.xml", func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `<?xml version="1.0"?><root><device><deviceList><device><deviceList><device><serviceList><service>
<serviceType>urn:schemas-upnp-org:service:WANIPConnection:1</serviceType><controlURL>/ctl</controlURL></service></serviceList></device></deviceList></device></deviceList></device></root>`)
	})
	mux.HandleFunc("/ctl", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		a := strings.Trim(strings.Split(r.Header.Get("SOAPAction"), "#")[1], `"`)
		mu.Lock()
		actions = append(actions, a)
		mu.Unlock()
		switch a {
		case "GetExternalIPAddress":
			fmt.Fprint(w, `<s:Envelope><s:Body><u:R><NewExternalIPAddress>198.51.100.9</NewExternalIPAddress></u:R></s:Body></s:Envelope>`)
		case "AddPortMapping":
			if conflicts > 0 {
				conflicts--
				w.WriteHeader(500)
				fmt.Fprint(w, `<s:Envelope><s:Body><s:Fault><detail><UPnPError><errorCode>718</errorCode></UPnPError></detail></s:Fault></s:Body></s:Envelope>`)
				return
			}
			if !strings.Contains(string(b), "<NewInternalClient>127.0.0.1</NewInternalClient>") {
				w.WriteHeader(500)
				return
			}
			fmt.Fprint(w, `<ok/>`)
		case "DeletePortMapping":
			fmt.Fprint(w, `<ok/>`)
		}
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	ssdp, _ := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	defer ssdp.Close()
	go func() {
		buf := make([]byte, 1500)
		for {
			n, from, err := ssdp.ReadFromUDP(buf)
			if err != nil {
				return
			}
			if strings.Contains(string(buf[:n]), "M-SEARCH") {
				ssdp.WriteToUDP([]byte("HTTP/1.1 200 OK\r\nST: urn:schemas-upnp-org:device:InternetGatewayDevice:1\r\nLOCATION: "+srv.URL+"/desc.xml\r\n\r\n"), from)
			}
		}
	}()
	c := &Client{Gateway: netip.MustParseAddr("127.0.0.1"), PMPPort: 9, SSDP: ssdp.LocalAddr().String()}
	m, err := c.Map(context.Background(), UDP, netip.MustParseAddrPort("127.0.0.1:40002"))
	if err != nil || m.Method != "upnp" || m.External.Addr() != netip.MustParseAddr("198.51.100.9") || m.External.Port() == 40002 {
		t.Fatal(m, err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if strings.Join(actions, ",") != "GetExternalIPAddress,AddPortMapping,AddPortMapping,DeletePortMapping" {
		t.Fatal(actions)
	}
}
