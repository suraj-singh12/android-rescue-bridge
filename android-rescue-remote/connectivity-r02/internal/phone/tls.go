package phone

import (
	"crypto/tls"
	"net"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/connectivity-r02/internal/secure"
)

type tlsState = tls.ConnectionState

func tlsServer(c net.Conn, a *Agent) *tls.Conn {
	return tls.Server(c, secure.ServerConfig(a.id, a.acceptClient))
}

func secureSAS(cs tls.ConnectionState) (string, error) { return secure.SAS(cs) }
