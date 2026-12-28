package portmap

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"net/netip"
	"time"
)

const pmpPort = 5351

func protoNum(p Proto) byte {
	if p == TCP {
		return 6
	}
	return 17
}

// ---- PCP, RFC 6887 MAP opcode ----------------------------------------------

const (
	pcpVersion = 2
	pcpMAP     = 1
)

var errPCPUnsupported = errors.New("router does not speak PCP")

func pcpMap(ctx context.Context, gw netip.AddrPort, proto Proto, internal netip.AddrPort, life time.Duration, tries int) (*Mapping, error) {
	var nonce [12]byte
	if _, err := rand.Read(nonce[:]); err != nil {
		return nil, err
	}
	m, err := pcpRequestN(ctx, gw, proto, internal, life, nonce, tries)
	if err != nil {
		return nil, err
	}
	m.nonce = nonce
	return m, nil
}

// pcpRequest sends MAP with the given lifetime (0 deletes, RFC 6887 15).
func pcpRequest(ctx context.Context, gw netip.AddrPort, proto Proto, internal netip.AddrPort, life time.Duration, nonce [12]byte) (*Mapping, error) {
	return pcpRequestN(ctx, gw, proto, internal, life, nonce, 4)
}

func pcpRequestN(ctx context.Context, gw netip.AddrPort, proto Proto, internal netip.AddrPort, life time.Duration, nonce [12]byte, tries int) (*Mapping, error) {
	req := make([]byte, 60)
	req[0], req[1] = pcpVersion, pcpMAP
	binary.BigEndian.PutUint32(req[4:8], uint32(life/time.Second))
	client := netip.AddrFrom16(internal.Addr().As16())
	if internal.Addr().Is4() {
		client = netip.AddrFrom16(netip.AddrFrom4(internal.Addr().As4()).As16()) // ::ffff:a.b.c.d
	}
	c16 := client.As16()
	copy(req[8:24], c16[:])
	copy(req[24:36], nonce[:])
	req[36] = protoNum(proto)
	binary.BigEndian.PutUint16(req[40:42], internal.Port())
	binary.BigEndian.PutUint16(req[42:44], internal.Port()) // suggest the same external port
	// Suggested external address all zeros (::) or ::ffff:0.0.0.0.
	req[54], req[55] = 0xff, 0xff
	resp, err := exchangeN(ctx, gw, req, func(b []byte) bool {
		if len(b) >= 4 && b[0] == 0 {
			return true // NAT-PMP server: "unsupported version"
		}
		return len(b) >= 60 && b[0] == pcpVersion && b[1] == 0x80|pcpMAP && string(b[24:36]) == string(nonce[:])
	}, tries)
	if err != nil {
		return nil, err
	}
	if resp[0] == 0 {
		return nil, errPCPUnsupported
	}
	if code := resp[3]; code != 0 {
		return nil, fmt.Errorf("PCP result code %d", code)
	}
	lifetime := time.Duration(binary.BigEndian.Uint32(resp[4:8])) * time.Second
	ext := netip.AddrFrom16([16]byte(resp[44:60])).Unmap()
	port := binary.BigEndian.Uint16(resp[42:44])
	return &Mapping{Proto: proto, Internal: internal, External: netip.AddrPortFrom(ext, port), Lifetime: lifetime}, nil
}

// ---- NAT-PMP, RFC 6886 ------------------------------------------------------

func natpmpExternal(ctx context.Context, gw netip.AddrPort) (netip.Addr, error) {
	resp, err := exchange(ctx, gw, []byte{0, 0}, func(b []byte) bool {
		return len(b) >= 12 && b[0] == 0 && b[1] == 128
	})
	if err != nil {
		return netip.Addr{}, err
	}
	if code := binary.BigEndian.Uint16(resp[2:4]); code != 0 {
		return netip.Addr{}, fmt.Errorf("NAT-PMP result code %d", code)
	}
	return netip.AddrFrom4([4]byte(resp[8:12])), nil
}

func natpmpRequest(ctx context.Context, gw netip.AddrPort, proto Proto, internal netip.AddrPort, life time.Duration) (*Mapping, error) {
	op := byte(1)
	if proto == TCP {
		op = 2
	}
	req := make([]byte, 12)
	req[1] = op
	binary.BigEndian.PutUint16(req[4:6], internal.Port())
	if life > 0 {
		binary.BigEndian.PutUint16(req[6:8], internal.Port())
	}
	binary.BigEndian.PutUint32(req[8:12], uint32(life/time.Second))
	resp, err := exchange(ctx, gw, req, func(b []byte) bool {
		return len(b) >= 16 && b[0] == 0 && b[1] == 128+op && binary.BigEndian.Uint16(b[8:10]) == internal.Port()
	})
	if err != nil {
		return nil, err
	}
	if code := binary.BigEndian.Uint16(resp[2:4]); code != 0 {
		return nil, fmt.Errorf("NAT-PMP result code %d", code)
	}
	return &Mapping{Proto: proto, Internal: internal,
		External: netip.AddrPortFrom(netip.Addr{}, binary.BigEndian.Uint16(resp[10:12])),
		Lifetime: time.Duration(binary.BigEndian.Uint32(resp[12:16])) * time.Second}, nil
}

func natpmpMap(ctx context.Context, gw netip.AddrPort, proto Proto, internal netip.AddrPort, life time.Duration) (*Mapping, error) {
	ext, err := natpmpExternal(ctx, gw)
	if err != nil {
		return nil, err
	}
	m, err := natpmpRequest(ctx, gw, proto, internal, life)
	if err != nil {
		return nil, err
	}
	m.External = netip.AddrPortFrom(ext, m.External.Port())
	return m, nil
}
