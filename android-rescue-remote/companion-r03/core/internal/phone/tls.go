package phone

import (
	"crypto/tls"
	"net"

	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/secure"
)

func tlsServer(c net.Conn, a *Agent) *tls.Conn {
	return tls.Server(c, secure.ServerConfig(a.id, a.acceptClient))
}
