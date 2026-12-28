package transport

// Out-of-band ICE signaling. Messages travel over a private channel selected
// by the two people. They contain network addresses and short-lived secrets.
// No remote URLs, file names, or commands are accepted here.
import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net"
	"strings"
	"time"

	"github.com/pion/ice/v4"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/icequic"
	"github.com/suraj-singh12/android-rescue-bridge/android-rescue-remote/companion-r03/core/internal/secure"
)

const requestPrefix = "ARRQ-"
const replyPrefix = "ARRA-"

var errMessage = errors.New("invalid or expired connection message")

type exchange struct {
	ID     string
	Until  int64
	ICE    icequic.Offer
	Invite string `json:",omitempty"`
}

func (x exchange) encode(prefix string) string {
	b, _ := json.Marshal(x)
	return prefix + base64.RawURLEncoding.EncodeToString(b)
}

func decodeExchange(s, prefix string, loop bool) (exchange, error) {
	var x exchange
	if len(s) > 16384 || !strings.HasPrefix(s, prefix) {
		return x, errMessage
	}
	b, err := base64.RawURLEncoding.DecodeString(s[len(prefix):])
	if err != nil || json.Unmarshal(b, &x) != nil {
		return x, errMessage
	}
	remaining := time.Until(time.Unix(x.Until, 0))
	if remaining <= 0 || remaining > 6*time.Minute || len(x.ID) != 16 || len(x.ICE.SPKI) != 64 || len(x.ICE.Candidates) == 0 || len(x.ICE.Candidates) > 32 {
		return x, errMessage
	}
	for _, v := range x.ICE.Candidates {
		c, err := ice.UnmarshalCandidate(v)
		if err != nil {
			return x, errMessage
		}
		ip := net.ParseIP(c.Address())
		if ip == nil || (!ip.IsGlobalUnicast() && !(loop && ip.IsLoopback())) || c.Port() < 1024 || c.Port() > 65535 || !c.NetworkType().IsUDP() {
			return x, errMessage
		}
	}
	return x, nil
}

// RequestDirect holds the gathered sockets while the owner sends a reply.
func RequestDirect(ctx context.Context, cfg DirectConfig, id *secure.Identity, exchangeText func(string) (string, error)) (net.Conn, secure.Invite, error) {
	var inv secure.Invite
	cfg.defaults()
	peer, err := cfg.peer(id)
	if err != nil {
		return nil, inv, err
	}
	ok := false
	defer func() {
		if !ok {
			peer.Close()
		}
	}()
	off, err := peer.LocalOffer(ctx)
	if err != nil {
		return nil, inv, err
	}
	x := exchange{ID: newID(), Until: time.Now().Add(5 * time.Minute).Unix(), ICE: off}
	reply, err := exchangeText(x.encode(requestPrefix))
	if err != nil {
		return nil, inv, err
	}
	ans, err := decodeExchange(reply, replyPrefix, cfg.IncludeLoopback)
	if err != nil || ans.ID != x.ID || ans.Until != x.Until {
		return nil, inv, errMessage
	}
	inv, err = secure.ParseInvite(ans.Invite)
	if err != nil || inv.Relay != "" || ans.ICE.SPKI != inv.PhoneFP.String() {
		return nil, inv, errMessage
	}
	dial, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	sess, err := peer.Dial(dial, ans.ICE)
	if err != nil {
		return nil, inv, ErrICEFailed
	}
	c, _, err := wrap(sess)
	ok = err == nil
	return c, inv, err
}

// ReplyDirect only supplies a pinned transport. The owner still compares
// the code and decides inside the normal, ephemeral phone agent.
func ReplyDirect(ctx context.Context, cfg DirectConfig, id *secure.Identity, inv secure.Invite, request string, reply func(string)) (net.Conn, error) {
	x, err := decodeExchange(request, requestPrefix, cfg.IncludeLoopback)
	if err != nil || x.Invite != "" || inv.Relay != "" {
		return nil, errMessage
	}
	cfg.defaults()
	cfg.manual = true
	p, err := cfg.peer(id)
	if err != nil {
		return nil, err
	}
	ok := false
	defer func() {
		if !ok {
			p.Close()
		}
	}()
	wait, cancel := context.WithDeadline(ctx, time.Unix(x.Until, 0))
	defer cancel()
	off, err := p.LocalOffer(wait)
	if err != nil {
		return nil, err
	}
	reply(exchange{ID: x.ID, Until: x.Until, ICE: off, Invite: inv.Encode()}.encode(replyPrefix))
	sess, err := p.Accept(wait, x.ICE)
	if err != nil {
		return nil, ErrICEFailed
	}
	c, _, err := wrap(sess)
	ok = err == nil
	return c, err
}
