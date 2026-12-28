package portmap

import (
	"bufio"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// UPnP IGD over SSDP, as specified by the UPnP Forum (IGD:1 and IGD:2).

const ssdpAddr = "239.255.255.250:1900"

type igd struct {
	control string // absolute control URL
	service string // full service type
	local   netip.Addr
}

var serviceTypes = []string{
	"urn:schemas-upnp-org:service:WANIPConnection:2",
	"urn:schemas-upnp-org:service:WANIPConnection:1",
	"urn:schemas-upnp-org:service:WANPPPConnection:1",
}

func (c *Client) discoverIGD(ctx context.Context) (*igd, error) {
	c.mu.Lock()
	cached := c.igdCache
	c.mu.Unlock()
	if cached != nil {
		return cached, nil
	}
	target := c.SSDP
	if target == "" {
		target = ssdpAddr
	}
	dst, err := net.ResolveUDPAddr("udp4", target)
	if err != nil {
		return nil, err
	}
	conn, err := net.ListenUDP("udp4", nil)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	for _, st := range []string{"urn:schemas-upnp-org:device:InternetGatewayDevice:2", "urn:schemas-upnp-org:device:InternetGatewayDevice:1"} {
		msg := "M-SEARCH * HTTP/1.1\r\nHOST: 239.255.255.250:1900\r\nMAN: \"ssdp:discover\"\r\nMX: 2\r\nST: " + st + "\r\n\r\n"
		if _, err := conn.WriteToUDP([]byte(msg), dst); err != nil {
			return nil, err
		}
	}
	deadline := time.Now().Add(2500 * time.Millisecond)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = conn.SetReadDeadline(deadline)
	buf := make([]byte, 2048)
	for {
		n, from, err := conn.ReadFromUDP(buf)
		if err != nil {
			return nil, errors.New("no UPnP gateway answered")
		}
		resp, err := http.ReadResponse(bufio.NewReader(bytes.NewReader(buf[:n])), nil)
		if err != nil {
			continue
		}
		loc := resp.Header.Get("Location")
		u, err := url.Parse(loc)
		// The description must come from the device that answered, on a
		// private address, to avoid being redirected elsewhere.
		if err != nil || u.Scheme != "http" || u.Hostname() != from.IP.String() {
			continue
		}
		if ip, err := netip.ParseAddr(u.Hostname()); err != nil || !(ip.IsPrivate() || ip.IsLoopback()) {
			continue
		}
		g, err := fetchIGD(ctx, loc)
		if err != nil {
			continue
		}
		gw, _ := netip.ParseAddr(from.IP.String())
		if g.local, err = LocalIPFor(gw); err != nil {
			continue
		}
		c.mu.Lock()
		c.igdCache = g
		c.mu.Unlock()
		return g, nil
	}
}

type desc struct {
	URLBase string   `xml:"URLBase"`
	Device  xmlDevic `xml:"device"`
}

type xmlDevic struct {
	Services []struct {
		Type    string `xml:"serviceType"`
		Control string `xml:"controlURL"`
	} `xml:"serviceList>service"`
	Devices []xmlDevic `xml:"deviceList>device"`
}

func (d xmlDevic) find(types []string) (string, string) {
	for _, t := range types {
		for _, s := range d.Services {
			if s.Type == t {
				return s.Type, s.Control
			}
		}
	}
	for _, sub := range d.Devices {
		if a, b := sub.find(types); a != "" {
			return a, b
		}
	}
	return "", ""
}

func fetchIGD(ctx context.Context, loc string) (*igd, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, loc, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	var d desc
	if err := xml.NewDecoder(io.LimitReader(resp.Body, 256<<10)).Decode(&d); err != nil {
		return nil, err
	}
	st, ctl := d.Device.find(serviceTypes)
	if st == "" {
		return nil, errors.New("no WAN connection service")
	}
	base, _ := url.Parse(loc)
	if d.URLBase != "" {
		if b, err := url.Parse(d.URLBase); err == nil && b.Host == base.Host {
			base = b
		}
	}
	cu, err := base.Parse(ctl)
	if err != nil || cu.Host != base.Host {
		return nil, errors.New("control URL on another host")
	}
	return &igd{control: cu.String(), service: st}, nil
}

func (g *igd) soap(ctx context.Context, action string, args [][2]string) (string, error) {
	var body strings.Builder
	body.WriteString(`<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" s:encodingStyle="http://schemas.xmlsoap.org/soap/encoding/"><s:Body>`)
	fmt.Fprintf(&body, `<u:%s xmlns:u="%s">`, action, g.service)
	for _, a := range args {
		body.WriteString("<" + a[0] + ">")
		_ = xml.EscapeText(&body, []byte(a[1]))
		body.WriteString("</" + a[0] + ">")
	}
	fmt.Fprintf(&body, `</u:%s></s:Body></s:Envelope>`, action)
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, g.control, strings.NewReader(body.String()))
	req.Header.Set("Content-Type", `text/xml; charset="utf-8"`)
	req.Header.Set("SOAPAction", `"`+g.service+"#"+action+`"`)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode != 200 {
		code := between(string(b), "<errorCode>", "</errorCode>")
		return "", fmt.Errorf("UPnP %s error %s", action, code)
	}
	return string(b), nil
}

func between(s, a, b string) string {
	i := strings.Index(s, a)
	if i < 0 {
		return ""
	}
	s = s[i+len(a):]
	if j := strings.Index(s, b); j >= 0 {
		return strings.TrimSpace(s[:j])
	}
	return ""
}

func (c *Client) upnpMap(ctx context.Context, proto Proto, internal netip.AddrPort, life time.Duration) (*Mapping, error) {
	g, err := c.discoverIGD(ctx)
	if err != nil {
		return nil, err
	}
	out, err := g.soap(ctx, "GetExternalIPAddress", nil)
	if err != nil {
		return nil, err
	}
	ext, err := netip.ParseAddr(between(out, "<NewExternalIPAddress>", "</NewExternalIPAddress>"))
	if err != nil {
		return nil, errors.New("router reported no external address")
	}
	desc := c.Description
	if desc == "" {
		desc = "Android Rescue recovery"
	}
	lease := strconv.Itoa(int(life / time.Second))
	port := internal.Port()
	for attempt := 0; attempt < 4; attempt++ {
		_, err = g.soap(ctx, "AddPortMapping", [][2]string{
			{"NewRemoteHost", ""}, {"NewExternalPort", strconv.Itoa(int(port))}, {"NewProtocol", string(proto)},
			{"NewInternalPort", strconv.Itoa(int(internal.Port()))}, {"NewInternalClient", g.local.String()},
			{"NewEnabled", "1"}, {"NewPortMappingDescription", desc}, {"NewLeaseDuration", lease},
		})
		switch {
		case err == nil:
			return &Mapping{Proto: proto, Internal: internal, External: netip.AddrPortFrom(ext, port), Lifetime: life, upnp: g}, nil
		case strings.Contains(err.Error(), "error 725"):
			lease = "0" // only permanent leases: removed explicitly at the end
		case strings.Contains(err.Error(), "error 718"):
			port = 20000 + port%20000 + uint16(attempt*977) // conflict: try another external port
		default:
			return nil, err
		}
	}
	return nil, err
}

func (g *igd) delete(ctx context.Context, proto Proto, ext uint16) error {
	_, err := g.soap(ctx, "DeletePortMapping", [][2]string{{"NewRemoteHost", ""}, {"NewExternalPort", strconv.Itoa(int(ext))}, {"NewProtocol", string(proto)}})
	return err
}
