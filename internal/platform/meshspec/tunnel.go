package meshspec

import (
	"crypto/sha256"
	"encoding/json"
	"net/netip"
)

// TunnelRequest identifies a local approval without sending credentials or executable settings.
type TunnelRequest struct {
	Instance string
	Digest   [32]byte
	P2P      bool
}

// Request pins all enrollment fields, including the expiry, to the administrator's copy.
func (g Grant) Request(p2p bool) TunnelRequest {
	raw, _ := json.Marshal(g)
	return TunnelRequest{Instance: g.InstanceID, Digest: sha256.Sum256(raw), P2P: p2p}
}

// TunnelPrefix limits system routing to one private subnet with a usable host address.
func (g Grant) TunnelPrefix() (netip.Prefix, bool) {
	p, err := netip.ParsePrefix(g.Address)
	if err != nil || !p.Addr().Is4() || !p.Addr().IsPrivate() || p.Bits() != 24 {
		return netip.Prefix{}, false
	}
	octet := p.Addr().As4()[3]
	return p, octet != 0 && octet != 255
}
