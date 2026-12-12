package network

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"

	"github.com/NordSecurity/nordvpn-linux/daemon/dns"
	daemonevents "github.com/NordSecurity/nordvpn-linux/daemon/events"
	"github.com/NordSecurity/nordvpn-linux/events"
	"github.com/NordSecurity/nordvpn-linux/log"
	"github.com/NordSecurity/nordvpn-linux/test/category"
	"github.com/NordSecurity/nordvpn-linux/test/mock"
	mockevents "github.com/NordSecurity/nordvpn-linux/test/mock/events"
	"github.com/stretchr/testify/assert"
)

func TestResolverUpdatesVpnStatus(t *testing.T) {
	category.Set(t, category.Unit)

	const fwmark uint32 = 0x1234

	ev := &daemonevents.ServiceEvents{
		Connect:    mockevents.NewMockPublisherSubscriber[events.DataConnect](),
		Disconnect: mockevents.NewMockPublisherSubscriber[events.DataDisconnect](),
	}
	resolver := NewResolver(&dns.NameServers{}, fwmark, ev)

	r, ok := resolver.(*Resolver)
	assert.True(t, ok)

	assert.Equal(t, fwmark, r.fwmark)
	assert.False(t, r.isVpnConnected.Load())

	ev.Connect.Publish(events.DataConnect{EventStatus: events.StatusAttempt})
	assert.False(t, r.isVpnConnected.Load())

	ev.Connect.Publish(events.DataConnect{EventStatus: events.StatusCanceled})
	assert.False(t, r.isVpnConnected.Load())

	ev.Connect.Publish(events.DataConnect{EventStatus: events.StatusFailure})
	assert.False(t, r.isVpnConnected.Load())

	ev.Connect.Publish(events.DataConnect{EventStatus: events.StatusSuccess})
	assert.True(t, ok)

	ev.Disconnect.Publish(events.DataDisconnect{})
	assert.False(t, r.isVpnConnected.Load())
}

const nftBlockAll = `
table inet nordvpn_test
delete table inet nordvpn_test
table inet nordvpn_test {
  chain input {
    type filter hook input priority 0; policy drop;
  }

  chain output {
    type filter hook output priority 0; policy drop;
  }
}`

const nftAllowFwMark = `
table inet nordvpn_test
delete table inet nordvpn_test
table inet nordvpn_test {
  chain input {
    type filter hook input priority 0; policy drop;
	ct mark 0xe1f1 accept
  }

  chain output {
    type filter hook output priority 0; policy drop;
	meta mark 0xe1f1 ct mark set meta mark accept
	ct state established,related ct mark 0xe1f1 accept
  }
}`

func TestResolver(t *testing.T) {
	category.Set(t, category.Root)

	domainName := "nordvpn.com"
	ipAddress := netip.MustParseAddr("1.2.3.4")
	dnsAddr, shutdown := startTestDNSServer(t, domainName, ipAddress)
	assert.NotNil(t, dnsAddr)
	defer shutdown()

	const fwmark uint32 = 0xe1f1

	ev := &daemonevents.ServiceEvents{
		Connect:    mockevents.NewMockPublisherSubscriber[events.DataConnect](),
		Disconnect: mockevents.NewMockPublisherSubscriber[events.DataDisconnect](),
	}
	r := NewResolver(&mock.DNSGetter{Names: []string{}}, fwmark, ev)
	resolver, ok := r.(*Resolver)
	assert.True(t, ok)

	dnsRequestAreBlocked := func() {
		_, err := resolver.resolveWithNameservers(context.Background(), domainName, []string{dnsAddr}, dialNameserver)
		assert.Error(t, err, "check that nft blocks all")
	}

	dnsRequestWork := func() {
		ips, err := resolver.resolveWithNameservers(context.Background(), domainName, []string{dnsAddr}, dialNameserver)
		assert.NoError(t, err, "response received when fwmark is used")
		assert.Equal(t, ipAddress, ips[0])
	}

	t.Cleanup(func() {
		configureNft("delete table inet nordvpn_test")
	})

	assert.NoError(t, configureNft(nftBlockAll), "failed to block entire traffic")

	dnsRequestAreBlocked()

	assert.NoError(t, configureNft(nftAllowFwMark), "failed to allow only fwmark connections")
	dnsRequestWork()

	ev.Connect.Publish(events.DataConnect{EventStatus: events.StatusSuccess})
	dnsRequestAreBlocked()

	ev.Disconnect.Publish(events.DataDisconnect{})
	dnsRequestWork()
}

func configureNft(cmd string) error {
	c := exec.Command("nft", "-f", "-")
	c.Stdin = strings.NewReader(cmd)

	out, err := c.CombinedOutput()
	if err != nil {
		log.Error("failed to execute nft", cmd, err)

		return fmt.Errorf("nft failed: %v\noutput:\n%s", err, string(out))
	}
	return nil
}

func TestResolverNoRoute(t *testing.T) {
	category.Set(t, category.Unit)

	tests := []struct {
		name            string
		dialErrs        []error
		expectedNoRoute bool
	}{
		{
			name:            "network unreachable",
			dialErrs:        []error{syscall.ENETUNREACH},
			expectedNoRoute: true,
		},
		{
			name:            "host unreachable",
			dialErrs:        []error{syscall.EHOSTUNREACH},
			expectedNoRoute: true,
		},
		{
			name:            "address unavailable",
			dialErrs:        []error{syscall.EADDRNOTAVAIL},
			expectedNoRoute: true,
		},
		{
			name:            "no route to either server",
			dialErrs:        []error{syscall.ENETUNREACH, syscall.EHOSTUNREACH},
			expectedNoRoute: true,
		},
		{
			name:            "timeout then no route",
			dialErrs:        []error{os.ErrDeadlineExceeded, syscall.ENETUNREACH},
			expectedNoRoute: false,
		},
		{
			name:            "no route then timeout",
			dialErrs:        []error{syscall.ENETUNREACH, os.ErrDeadlineExceeded},
			expectedNoRoute: false,
		},
		{
			name:            "permission denied",
			dialErrs:        []error{syscall.EACCES},
			expectedNoRoute: false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var nameservers []string
			failures := make(map[string]error)
			for i, failure := range test.dialErrs {
				addr := fmt.Sprintf("192.0.2.%d", i+1)
				nameservers = append(nameservers, addr)
				failures[addr] = failure
			}
			dial := func(_ context.Context, server string, _ uint32) (net.Conn, error) {
				return nil, &net.OpError{Op: "dial", Net: "udp", Err: os.NewSyscallError("connect", failures[server])}
			}
			_, err := (&Resolver{}).resolveWithNameservers(
				context.Background(), "resolver-test.example.", nameservers, dial)
			assert.Error(t, err)
			assert.Equal(t, test.expectedNoRoute, errors.Is(err, ErrNoRoute))
			var dnsErr *net.DNSError
			assert.ErrorAs(t, err, &dnsErr)
		})
	}
}
