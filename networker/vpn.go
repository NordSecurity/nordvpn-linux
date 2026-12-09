package networker

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/NordSecurity/nordvpn-linux/daemon/vpn"
	"github.com/NordSecurity/nordvpn-linux/log"
	"github.com/NordSecurity/nordvpn-linux/mapset"
)

// tunnelsConfiguration tells which tunnels handle the network changes
type tunnelsConfiguration int

const (
	noTunnels tunnelsConfiguration = iota
	vpnTunnelOnly
	meshTunnelOnly
	separateTunnels
	sharedTunnel
)

// IsVPNActive returns true when connection to VPN server is established.
// Otherwise false is returned.
//
// Thread safe.
func (netw *Combined) IsVPNActive() bool {
	netw.mu.Lock()
	defer netw.mu.Unlock()
	return netw.isConnectedToVPN()
}

// IsMeshnetActive returns true when meshnet was activated.
// Otherwise false is returned.
//
// Thread safe.
func (netw *Combined) IsMeshnetActive() bool {
	netw.mu.Lock()
	defer netw.mu.Unlock()
	return netw.isMeshnetSet
}

// refreshVPN will handle network changes
// 1. try to let each VPN implementation to handle, if the system interfaces didn't change
// 2. re-creates only what failed to handle it: the VPN tunnel is restarted keeping
// the network configuration, meshnet is set up again
// Thread unsafe.
func (netw *Combined) refreshVPN(ctx context.Context) error {
	if !netw.isVpnSet && !netw.isMeshnetSet {
		return nil
	}

	currentIfaces := netw.devices(mapset.NewSet(netw.tunnelName()))
	log.Info("old vs current interfaces:", netw.interfaces, "->", currentIfaces)
	netw.interfaces = currentIfaces

	vpnErr, meshErr := netw.handleNetworkChanged()
	if vpnErr == nil && meshErr == nil {
		return nil
	}
	log.Error("failed to handle network changes, reinit the tunnel", errors.Join(vpnErr, meshErr))

	internalKS := netw.isVpnSet && netw.KillSwitchState != enabledByUser
	if internalKS {
		if err := netw.internallyEnabledKillSwitch(); err != nil {
			return fmt.Errorf("setting killswitch: %w", err)
		}
	}

	if meshErr != nil && netw.isVPNShared() {
		vpnErr, meshErr = netw.recreateSharedTunnel(ctx)
	} else {
		// VPN goes first, so meshnet is set up for the final VPN state
		if vpnErr != nil {
			vpnErr = netw.reconnectVPN(ctx)
		}

		if meshErr != nil {
			meshErr = netw.recreateMesh()
		}
	}

	if internalKS {
		// decided by the VPN state, a failed allowlist reset still leaves the VPN up
		if netw.isVpnSet && netw.isConnectedToVPN() {
			vpnErr = errors.Join(vpnErr, netw.unsetKillSwitch())
		} else {
			log.Error("keeping killswitch, VPN failed to reconnect in background:", errors.Join(vpnErr, meshErr))
		}
	}

	return errors.Join(vpnErr, meshErr)
}

func (netw *Combined) tunnelName() string {
	tunnelName := ""
	if netw.vpnet != nil && netw.vpnet.Tun() != nil {
		tunnelName = netw.vpnet.Tun().Interface().Name
	}
	return tunnelName
}

func (netw *Combined) handleNetworkChanged() (vpnErr, meshErr error) {
	switch netw.determineNetworkConfiguration() {
	case noTunnels:
		return nil, nil
	case meshTunnelOnly:
		return nil, netw.mesh.NetworkChanged()
	case vpnTunnelOnly:
		vpnErr = netw.vpnet.NetworkChanged()
	case separateTunnels:
		meshErr = netw.mesh.NetworkChanged()
		vpnErr = netw.vpnet.NetworkChanged()
	case sharedTunnel:
		meshErr = netw.mesh.NetworkChanged()
		// the VPN fails together with the shared tunnel
		vpnErr = meshErr
	}

	if vpnErr == nil {
		vpnErr = netw.resetAllowlist()
	}
	return vpnErr, meshErr
}

func (netw *Combined) determineNetworkConfiguration() tunnelsConfiguration {
	if !netw.isVpnSet && !netw.isMeshnetSet {
		return noTunnels
	}

	if !netw.isVpnSet && netw.isMeshnetSet {
		return meshTunnelOnly
	}

	if netw.isVpnSet && !netw.isMeshnetSet {
		return vpnTunnelOnly
	}

	if netw.meshSharesVPNTunnel() {
		return sharedTunnel
	}

	return separateTunnels
}

func (netw *Combined) isVPNShared() bool {
	if netw.isVpnSet {
		return netw.isMeshnetSet && netw.meshSharesVPNTunnel()
	}
	return false
}

func (netw *Combined) meshSharesVPNTunnel() bool {
	vpn, ok := netw.mesh.(vpn.VPN)
	return ok && vpn == netw.vpnet
}

func (netw *Combined) reconnectVPN(ctx context.Context) error {
	if err := netw.restart(
		ctx,
		netw.lastCreds,
		netw.lastServer,
		netw.lastNameservers,
		func(time.Time, error) {},
	); err != nil {
		return fmt.Errorf("restarting vpn: %w", err)
	}

	// restart keeps the routing rules, but the OS might have deleted the routes together with the old interfaces
	if err := netw.resetAllowlist(); err != nil {
		return fmt.Errorf("resetting allowlist after vpn restart: %w", err)
	}
	return nil
}

func (netw *Combined) recreateMesh() error {
	if err := netw.unSetMesh(); err != nil {
		return fmt.Errorf("unsetting mesh: %w", err)
	}

	//nolint:staticcheck
	meshIP := netw.cfg.Machine.Address
	if err := netw.setMesh(netw.cfg, meshIP, netw.lastPrivateKey); err != nil {
		return fmt.Errorf("setting mesh: %w", err)
	}
	return nil
}

// recreateSharedTunnel fully re-creates VPN and meshnet sharing the tunnel. The VPN is started
// last, so failing meshnet can't close it, and the tunnel is reconnected only once.
// Thread unsafe.
func (netw *Combined) recreateSharedTunnel(ctx context.Context) (vpnErr, meshErr error) {
	if err := netw.stop(); err != nil {
		return fmt.Errorf("stopping vpn: %w", err), nil
	}

	meshErr = netw.recreateMesh()

	if err := netw.start(
		ctx,
		netw.lastCreds,
		netw.lastServer,
		netw.allowlist,
		netw.lastNameservers,
	); err != nil {
		vpnErr = fmt.Errorf("starting vpn: %w", err)
	}
	return vpnErr, meshErr
}

// Thread unsafe.
func (netw *Combined) isConnectedToVPN() bool {
	if netw.vpnet == nil || netw.vpnet.Tun() == nil {
		return false
	}
	return netw.vpnet.IsActive()
}
