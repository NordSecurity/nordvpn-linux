package network

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"github.com/NordSecurity/nordvpn-linux/daemon/dns"
	daemonevents "github.com/NordSecurity/nordvpn-linux/daemon/events"
	"github.com/NordSecurity/nordvpn-linux/events"
	"github.com/NordSecurity/nordvpn-linux/log"
)

// ErrNoRoute means that every internal DNS dial failed at the local routing stage.
var ErrNoRoute = errors.New("no route to internal DNS")

// Resolver is a DNSResolver implementation marking with FWMARK the socket for each DHCP
type Resolver struct {
	servers dns.Getter
	fwmark  uint32
	// store if VPN is connected or not. Based on this is decided if the firewall mark is used or not
	isVpnConnected atomic.Bool
	sync.Mutex
}

func NewResolver(
	servers dns.Getter,
	fwmark uint32,
	daemonEvents *daemonevents.ServiceEvents,
) DNSResolver {
	resolver := &Resolver{
		servers:        servers,
		fwmark:         fwmark,
		isVpnConnected: atomic.Bool{},
	}

	daemonEvents.Connect.Subscribe(func(dc events.DataConnect) error {
		resolver.updateVpnStatus(dc.EventStatus == events.StatusSuccess)
		return nil
	})

	daemonEvents.Disconnect.Subscribe(func(dd events.DataDisconnect) error {
		resolver.updateVpnStatus(false)
		return nil
	})

	return resolver
}

type DNSResolver interface {
	Resolve(ctx context.Context, domain string) ([]netip.Addr, error)
}

func (r *Resolver) Resolve(ctx context.Context, domain string) ([]netip.Addr, error) {
	nameservers := r.servers.Get(false)
	return r.resolveWithNameservers(ctx, domain, FilterInvalidIPs(nameservers), dialNameserver)
}

func (r *Resolver) resolveWithNameservers(ctx context.Context, domain string, nameservers []string, dial dnsDial) ([]netip.Addr, error) {
	r.Lock()
	defer r.Unlock()

	// get the addresses from DNS
	var ipAddrs []netip.Addr
	var err error
	allNoRoute := true
	for _, nameserver := range nameservers {
		var fwmark = r.fwmark
		if r.isVpnConnected.Load() {
			// While connected to VPN, send the DNS requests thru the tunnel so no fwmark
			fwmark = noFwMark
		}

		resolveCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		var noRoute bool
		ipAddrs, noRoute, err = lookupAddress(resolveCtx, domain, nameserver, dial, fwmark)
		allNoRoute = allNoRoute && noRoute
		cancel()

		if err == nil {
			return ipAddrs, nil
		}
	}
	if err != nil {
		if allNoRoute {
			return nil, fmt.Errorf("looking address up: %w: %w", ErrNoRoute, err)
		}
		return nil, fmt.Errorf("looking address up: %w", err)
	}
	return ipAddrs, nil
}

func (r *Resolver) updateVpnStatus(isConnected bool) {
	log.Info("resolver set VPN connected to", isConnected)
	r.isVpnConnected.Store(isConnected)
}
