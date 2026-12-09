/*
Package networker abstracts network configuration from the rest of the system.
*/
package networker

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/NordSecurity/nordvpn-linux/config"
	"github.com/NordSecurity/nordvpn-linux/core/mesh"
	"github.com/NordSecurity/nordvpn-linux/daemon/device"
	"github.com/NordSecurity/nordvpn-linux/daemon/dns"
	"github.com/NordSecurity/nordvpn-linux/daemon/firewall"
	"github.com/NordSecurity/nordvpn-linux/daemon/routes"
	"github.com/NordSecurity/nordvpn-linux/daemon/vpn"
	"github.com/NordSecurity/nordvpn-linux/events"
	"github.com/NordSecurity/nordvpn-linux/internal"
	"github.com/NordSecurity/nordvpn-linux/ipv6"
	"github.com/NordSecurity/nordvpn-linux/kernel"
	"github.com/NordSecurity/nordvpn-linux/log"
	"github.com/NordSecurity/nordvpn-linux/mapset"
	"github.com/NordSecurity/nordvpn-linux/meshnet"
)

var (
	// errNilVPN is returned when there is a bug in program logic.
	errNilVPN = errors.New("vpn is nil")
	// ErrMeshNotActive to report to outside
	ErrMeshNotActive = errors.New("mesh is not active")
	// ErrMeshPeerIsNotRoutable to report to outside
	ErrMeshPeerIsNotRoutable = errors.New("mesh peer is not routable")
	// ErrMeshPeerNotFound to report to outside
	ErrMeshPeerNotFound = errors.New("mesh peer not found")
	// ErrNothingToCancel is returned when `Cancel()` is called but there is no in progress
	// connection to be canceled
	ErrNothingToCancel = errors.New("nothing to cancel")
)

const (
	ArpIgnoreParamName = "net.ipv4.conf.all.arp_ignore"
	IpForwardParamName = "net.ipv4.ip_forward" // used for meshnet to have routing thru current machine
)

// Networker configures networking for connections.
//
// At the moment interface is designed to support only VPN connections.
type Networker interface {
	Start(
		context.Context,
		vpn.Credentials,
		vpn.ServerData,
		config.Allowlist,
		config.DNS,
		bool, // in case mesh peer connect - route to remote peer's LAN or not
		events.DisconnectCallback, // callback provided by the caller in case Networker disconnects internally
	) error
	// Cancel is created instead of using context.Context because `Start` is shared between VPN
	// and meshnet networkers
	Stop() error      // stop vpn
	UnSetMesh() error // stop meshnet
	SetDNS(nameservers []string) error
	UnsetDNS() error
	IsVPNActive() bool
	IsMeshnetActive() bool
	EnableFirewall() error
	DisableFirewall() error
	EnableRouting()
	DisableRouting()
	SetAllowlist(allowlist config.Allowlist) error
	IsNetworkSet() bool
	SetKillSwitch() error
	UnsetKillSwitch() error
	SetVPN(vpn.VPN)
	LastServer() vpn.ServerData
	SetLanDiscovery(bool)
	UnsetFirewall() error
	GetConnectionParameters() (vpn.ServerData, bool)
	SetARPIgnore(bool) error
	CancelConnecting(error) bool
	ApplySettings(Settings) error
}

// Settings holds the user settings which networker applies at runtime.
type Settings struct {
	Firewall     bool
	Routing      bool
	LanDiscovery bool
	ARPIgnore    bool
	Allowlist    config.Allowlist
}

// Setting identifies one of the Settings applied by ApplySettings.
type Setting string

const (
	SettingFirewall     Setting = "firewall"
	SettingRouting      Setting = "routing"
	SettingLanDiscovery Setting = "lan-discovery"
	SettingARPIgnore    Setting = "arp-ignore"
	SettingAllowlist    Setting = "allowlist"
)

// SettingError is returned when a single setting failed to be applied.
type SettingError struct {
	Setting Setting
	Err     error
}

func (e *SettingError) Error() string {
	return fmt.Sprintf("%s: %s", e.Setting, e.Err)
}

func (e *SettingError) Unwrap() error {
	return e.Err
}

// ApplySettingsError holds all the settings which failed to be applied by ApplySettings.
type ApplySettingsError struct {
	Errors []*SettingError
}

func (e *ApplySettingsError) Error() string {
	msgs := make([]string, 0, len(e.Errors))
	for _, err := range e.Errors {
		msgs = append(msgs, err.Error())
	}
	return strings.Join(msgs, "\n")
}

func (e *ApplySettingsError) Unwrap() []error {
	errs := make([]error, 0, len(e.Errors))
	for _, err := range e.Errors {
		errs = append(errs, err)
	}
	return errs
}

func (e *ApplySettingsError) add(setting Setting, err error) {
	if err != nil {
		e.Errors = append(e.Errors, &SettingError{Setting: setting, Err: err})
	}
}

func (e *ApplySettingsError) err() error {
	if len(e.Errors) == 0 {
		return nil
	}
	return e
}

func (e *ApplySettingsError) FailedSettings() []string {
	settings := make([]string, 0, len(e.Errors))
	for _, err := range e.Errors {
		settings = append(settings, string(err.Setting))
	}
	return settings
}

type killSwitchState int

const (
	disabledByUser killSwitchState = iota
	enabledByUser
	internallyEnabled
)

// Combined configures networking for VPN connections.
//
// It is implemented in such a way, that all public methods
// use sync.Mutex and all private ones don't.
type Combined struct {
	vpnet           vpn.VPN
	mesh            meshnet.Mesh
	gateway         routes.GatewayRetriever
	publisher       events.Publisher[string]
	allowlistRouter routes.Service
	dnsSetter       dns.Setter
	fw              firewall.Service
	devices         device.ListFunc
	policyRouter    routes.PolicyService
	dnsHostSetter   dns.HostnameSetter
	router          routes.Service
	peerRouter      routes.Service
	isNetworkSet    bool // used during cleanup
	isVpnSet        bool // used during cleanup
	isMeshnetSet    bool
	nextVPN         vpn.VPN
	cfg             mesh.MachineMap
	lastServer      vpn.ServerData
	lastCreds       vpn.Credentials
	lastNameservers []string
	lastPrivateKey  string
	fwmark          uint32
	mu              sync.Mutex
	lanDiscovery    bool
	// need to memorize route to remote LAN state set on mesh peer connect
	// according how remote peer has set its permission, for later when
	// doing mesh refresh which may happen in background e.g. when network
	// change event happens
	enableLocalTraffic bool
	// list with the existing OS interfaces when VPN was connected.
	// This is used at network changes to know when a new interface was inserted
	interfaces      mapset.Set[string]
	ipv6Blocker     ipv6.Blocker
	ignoreARP       bool
	arpIgnoreSetter kernel.SysctlSetter
	allowlist       config.Allowlist
	KillSwitchState killSwitchState
	fwConfig        firewall.Config
	ipForwardSetter kernel.SysctlSetter
	// Channel used to cancel a running VPN connecting process.
	// When CancelConnecting is called while connecting to VPN, then the connection attempt fails with the given error.
	cancelConnectingCh chan error
}

// NewCombined returns a ready made version of
// Combined.
func NewCombined(
	vpnet vpn.VPN,
	mesh meshnet.Mesh,
	gateway routes.GatewayRetriever,
	publisher events.Publisher[string],
	allowlistRouter routes.Service,
	dnsSetter dns.Setter,
	fw firewall.Service,
	devices device.ListFunc,
	policyRouter routes.PolicyService,
	dnsHostSetter dns.HostnameSetter,
	router routes.Service,
	peerRouter routes.Service,
	fwmark uint32,
	lanDiscovery bool,
	ipv6Blocker ipv6.Blocker,
	ignoreARP bool,
	arpIgnoreSetter kernel.SysctlSetter,
	allowlist config.Allowlist,
	ipForwardSetter kernel.SysctlSetter,
) *Combined {
	return &Combined{
		vpnet:              vpnet,
		mesh:               mesh,
		gateway:            gateway,
		publisher:          publisher,
		allowlistRouter:    allowlistRouter,
		dnsSetter:          dnsSetter,
		fw:                 fw,
		devices:            devices,
		policyRouter:       policyRouter,
		dnsHostSetter:      dnsHostSetter,
		router:             router,
		peerRouter:         peerRouter,
		fwmark:             fwmark,
		lanDiscovery:       lanDiscovery,
		enableLocalTraffic: true,
		interfaces:         mapset.NewSet[string](),
		ipv6Blocker:        ipv6Blocker,
		ignoreARP:          ignoreARP,
		arpIgnoreSetter:    arpIgnoreSetter,
		allowlist:          allowlist,
		fwConfig:           firewall.Config{Allowlist: allowlist},
		ipForwardSetter:    ipForwardSetter,
		cancelConnectingCh: make(chan error),
	}
}

// Start VPN connection after preparing the network.
func (netw *Combined) Start(
	parentCtx context.Context,
	creds vpn.Credentials,
	serverData vpn.ServerData,
	allowlist config.Allowlist,
	nameservers config.DNS,
	enableLocalTraffic bool,
	disconnectCallback events.DisconnectCallback,
) error {
	netw.mu.Lock()
	defer netw.mu.Unlock()

	ctx, cancelFn := context.WithCancelCause(parentCtx)
	finishCh := make(chan any)
	defer close(finishCh)

	// check if connection is canceled from outside, e.g. ENS events
	internal.RunAsync(func() {
		select {
		case <-ctx.Done():
			return
		case err, ok := <-netw.cancelConnectingCh:
			if !ok {
				return
			}
			log.Netw.Info("canceling connection", err)
			cancelFn(err)
		case <-finishCh:
			return
		}
	})

	netw.allowlist = allowlist
	netw.enableLocalTraffic = enableLocalTraffic
	if netw.isConnectedToVPN() {
		return netw.restart(ctx, creds, serverData, nameservers, disconnectCallback)
	}
	return netw.start(ctx, creds, serverData, allowlist, nameservers)
}

// failureRecover what's possible if vpn start fails
func failureRecover(netw *Combined) {
	if !netw.isMeshnetSet {
		if err := netw.policyRouter.CleanupRouting(); err != nil {
			log.Error(err)
		}
	}

	if err := netw.router.Flush(); err != nil {
		log.Error(err)
	}

	if err := netw.vpnet.Stop(); err != nil {
		log.Error(err)
	}

	if netw.isNetworkSet && netw.KillSwitchState == disabledByUser {
		if err := netw.unsetNetwork(); err != nil {
			log.Error(err)
		}
	}

	cfg := netw.fwConfig.CopyWith(
		firewall.WithTunnelInterface("", netip.Addr{}),
	)
	if err := netw.configureFirewall(cfg); err != nil {
		log.Error(err)
	}

	netw.unblockIPv6()

	if err := netw.arpIgnoreSetter.Unset(); err != nil {
		log.Debug("unsetting arp ignore when recovering from failure:", err)
	}

	netw.isVpnSet = false
}

func (netw *Combined) start(
	ctx context.Context,
	creds vpn.Credentials,
	serverData vpn.ServerData,
	allowlist config.Allowlist,
	nameservers config.DNS,
) (err error) {
	if netw.isVpnSet {
		return errors.New("already started")
	}
	if netw.vpnet == nil {
		return errNilVPN
	}

	defer func() {
		if err != nil {
			failureRecover(netw)
		}
	}()

	netw.publisher.Publish("starting vpn")

	// Always disable IPv6 with sysctl in the system
	// We also do that when there is a change in network interfaces
	if err = netw.ipv6Blocker.Block(); err != nil {
		log.Error("Failed to block ipv6 during start using sysctl ", err)
		return err
	}

	if serverData.IP == (netip.Addr{}) {
		serverData = netw.lastServer
	}

	// Apply the firewall before the VPN starts so "meta mark -> ct mark set" exists
	// during the handshake. That is the only chance to mark the transport connection,
	// since nothing sets the mark once DCO hands the socket to the kernel module.
	// Re-applying the current config changes no filtering.
	if err = netw.fw.Configure(netw.fwConfig); err != nil {
		return fmt.Errorf("configuring firewall before vpn start: %w", err)
	}

	if err = netw.vpnet.Start(ctx, creds, serverData); err != nil {
		if err := netw.vpnet.Stop(); err != nil {
			log.Error(err)
		}
		return err
	}
	netw.publisher.Publish("Setting the routing rules up")

	// if routing rules were set - they will be adjusted as needed
	if err = netw.policyRouter.SetupRoutingRules(
		netw.enableLocalTraffic,
		netw.lanDiscovery,
		allowlist.Subnets,
	); err != nil {
		return err
	}

	if err = netw.configureNetwork(serverData, nameservers); err != nil {
		return err
	}

	if netw.ignoreARP {
		if err := netw.arpIgnoreSetter.Set(); err != nil {
			return fmt.Errorf("setting arp ignore: %w", err)
		}
	}

	tunnelInterface := netw.vpnet.Tun().Interface().Name
	tunnelIP, _ := netw.vpnet.Tun().IP()
	// configure firewall
	// update tunnel name and allowlist
	// use netw.allowlist because it is populated in setAllowlist and there will be
	// updated to also contain LAN addresses for LAN discovery enabled
	newCfg := netw.fwConfig.CopyWith(
		firewall.WithTunnelInterface(tunnelInterface, tunnelIP),
		firewall.WithAllowlist(netw.allowlist),
	)
	if err := netw.configureFirewall(newCfg); err != nil {
		return fmt.Errorf("configuring firewall: %w", err)
	}

	netw.isVpnSet = true
	netw.lastServer = serverData
	netw.lastCreds = creds
	netw.lastNameservers = nameservers

	netw.interfaces = device.DefaultRouteIfNames(mapset.NewSet(tunnelInterface))
	return nil
}

func (netw *Combined) configureNetwork(
	serverData vpn.ServerData,
	nameservers config.DNS,
) error {
	netw.publisher.Publish("starting network configuration")

	if err := netw.setNetwork(netw.allowlist); err != nil {
		if !netw.isNetworkSet {
			return err
		}
	}

	if err := netw.addDefaultRoute(); err != nil {
		return err
	}

	// setup DS route if Meshnet & Dedicated server
	if netw.isMeshnetSet && serverData.DedicatedServer {
		netw.setupDedicatedServerRoute()
	}

	if err := netw.configureDNS(serverData, nameservers); err != nil {
		return err
	}

	if netw.isMeshnetSet {
		if err := netw.refresh(netw.cfg); err != nil {
			return fmt.Errorf("refreshing meshnet: %w", err)
		}
	}

	return nil
}

func (netw *Combined) setupDedicatedServerRoute() {
	msg := "adding ds route for meshnet"
	netw.publisher.Publish(msg)
	if err := netw.router.Add(routes.Route{
		Subnet: internal.DedicatedServerSubnet,
		Device: netw.vpnet.Tun().Interface(),
	}); err != nil {
		log.Netw.Warnf("%s: %s", msg, err)
	}
}

func (netw *Combined) configureDNS(serverData vpn.ServerData, nameservers config.DNS) error {
	dnsGetter := &dns.NameServers{}

	if netw.isMeshnetSet && internal.MeshSubnet.Contains(serverData.IP) {
		return netw.setDNS(dnsGetter.Get(false))
	} else {
		return netw.setDNS(nameservers)
	}
}

func (netw *Combined) addDefaultRoute() error {
	err := netw.router.Add(routes.Route{
		Subnet:  netip.MustParsePrefix("0.0.0.0/0"),
		Device:  netw.vpnet.Tun().Interface(),
		TableID: netw.policyRouter.TableID(),
	})
	if err != nil {
		return fmt.Errorf("adding the default route: %w", err)
	}
	return err
}

func (netw *Combined) restart(
	ctx context.Context,
	creds vpn.Credentials,
	serverData vpn.ServerData,
	nameservers config.DNS,
	disconnectCallback events.DisconnectCallback,
) (err error) {
	if netw.vpnet == nil {
		return errNilVPN
	}

	defer func() {
		if err != nil {
			failureRecover(netw)
		}
	}()

	// remove default route
	if err := netw.router.Flush(); err != nil {
		log.Warn(err)
	}

	stopStartTime := time.Now()
	err = netw.vpnet.Stop()
	disconnectCallback(stopStartTime, err)
	if err != nil {
		return err
	}

	netw.publisher.Publish("restarting vpn")

	netw.switchToNextVpn()

	if serverData.IP == (netip.Addr{}) {
		serverData = netw.lastServer
	}
	if err = netw.vpnet.Start(ctx, creds, serverData); err != nil {
		if err := netw.vpnet.Stop(); err != nil {
			log.Error(err)
		}
		return err
	}

	// after restarting need to restore routing - because tun interface was recreated
	// assuming all other routing rules are left as it was before restart
	if err = netw.addDefaultRoute(); err != nil {
		return err
	}

	// setup DS route if Meshnet & Dedicated server
	if netw.isMeshnetSet && serverData.DedicatedServer {
		netw.setupDedicatedServerRoute()
	}

	if err := netw.configureDNS(serverData, nameservers); err != nil {
		return err
	}

	// Always disable IPv6 with sysctl in the system
	// We also do that when there is a change in network interfaces
	if err = netw.ipv6Blocker.Block(); err != nil {
		log.Error("Failed to block ipv6 during restart using sysctl ", err)
		return err
	}

	if netw.ignoreARP {
		if err := netw.arpIgnoreSetter.Set(); err != nil {
			return fmt.Errorf("setting arp ignore: %w", err)
		}
	}

	// configure firewall
	// update only the interface name, in case there is a different VPN protocol used
	tunnelIP, _ := netw.vpnet.Tun().IP()
	newCfg := netw.fwConfig.CopyWith(
		firewall.WithTunnelInterface(netw.vpnet.Tun().Interface().Name, tunnelIP),
	)
	if err := netw.configureFirewall(newCfg); err != nil {
		return fmt.Errorf("configuring firewall: %w", err)
	}

	netw.lastServer = serverData
	netw.lastCreds = creds
	return nil
}

// Stop VPN connection and clean up network after it stopped.
func (netw *Combined) Stop() error {
	netw.mu.Lock()
	defer netw.mu.Unlock()
	if netw.isVpnSet {
		err := netw.stop()
		if err != nil && !errors.Is(err, errNilVPN) {
			return err
		}

		netw.interfaces = mapset.NewSet[string]()
	}
	return nil
}

func (netw *Combined) stop() error {
	if netw.vpnet == nil {
		return errNilVPN
	}
	netw.publisher.Publish("stopping network configuration")

	netw.unblockIPv6()

	err := netw.unsetDNS()
	if err != nil {
		return err
	}
	netw.publisher.Publish("removing route to tunnel")
	if !netw.isMeshnetSet {
		if err := netw.policyRouter.CleanupRouting(); err != nil {
			log.Warn(err)
		}
	} else {
		// if routing rules were set - they will be adjusted as needed
		if err = netw.policyRouter.SetupRoutingRules(
			true, // by default, enableLocalTraffic=true
			netw.lanDiscovery,
			netw.allowlist.Subnets,
		); err != nil {
			return fmt.Errorf("netw stop, adjusting routing rules: %w", err)
		}
	}

	netw.publisher.Publish("removing route to the vpn server")
	if err := netw.router.Flush(); err != nil {
		log.Warn(err)
	}

	netw.publisher.Publish("stopping vpn")
	err = netw.vpnet.Stop()
	if err != nil {
		return err
	}
	netw.isVpnSet = false
	if netw.KillSwitchState == disabledByUser {
		if err = netw.unsetNetwork(); err != nil {
			return fmt.Errorf("unsetting network: %w", err)
		}
	}

	if err := netw.arpIgnoreSetter.Unset(); err != nil {
		return fmt.Errorf("unsetting arp ignore: %w", err)
	}

	// configure firewall
	newCfg := netw.fwConfig.CopyWith(
		firewall.WithTunnelInterface("", netip.Addr{}),
	)
	if err := netw.configureFirewall(newCfg); err != nil {
		return fmt.Errorf("configuring firewall at stop: %w", err)
	}

	netw.switchToNextVpn()

	return nil
}

// switchToNextVpn check if VPN protocol was changed when connect was in progress
func (netw *Combined) switchToNextVpn() {
	if netw.nextVPN != nil {
		netw.vpnet = netw.nextVPN
		netw.nextVPN = nil
	}
}

// LastServerName returns last used server hostname
func (netw *Combined) LastServer() vpn.ServerData {
	netw.mu.Lock()
	defer netw.mu.Unlock()

	return netw.lastServer
}

// SetDNS to the given nameservers.
func (netw *Combined) SetDNS(nameservers []string) error {
	netw.mu.Lock()
	defer netw.mu.Unlock()
	if !netw.isConnectedToVPN() {
		return nil
	}

	netw.lastNameservers = nameservers
	return netw.setDNS(nameservers)
}

func (netw *Combined) setDNS(nameservers []string) error {
	err := netw.dnsSetter.Set(netw.vpnet.Tun().Interface().Name, nameservers)
	if err != nil {
		return fmt.Errorf("networker setting dns: %w", err)
	}
	return nil
}

// UnsetDNS to original settings.
func (netw *Combined) UnsetDNS() error {
	netw.mu.Lock()
	defer netw.mu.Unlock()
	if !netw.isConnectedToVPN() {
		return nil
	}
	return netw.unsetDNS()
}

func (netw *Combined) unsetDNS() error {
	err := netw.dnsSetter.Unset(netw.vpnet.Tun().Interface().Name)
	if err != nil {
		return fmt.Errorf("networker unsetting dns: %w", err)
	}
	return nil
}

// Will configure the firewall based on the config parameter.
// If config doesn't have VPN, KS, or meshnet enabled it will delete the firewall rules from the system
func (netw *Combined) configureFirewall(config firewall.Config) error {
	if config.IsEmpty() {
		if err := netw.fw.Flush(); err != nil {
			return fmt.Errorf("removing all the rules from firewall: %w", err)
		}
	} else if err := netw.fw.Configure(config); err != nil {
		return fmt.Errorf("configuring firewall: %w", err)
	}
	netw.fwConfig = config

	return nil
}

func (netw *Combined) resetAllowlist() error {
	// this is done in order to maintain the order of the firewall rules
	log.Info("reset allow list")
	if err := netw.allowlistRouter.Flush(); err != nil {
		return fmt.Errorf("flushing allowlist router: %w", err)
	}

	if err := netw.setAllowlist(netw.allowlist); err != nil {
		return fmt.Errorf("re-setting allowlist: %w", err)
	}
	return nil
}

// EnableFirewall activates the firewall and applies the rules
// according to the user's settings. (kill switch, allowlist, meshnet)
func (netw *Combined) EnableFirewall() error {
	netw.mu.Lock()
	defer netw.mu.Unlock()
	return netw.enableFirewall()
}

func (netw *Combined) enableFirewall() error {
	if err := netw.fw.Enable(); err != nil {
		return fmt.Errorf("enabling firewall: %w", err)
	}

	// use the existing information to configure the firewall
	if err := netw.configureFirewall(netw.fwConfig); err != nil {
		return fmt.Errorf("enabling firewall: %w", err)
	}

	return nil
}

// DisableFirewall turns all firewall operations to noop.
func (netw *Combined) DisableFirewall() error {
	netw.mu.Lock()
	defer netw.mu.Unlock()
	return netw.disableFirewall()
}

func (netw *Combined) disableFirewall() error {
	if err := netw.fw.Disable(); err != nil {
		return fmt.Errorf("disabling firewall: %w", err)
	}

	return nil
}

func (netw *Combined) EnableRouting() {
	netw.mu.Lock()
	defer netw.mu.Unlock()
	if err := netw.enableRouting(); err != nil {
		log.Warn("enabling routing wasn't successful:", err)
	}
}

// enableRouting enables all the routers, it does not stop on failure
func (netw *Combined) enableRouting() error {
	var errs []error
	if err := netw.policyRouter.Enable(); err != nil {
		errs = append(errs, fmt.Errorf("enabling policy router: %w", err))
	}

	tableID := netw.policyRouter.TableID()
	if err := netw.allowlistRouter.Enable(tableID); err != nil {
		errs = append(errs, fmt.Errorf("enabling allowlist router: %w", err))
	}

	if err := netw.router.Enable(tableID); err != nil {
		errs = append(errs, fmt.Errorf("enabling router: %w", err))
	}

	if err := netw.peerRouter.Enable(tableID); err != nil {
		errs = append(errs, fmt.Errorf("enabling peer router: %w", err))
	}
	return errors.Join(errs...)
}

func (netw *Combined) DisableRouting() {
	netw.mu.Lock()
	defer netw.mu.Unlock()
	if err := netw.disableRouting(); err != nil {
		log.Warn("disabling routing wasn't successful:", err)
	}
}

// disableRouting disables all the routers, it does not stop on failure
func (netw *Combined) disableRouting() error {
	var errs []error
	if err := netw.allowlistRouter.Disable(); err != nil {
		errs = append(errs, fmt.Errorf("disabling allowlist router: %w", err))
	}

	if err := netw.router.Disable(); err != nil {
		errs = append(errs, fmt.Errorf("disabling router: %w", err))
	}

	if err := netw.peerRouter.Disable(); err != nil {
		errs = append(errs, fmt.Errorf("disabling peer router: %w", err))
	}

	if err := netw.policyRouter.Disable(); err != nil {
		errs = append(errs, fmt.Errorf("disabling policy router: %w", err))
	}
	return errors.Join(errs...)
}

func (netw *Combined) ApplySettings(newSettings Settings) error {
	netw.mu.Lock()
	defer netw.mu.Unlock()

	var applyErr ApplySettingsError

	// if disabling - disable firewall at the beginning, but enable
	// after all other settings (like allowlist) are applied first
	if netw.fw.IsEnabled() && !newSettings.Firewall {
		applyErr.add(SettingFirewall, netw.disableFirewall())
	}

	if newSettings.Routing {
		applyErr.add(SettingRouting, netw.enableRouting())
	} else {
		applyErr.add(SettingRouting, netw.disableRouting())
	}

	applyErr.add(SettingLanDiscovery, netw.setLanDiscovery(newSettings.LanDiscovery))
	applyErr.add(SettingARPIgnore, netw.setARPIgnore(newSettings.ARPIgnore))
	applyErr.add(SettingAllowlist, netw.applyAllowlist(newSettings.Allowlist))

	if !netw.fw.IsEnabled() && newSettings.Firewall {
		applyErr.add(SettingFirewall, netw.enableFirewall())
	}

	return applyErr.err()
}

func (netw *Combined) blockIPv6() {
	// Always disable IPv6 with sysctl in the system
	err := netw.ipv6Blocker.Block()
	if err != nil {
		log.Warn("Failed to block ipv6 using sysctl", err)
	}
}

func (netw *Combined) unblockIPv6() {
	// Unblock from sysctl
	err := netw.ipv6Blocker.Unblock()
	if err != nil {
		log.Warn("Failed to unblock ipv6 using sysctl", err)
	}
}

func (netw *Combined) SetAllowlist(allowlist config.Allowlist) error {
	netw.mu.Lock()
	defer netw.mu.Unlock()
	return netw.applyAllowlist(allowlist)
}

func (netw *Combined) applyAllowlist(allowlist config.Allowlist) error {
	if netw.isNetworkSet {
		if err := netw.unsetAllowlist(); err != nil {
			return err
		}

		if err := netw.setAllowlist(allowlist); err != nil {
			return err
		}
	} else {
		netw.allowlist = allowlist
		if netw.lanDiscovery {
			netw.allowlist = addLANDiscoverySubnets(allowlist)
		}
	}

	// configure firewall
	// use netw.allowlist because it will be updated with LAN ranges if needed
	newCfg := netw.fwConfig.CopyWith(
		firewall.WithAllowlist(netw.allowlist),
	)

	if err := netw.configureFirewall(newCfg); err != nil {
		return fmt.Errorf("firewall at allowlist: %w", err)
	}

	return nil
}

func (netw *Combined) setAllowlist(allowlist config.Allowlist) error {
	// allow traffic to LAN - only when user enabled lan-discovery
	if netw.lanDiscovery {
		allowlist = addLANDiscoverySubnets(allowlist)
	}

	// adjust allow subnet routing rules
	if err := netw.policyRouter.SetupRoutingRules(
		netw.enableLocalTraffic,
		netw.lanDiscovery,
		allowlist.Subnets,
	); err != nil {
		return fmt.Errorf(
			"setting routing rules: %w",
			err,
		)
	}

	netw.allowlist = allowlist
	return nil
}

func (netw *Combined) unsetAllowlist() error {
	log.Info("unset allow list")
	if err := netw.allowlistRouter.Flush(); err != nil {
		log.Warn("flushing allowlist router:", err)
	}
	return nil
}

func (netw *Combined) IsNetworkSet() bool {
	netw.mu.Lock()
	defer netw.mu.Unlock()
	return netw.isNetworkSet
}

func (netw *Combined) setNetwork(allowlist config.Allowlist) error {
	if err := netw.setAllowlist(allowlist); err != nil {
		return err
	}

	netw.isNetworkSet = true
	return nil
}

func (netw *Combined) UnsetFirewall() error {
	netw.mu.Lock()
	defer netw.mu.Unlock()

	if netw.KillSwitchState == enabledByUser {
		return nil
	}

	if err := netw.unsetKillSwitch(); err != nil {
		return fmt.Errorf("unset firewall: %w", err)
	}

	return nil
}

func (netw *Combined) unsetNetwork() error {
	if err := netw.unsetAllowlist(); err != nil {
		return err
	}

	netw.isNetworkSet = false
	return nil
}

func (netw *Combined) SetKillSwitch() error {
	netw.mu.Lock()
	defer netw.mu.Unlock()
	return netw.setKillSwitch()
}

func (netw *Combined) setKillSwitch() error {
	// configure firewall
	// use netw.allowlist to ensure it has the correct value
	// because LAN ranges are added later for LAN discovery
	newCfg := netw.fwConfig.CopyWith(
		firewall.WithKillSwitch(true),
		firewall.WithAllowlist(netw.allowlist),
	)

	if err := netw.configureFirewall(newCfg); err != nil {
		return fmt.Errorf("enabling kill switch: %w", err)
	}

	netw.KillSwitchState = enabledByUser
	return nil
}

func (netw *Combined) UnsetKillSwitch() error {
	netw.mu.Lock()
	defer netw.mu.Unlock()
	return netw.unsetKillSwitch()
}

func (netw *Combined) unsetKillSwitch() error {
	if !netw.isVpnSet {
		if err := netw.unsetNetwork(); err != nil {
			return err
		}
	}

	// configure firewall
	newCfg := netw.fwConfig.CopyWith(
		firewall.WithKillSwitch(false),
	)

	if err := netw.configureFirewall(newCfg); err != nil {
		return fmt.Errorf("disabling kill switch: %w", err)
	}

	netw.KillSwitchState = disabledByUser
	return nil
}

// This function is used to temporary enable KS when there is a VPN reconnect in background,
// to prevent leaks
func (netw *Combined) internallyEnabledKillSwitch() error {
	newCfg := netw.fwConfig.CopyWith(
		firewall.WithKillSwitch(true),
	)

	if err := netw.configureFirewall(newCfg); err != nil {
		return fmt.Errorf("internally enabling kill switch failed: %w", err)
	}

	netw.KillSwitchState = internallyEnabled
	return nil
}

func (netw *Combined) SetVPN(v vpn.VPN) {
	if !netw.vpnet.IsActive() {
		netw.vpnet = v
	} else {
		netw.nextVPN = v
	}
}

// Refresh peer list.
func (netw *Combined) Refresh(c mesh.MachineMap) error {
	netw.mu.Lock()
	defer netw.mu.Unlock()
	if netw.isMeshnetSet {
		if err := netw.refresh(c); err != nil {
			return fmt.Errorf("refresh meshnet: %w", err)
		}

		if err := netw.ipForwardSetter.Set(); err != nil {
			return fmt.Errorf("IP forwarding enabling: %w", err)
		}
		// configure firewall
		newCfg := netw.fwConfig.CopyWith(
			firewall.WithMeshnetInfo(firewall.NewMeshInfo(netw.cfg, netw.mesh.Tun().Interface().Name)),
		)

		if !netw.fwConfig.HasSimilarMeshInfo(&newCfg) {
			if err := netw.configureFirewall(newCfg); err != nil {
				return fmt.Errorf("configure firewall for meshnet refresh: %w", err)
			}
		}
		return nil
	}

	return meshnet.ErrMeshnetNotEnabled
}

func (netw *Combined) SetMesh(
	cfg mesh.MachineMap,
	self netip.Addr,
	privateKey string,
) (err error) {
	netw.mu.Lock()
	defer netw.mu.Unlock()
	return netw.setMesh(cfg, self, privateKey)
}

func (netw *Combined) setMesh(
	cfg mesh.MachineMap,
	self netip.Addr,
	privateKey string,
) (err error) {
	if netw.isMeshnetSet {
		return errors.New("meshnet already set")
	}
	routingRulesSet := false
	defer func() {
		if err != nil {
			if routingRulesSet && !netw.isVpnSet {
				if err := netw.policyRouter.CleanupRouting(); err != nil {
					log.Error(err)
				}
			}

			if err := netw.ipForwardSetter.Unset(); err != nil {
				log.Error(err)
			}

			if err := netw.dnsHostSetter.UnsetHosts(); err != nil {
				log.Error(err)
			}

			if err := netw.peerRouter.Flush(); err != nil {
				log.Error(err)
			}

			if err := netw.mesh.Disable(); err != nil {
				log.Error(err)
			}

			cfg := netw.fwConfig.CopyWith(
				firewall.WithMeshnetInfo(nil),
			)

			// if nordlynx was used as vpnet, mesh.Enable already changed the interface IP
			if netw.isVpnSet {
				if tunnelIP, ok := netw.vpnet.Tun().IP(); ok {
					cfg = cfg.CopyWith(
						firewall.WithTunnelIP(tunnelIP),
					)
				}
			}
			if err := netw.configureFirewall(cfg); err != nil {
				log.Error("failed to configure firewall after set mesh cleanup", err)
			}

			// meshnet failure must not break the VPN, restore its routes the same as unSetMesh
			if netw.isVpnSet {
				if err := netw.router.Flush(); err != nil {
					log.Warn("flushing routes:", err)
				}
				if err := netw.addDefaultRoute(); err != nil {
					log.Warn("adding default route:", err)
				}
				if netw.lastServer.DedicatedServer {
					netw.setupDedicatedServerRoute()
				}
			}
		}
	}()

	// If network is started, default might (in libtelio case will)
	// be destroyed, therefore it's safe just to flush it here
	if netw.isVpnSet {
		if err := netw.router.Flush(); err != nil {
			log.Warn(err)
		}
	}

	if err = netw.mesh.Enable(self, privateKey); err != nil {
		// only a tunnel shared with the VPN can be closed by meshnet
		if netw.isVpnSet && netw.meshSharesVPNTunnel() && !netw.vpnet.IsActive() {
			netw.isVpnSet = false // prevents already connected error
			return meshnet.ErrTunnelClosed
		}
		return fmt.Errorf("enabling meshnet: %w", err)
	}

	if netw.isVpnSet {
		if err = netw.addDefaultRoute(); err != nil {
			return err
		}
	}

	if err = netw.policyRouter.SetupRoutingRules(
		netw.enableLocalTraffic,
		netw.lanDiscovery,
		netw.allowlist.Subnets,
	); err != nil {
		return fmt.Errorf("setting routing rules: %w", err)
	}
	routingRulesSet = true

	// add routes for new peers and remove for the old ones
	netw.publisher.Publish("adding mesh route")
	if err := netw.peerRouter.Add(routes.Route{
		Subnet:  internal.MeshSubnet,
		Device:  netw.mesh.Tun().Interface(),
		TableID: netw.policyRouter.TableID(),
	}); err != nil {
		return fmt.Errorf(
			"creating default mesh route: %w",
			err,
		)
	}

	// setup DS route if Connected to Dedicated server
	if netw.isVpnSet && netw.lastServer.DedicatedServer {
		netw.setupDedicatedServerRoute()
	}

	err = netw.refresh(cfg)
	if err != nil {
		return err
	}

	if err := netw.ipForwardSetter.Set(); err != nil {
		return fmt.Errorf("IP forwarding setting: %w", err)
	}
	// configure firewall
	newCfg := netw.fwConfig.CopyWith(
		firewall.WithMeshnetInfo(firewall.NewMeshInfo(netw.cfg, netw.mesh.Tun().Interface().Name)),
	)
	// If nordlynx was used as vpnet, the interface will change IP, we refresh it here
	if netw.isVpnSet {
		if tunnelIP, ok := netw.vpnet.Tun().IP(); ok {
			newCfg = newCfg.CopyWith(
				firewall.WithTunnelIP(tunnelIP),
			)
		}
	}

	if !netw.fwConfig.HasSimilarMeshInfo(&newCfg) {
		if err := netw.configureFirewall(newCfg); err != nil {
			return fmt.Errorf("configure firewall for set meshnet: %w", err)
		}
	}

	netw.isMeshnetSet = true
	netw.lastPrivateKey = privateKey

	return nil
}

func (netw *Combined) refresh(cfg mesh.MachineMap) error {
	if err := netw.dnsHostSetter.UnsetHosts(); err != nil {
		log.Warn(err)
	}

	if err := netw.mesh.Refresh(cfg); err != nil {
		return fmt.Errorf("refreshing mesh: %w", err)
	}
	netw.cfg = cfg

	// TODO (LVPN-4031): detect which peer we are connected (if connected)
	// to and check if maybe allowLocalAccess permission has changed and
	// if so, change routing to route to local LAN

	var hostName string
	var domainNames []string

	//nolint:staticcheck
	if cfg.Machine.Nickname != "" {
		hostName = cfg.Machine.Nickname
		domainNames = []string{
			cfg.Machine.Nickname + ".nord",
			cfg.Machine.Hostname,
			strings.TrimSuffix(cfg.Machine.Hostname, ".nord"),
		}
	} else {
		hostName = cfg.Machine.Hostname
		domainNames = []string{strings.TrimSuffix(cfg.Machine.Hostname, ".nord")}
	}

	hosts := dns.Hosts{dns.Host{
		IP:          cfg.Machine.Address, //nolint:staticcheck
		FQDN:        hostName,
		DomainNames: domainNames,
	}}
	hosts = append(hosts, getHostsFromConfig(cfg.Peers)...)
	netw.publisher.Publish("updating mesh dns")
	if err := netw.dnsHostSetter.SetHosts(hosts); err != nil {
		return err
	}

	netw.publisher.Publish("refreshing mesh")
	return nil
}

func (netw *Combined) UnSetMesh() error {
	netw.mu.Lock()
	defer netw.mu.Unlock()
	// clear this flag only when user turns mesh off, cannot do that in internal func
	// because it is used during refresh, and during refresh we need to know what
	// was set before i.e. during mesh peer connect
	netw.enableLocalTraffic = true
	if err := netw.unSetMesh(); err != nil {
		return fmt.Errorf("unsetting meshnet: %w", err)
	}

	if err := netw.ipForwardSetter.Unset(); err != nil {
		return fmt.Errorf("IP forwarding unset: %w", err)
	}

	return nil
}

func (netw *Combined) unSetMesh() error {
	if !netw.isMeshnetSet {
		return ErrMeshNotActive
	}
	if err := netw.dnsHostSetter.UnsetHosts(); err != nil {
		return fmt.Errorf("unsetting hosts: %w", err)
	}

	newCfg := netw.fwConfig.CopyWith(
		firewall.WithMeshnetInfo(nil),
	)
	if err := netw.configureFirewall(newCfg); err != nil {
		return fmt.Errorf("configure firewall for set meshnet: %w", err)
	}

	if !netw.isVpnSet {
		if err := netw.policyRouter.CleanupRouting(); err != nil {
			return fmt.Errorf(
				"cleaning up routing: %w",
				err,
			)
		}
	}

	if err := netw.peerRouter.Flush(); err != nil {
		log.Warn("clearing peer routes:", err)
	}

	// If network is started, default might (in libtelio case will)
	// be destroyed, therefore it's safe just to flush it here
	if netw.isVpnSet {
		if err := netw.router.Flush(); err != nil {
			log.Warn(err)
		}
	}

	disableErr := netw.mesh.Disable()
	if disableErr != nil {
		disableErr = fmt.Errorf("disabling the meshnet: %w", disableErr)
	}

	if netw.isVpnSet {
		if err := netw.addDefaultRoute(); err != nil {
			return errors.Join(disableErr, err)
		}

		// meshnet interface config sticks for the entire lifetime
		// of the connection so we have to keep the dedicated server
		// route
		if netw.lastServer.DedicatedServer {
			netw.setupDedicatedServerRoute()
		}
	}

	if disableErr != nil {
		return disableErr
	}

	netw.isMeshnetSet = false
	return nil
}

func (netw *Combined) StatusMap() (map[string]string, error) {
	netw.mu.Lock()
	defer netw.mu.Unlock()
	return netw.mesh.StatusMap()
}

func (netw *Combined) PermitFileshare() error {
	netw.mu.Lock()
	defer netw.mu.Unlock()
	return netw.configureFileshareAccess(false)
}

func (netw *Combined) ForbidFileshare() error {
	netw.mu.Lock()
	defer netw.mu.Unlock()

	return netw.configureFileshareAccess(true)
}

func (netw *Combined) configureFileshareAccess(block bool) error {
	if !netw.isMeshnetSet {
		return nil
	}

	if netw.fwConfig.BlockFileshare == block {
		return nil
	}

	cfg := netw.fwConfig.CopyWith(
		firewall.WithBlockFileshare(block),
	)
	return netw.configureFirewall(cfg)
}

func getHostsFromConfig(peers mesh.MachinePeers) dns.Hosts {
	hosts := make(dns.Hosts, 0, len(peers))
	for _, peer := range peers {
		if peer.Address.IsValid() {
			var hostName string
			var domainNames []string

			if peer.Nickname != "" {
				hostName = peer.Nickname
				domainNames = []string{
					peer.Nickname + ".nord",
					peer.Hostname,
					strings.TrimSuffix(peer.Hostname, ".nord"),
				}
			} else {
				hostName = peer.Hostname
				domainNames = []string{strings.TrimSuffix(peer.Hostname, ".nord")}
			}

			hosts = append(hosts, dns.Host{
				IP:          peer.Address,
				FQDN:        hostName,
				DomainNames: domainNames,
			})
		}
	}
	return hosts
}

func (netw *Combined) SetLanDiscovery(enabled bool) {
	netw.mu.Lock()
	defer netw.mu.Unlock()

	if err := netw.setLanDiscovery(enabled); err != nil {
		log.Error("setting lan discovery failed:", err)
	}
}

func (netw *Combined) setLanDiscovery(enabled bool) error {
	netw.lanDiscovery = enabled

	// if routing rules were set - they will be adjusted as needed
	if netw.isMeshnetSet || netw.isVpnSet {
		if err := netw.policyRouter.SetupRoutingRules(
			netw.enableLocalTraffic,
			netw.lanDiscovery,
			netw.allowlist.Subnets,
		); err != nil {
			return fmt.Errorf("failed to set routing rules up after enabling lan discovery: %w", err)
		}
	}
	return nil
}

func (netw *Combined) GetConnectionParameters() (vpn.ServerData, bool) {
	netw.mu.Lock()
	defer netw.mu.Unlock()

	return netw.vpnet.GetConnectionParameters()
}

// SetARPIgnore sets arp ignore to the desired value if VPN connection is active. Networker will set arp ignore
// accordingly upon subsequent connections. Setting arp ignore to value previously configured is a noop.
func (netw *Combined) SetARPIgnore(ignoreARP bool) error {
	netw.mu.Lock()
	defer netw.mu.Unlock()
	return netw.setARPIgnore(ignoreARP)
}

func (netw *Combined) setARPIgnore(ignoreARP bool) error {
	if !netw.isConnectedToVPN() {
		netw.ignoreARP = ignoreARP
		return nil
	}

	if ignoreARP {
		if err := netw.arpIgnoreSetter.Set(); err != nil {
			return fmt.Errorf("setting arp ignore: %w", err)
		}
	} else {
		if err := netw.arpIgnoreSetter.Unset(); err != nil {
			return fmt.Errorf("unsetting arp ignore: %w", err)
		}
	}

	netw.ignoreARP = ignoreARP

	return nil
}

// CancelConnecting - cancels the current running connection to VPN.
// If there is no connection taking place now, then this has no effect and the error is ignored
// Not thread safe, because it must be executed while netw.mu is locked from Start.
func (netw *Combined) CancelConnecting(reason error) bool {
	return internal.TrySendTimeout(netw.cancelConnectingCh, reason, 1*time.Millisecond)
}
