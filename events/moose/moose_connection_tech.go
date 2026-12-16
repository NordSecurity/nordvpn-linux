//go:build moose

package moose

import (
	"errors"
	"fmt"

	"github.com/NordSecurity/nordvpn-linux/config"
	"github.com/NordSecurity/nordvpn-linux/events"
)

var errUnknownVPNProtocol = errors.New("unknown vpn protocol")

// isVPNConnected reports whether a VPN tunnel is up. connectedVPNProtocol is set only on a
// successful VPN connect and cleared on disconnect.
func (s *Subscriber) isVPNConnected() bool {
	return s.connectedVPNProtocolPair.Protocol != config.VPNProtocol_VPN_PROTOCOL_UNSPECIFIED
}

// initVPNProtocol reports the configured VPN protocol on Init. Called with s.mux held.
func (s *Subscriber) initVPNProtocol(cfg config.Config) error {
	if cfg.VPNProtocol == config.VPNProtocol_VPN_PROTOCOL_UNSPECIFIED {
		return fmt.Errorf("setting moose vpn protocol: %w", errUnknownVPNProtocol)
	}
	s.configuredVPNProtocolPair = events.VPNProtocolPair{Protocol: cfg.VPNProtocol, IsPostQuantum: cfg.AutoConnectData.PostquantumVpn}
	if err := s.response(s.mooseFuncs.setProtocolUserPreference(connectionProtocolToInternalType(cfg.VPNProtocol))); err != nil {
		return fmt.Errorf("setting moose protocol: %w", err)
	}
	if err := s.response(s.mooseFuncs.setTechnologyUserPreference(connectionTechnologyToInternalType(cfg.VPNProtocol, cfg.AutoConnectData.PostquantumVpn))); err != nil {
		return fmt.Errorf("setting moose technology: %w", err)
	}
	if err := s.response(s.mooseFuncs.setUserPrefPostquantum(cfg.AutoConnectData.PostquantumVpn)); err != nil {
		return fmt.Errorf("setting post-quantum VPN preference (enabled=%v): %w", cfg.AutoConnectData.PostquantumVpn, err)
	}
	effective := s.configuredVPNProtocolPair
	if s.isVPNConnected() {
		effective = s.connectedVPNProtocolPair
	}
	if err := s.reportEffectiveConnection(effective); err != nil {
		return fmt.Errorf("setting moose connection state: %w", err)
	}
	return nil
}

// NotifyVPNProtocol reports the VPN protocol as separate moose technology and protocol values.
func (s *Subscriber) NotifyVPNProtocol(data events.VPNProtocolPair) error {
	if data.Protocol == config.VPNProtocol_VPN_PROTOCOL_UNSPECIFIED {
		return errUnknownVPNProtocol
	}

	s.mux.Lock()
	defer s.mux.Unlock()

	s.configuredVPNProtocolPair = data
	if err := s.response(s.mooseFuncs.setTechnologyUserPreference(connectionTechnologyToInternalType(data.Protocol, data.IsPostQuantum))); err != nil {
		return fmt.Errorf("setting technology user preference (%v) pq (%v): %w", data.Protocol, data.IsPostQuantum, err)
	}
	if err := s.response(s.mooseFuncs.setProtocolUserPreference(connectionProtocolToInternalType(data.Protocol))); err != nil {
		return fmt.Errorf("setting protocol user preference (%v): %w", data.Protocol, err)
	}
	if err := s.response(s.mooseFuncs.setUserPrefPostquantum(data.IsPostQuantum)); err != nil {
		return fmt.Errorf("setting post-quantum VPN preference (enabled=%v): %w", data.IsPostQuantum, err)
	}
	if s.isVPNConnected() {
		// while connected the change takes effect on the next connect or on disconnect
		return nil
	}
	if err := s.reportEffectiveConnection(s.configuredVPNProtocolPair); err != nil {
		return fmt.Errorf("setting vpn protocol current state (%v): %w", data.Protocol, err)
	}
	return nil
}

// reportEffectiveConnection sets current state of technology/protocol.
func (s *Subscriber) reportEffectiveConnection(vpnProtocolPair events.VPNProtocolPair) error {
	if vpnProtocolPair.Protocol == config.VPNProtocol_VPN_PROTOCOL_UNSPECIFIED {
		return nil
	}

	var errs []error
	if err := s.response(s.mooseFuncs.setTechnologyCurrentState(connectionTechnologyToInternalType(vpnProtocolPair.Protocol, vpnProtocolPair.IsPostQuantum))); err != nil {
		errs = append(errs, fmt.Errorf("setting technology current state (%v) pq (%v): %w", vpnProtocolPair.Protocol, vpnProtocolPair.IsPostQuantum, err))
	}
	if err := s.response(s.mooseFuncs.setProtocolCurrentState(connectionProtocolToInternalType(vpnProtocolPair.Protocol))); err != nil {
		errs = append(errs, fmt.Errorf("setting protocol current state (%v): %w", vpnProtocolPair.Protocol, err))
	}
	return errors.Join(errs...)
}
