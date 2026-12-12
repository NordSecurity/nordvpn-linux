package network

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sync/atomic"
	"syscall"
	"time"
)

const noFwMark uint32 = 0

type dnsDial func(ctx context.Context, dns string, fwmark uint32) (net.Conn, error)

func dialNameserver(ctx context.Context, dns string, fwmark uint32) (net.Conn, error) {
	dialer := &net.Dialer{Timeout: 5 * time.Second}

	if fwmark != noFwMark {
		dialer.Control = NewFwmarkControlFn(fwmark)
	}
	// if the server address doesn't have port number then add port 53
	hostAndPortAddress := dns
	if _, _, err := net.SplitHostPort(hostAndPortAddress); err != nil {
		hostAndPortAddress = net.JoinHostPort(dns, "53")
	}
	return dialer.DialContext(ctx, "udp", hostAndPortAddress)
}

// lookupAddress also reports whether the lookup failed only because no dial
// had a route to dns. LookupIPAddr may dial concurrently for A and AAAA, and
// its DNSError does not keep the socket error, so each dial is checked here.
func lookupAddress(ctx context.Context, addr string, dns string, dial dnsDial, fwmark uint32) ([]netip.Addr, bool, error) {
	var noRoute, other atomic.Bool
	resolver := net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			conn, err := dial(ctx, dns, fwmark)
			if errors.Is(err, syscall.ENETUNREACH) || errors.Is(err, syscall.EHOSTUNREACH) ||
				errors.Is(err, syscall.EADDRNOTAVAIL) {
				noRoute.Store(true)
			} else {
				other.Store(true)
			}
			return conn, err
		},
	}
	ipAddrs, err := resolver.LookupIPAddr(ctx, addr)
	if err != nil {
		return nil, ctx.Err() == nil && noRoute.Load() && !other.Load(), fmt.Errorf("looking addr ip up: %w", err)
	}
	var ips []netip.Addr
	for _, ipAddr := range ipAddrs {
		ip, ok := netip.AddrFromSlice(ipAddr.IP)
		if ok {
			ips = append(ips, ip)
		}
	}
	return ips, false, nil
}
