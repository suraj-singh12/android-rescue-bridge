package portmap

import (
	"bufio"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"net/netip"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// DefaultGateway returns the IPv4 default gateway (macOS: route; Linux:
// /proc/net/route).
func DefaultGateway() (netip.Addr, error) {
	switch runtime.GOOS {
	case "darwin":
		out, err := exec.Command("/sbin/route", "-n", "get", "default").Output()
		if err != nil {
			return netip.Addr{}, err
		}
		return parseRouteGet(string(out))
	case "linux":
		f, err := os.Open("/proc/net/route")
		if err != nil {
			return netip.Addr{}, err
		}
		defer f.Close()
		return parseProcRoute(f)
	}
	return netip.Addr{}, errors.New("gateway discovery unsupported on " + runtime.GOOS)
}

func parseRouteGet(out string) (netip.Addr, error) {
	for _, l := range strings.Split(out, "\n") {
		k, v, ok := strings.Cut(strings.TrimSpace(l), ":")
		if ok && k == "gateway" {
			a, err := netip.ParseAddr(strings.TrimSpace(v))
			if err == nil && a.Is4() {
				return a, nil
			}
		}
	}
	return netip.Addr{}, errors.New("no IPv4 default gateway")
}

func parseProcRoute(r interface{ Read([]byte) (int, error) }) (netip.Addr, error) {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 3 || f[1] != "00000000" {
			continue
		}
		b, err := hex.DecodeString(f[2])
		if err != nil || len(b) != 4 {
			continue
		}
		var ip [4]byte
		binary.LittleEndian.PutUint32(ip[:], binary.BigEndian.Uint32(b))
		return netip.AddrFrom4(ip), nil
	}
	return netip.Addr{}, errors.New("no IPv4 default gateway")
}
