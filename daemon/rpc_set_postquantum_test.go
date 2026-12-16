package daemon

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/NordSecurity/nordvpn-linux/config"
	"github.com/NordSecurity/nordvpn-linux/core"
	"github.com/NordSecurity/nordvpn-linux/daemon/events"
	"github.com/NordSecurity/nordvpn-linux/daemon/pb"
	"github.com/NordSecurity/nordvpn-linux/daemon/serverpicker"
	"github.com/NordSecurity/nordvpn-linux/daemon/state"
	mevents "github.com/NordSecurity/nordvpn-linux/events"
	"github.com/NordSecurity/nordvpn-linux/internal"
	"github.com/NordSecurity/nordvpn-linux/test/mock/networker"
	"github.com/stretchr/testify/assert"
)

type mockPostquantumVpnConfigManager struct {
	c config.Config
}

func (*mockPostquantumVpnConfigManager) SaveWith(f config.SaveFunc) error {
	return nil
}

func (m *mockPostquantumVpnConfigManager) Load(c *config.Config) error {
	c.Mesh = m.c.Mesh
	c.AutoConnect = m.c.AutoConnect
	c.AutoConnectData = m.c.AutoConnectData
	c.VPNProtocol = m.c.VPNProtocol
	return nil
}

func (*mockPostquantumVpnConfigManager) Reset(bool, bool) error {
	return nil
}

func TestSetPostquantumVpn(t *testing.T) {
	mockConfigManager := mockPostquantumVpnConfigManager{c: config.Config{}}

	mockPublisherSubscriber := events.MockPublisherSubscriber[mevents.VPNProtocolPair]{}
	mockEvents := events.Events{Settings: &events.SettingsEvents{VPNProtocol: &mockPublisherSubscriber}}
	mockNetworker := networker.Mock{}

	r := RPC{
		cm:     &mockConfigManager,
		events: &mockEvents,
		netw:   &mockNetworker,
	}

	successPayload := pb.Payload{
		Type: internal.CodeSuccess,
		Data: []string{strconv.FormatBool(false)},
	}

	successWithVPNPayload := pb.Payload{
		Type: internal.CodeSuccess,
		Data: []string{strconv.FormatBool(true)},
	}

	conflictMeshPayload := pb.Payload{
		Type: internal.CodePqAndMeshnetSimultaneously,
	}

	conflictUnknownProtocolPayload := pb.Payload{
		Type: internal.CodePqWithoutNordlynx,
		Data: []string{"VPN_PROTOCOL_UNSPECIFIED"},
	}

	conflictOpenVPNProtocolPayload := pb.Payload{
		Type: internal.CodePqWithoutNordlynx,
		Data: []string{"OpenVPN (UDP)"},
	}

	conflictNordWhisperPayload := pb.Payload{
		Type: internal.CodePqWithoutNordlynx,
		Data: []string{"NordWhisper"},
	}

	conflictDedicatedServerPayload := pb.Payload{
		Type: internal.CodeDedicatedServersPq,
	}

	tests := []struct {
		testName               string
		pq                     bool
		meshnet                bool
		vpnActive              bool
		vpnProtocol            config.VPNProtocol
		autoconnect            bool
		autoconnectTargetGroup config.ServerGroup
		connectedServerGroup   config.ServerGroup
		paused                 bool
		payload                *pb.Payload
		eventPublished         bool
	}{
		{
			testName:       "pq off mesh is off protocol unknown",
			pq:             false,
			meshnet:        false,
			vpnActive:      false,
			vpnProtocol:    config.VPNProtocol_VPN_PROTOCOL_UNSPECIFIED,
			payload:        &conflictUnknownProtocolPayload,
			eventPublished: false,
		},
		{
			testName:       "pq off mesh is off protocol nlx",
			pq:             false,
			meshnet:        false,
			vpnActive:      false,
			vpnProtocol:    config.VPNProtocol_VPN_PROTOCOL_NORDLYNX,
			payload:        &successPayload,
			eventPublished: true,
		},
		{
			testName:       "pq on mesh is off protocol unknown",
			pq:             true,
			meshnet:        false,
			vpnActive:      false,
			vpnProtocol:    config.VPNProtocol_VPN_PROTOCOL_UNSPECIFIED,
			payload:        &conflictUnknownProtocolPayload,
			eventPublished: false,
		},
		{
			testName:       "pq on mesh is off protocol nlx",
			pq:             true,
			meshnet:        false,
			vpnActive:      false,
			vpnProtocol:    config.VPNProtocol_VPN_PROTOCOL_NORDLYNX,
			payload:        &successPayload,
			eventPublished: true,
		},
		{
			testName:       "pq on mesh is on",
			pq:             true,
			meshnet:        true,
			vpnActive:      false,
			payload:        &conflictMeshPayload,
			eventPublished: false,
		},
		{
			testName:       "pq off mesh is off protocol nlx vpn on",
			pq:             false,
			meshnet:        false,
			vpnActive:      true,
			vpnProtocol:    config.VPNProtocol_VPN_PROTOCOL_NORDLYNX,
			payload:        &successWithVPNPayload,
			eventPublished: true,
		},
		{
			testName:       "pq on mesh is off protocol openvpn",
			pq:             true,
			meshnet:        false,
			vpnActive:      false,
			vpnProtocol:    config.VPNProtocol_VPN_PROTOCOL_OPENVPN_UDP,
			payload:        &conflictOpenVPNProtocolPayload,
			eventPublished: false,
		},
		{
			testName:       "pq on mesh is off protocol nordwhisper",
			pq:             true,
			meshnet:        false,
			vpnActive:      false,
			vpnProtocol:    config.VPNProtocol_VPN_PROTOCOL_NORDWHISPER,
			payload:        &conflictNordWhisperPayload,
			eventPublished: false,
		},
		{
			testName:               "pq is off autoconnect target is a dedicated server",
			pq:                     true,
			meshnet:                false,
			vpnActive:              false,
			autoconnect:            true,
			autoconnectTargetGroup: config.ServerGroup_DEDICATED_SERVER,
			vpnProtocol:            config.VPNProtocol_VPN_PROTOCOL_NORDLYNX,
			payload:                &conflictDedicatedServerPayload,
		},
		{
			testName:             "pq on while connected to a dedicated server",
			pq:                   true,
			vpnActive:            true,
			connectedServerGroup: config.ServerGroup_DEDICATED_SERVER,
			vpnProtocol:          config.VPNProtocol_VPN_PROTOCOL_NORDLYNX,
			payload:              &conflictDedicatedServerPayload,
		},
		{
			testName:             "pq on while paused on a dedicated server",
			pq:                   true,
			paused:               true,
			connectedServerGroup: config.ServerGroup_DEDICATED_SERVER,
			vpnProtocol:          config.VPNProtocol_VPN_PROTOCOL_NORDLYNX,
			payload:              &conflictDedicatedServerPayload,
		},
		{
			testName:             "pq on after disconnecting from a dedicated server",
			pq:                   true,
			connectedServerGroup: config.ServerGroup_DEDICATED_SERVER,
			vpnProtocol:          config.VPNProtocol_VPN_PROTOCOL_NORDLYNX,
			payload:              &successPayload,
			eventPublished:       true,
		},
		{
			testName:             "pq on while connected to a standard server",
			pq:                   true,
			vpnActive:            true,
			connectedServerGroup: config.ServerGroup_STANDARD_VPN_SERVERS,
			vpnProtocol:          config.VPNProtocol_VPN_PROTOCOL_NORDLYNX,
			payload:              &successWithVPNPayload,
			eventPublished:       true,
		},
	}

	for _, test := range tests {
		t.Run(test.testName, func(t *testing.T) {
			mockConfigManager.c.Mesh = test.meshnet
			mockConfigManager.c.VPNProtocol = test.vpnProtocol
			mockConfigManager.c.AutoConnect = test.autoconnect
			mockConfigManager.c.AutoConnectData.Group = test.autoconnectTargetGroup
			mockConfigManager.c.AutoConnectData.PostquantumVpn = !test.pq

			mockNetworker.ConnectRetries = 0
			mockNetworker.VpnActive = test.vpnActive

			r.lastServerSelection = serverpicker.ServerSelection{}
			if test.connectedServerGroup != config.ServerGroup_UNDEFINED {
				server := core.Server{Groups: core.Groups{{ID: test.connectedServerGroup}}}
				r.lastServerSelection.Server = &server
			}
			r.connectionInfo = state.NewConnectionInfo()
			if test.paused {
				r.connectionInfo.Pause(time.Now(), time.Minute)
			}

			req := pb.SetGenericRequest{Enabled: test.pq}
			resp, err := r.SetPostQuantum(context.Background(), &req)

			assert.NoError(t, err)
			assert.Equal(t, test.payload, resp)
			assert.Equal(t, test.eventPublished, mockPublisherSubscriber.EventPublished)
			mockPublisherSubscriber.EventPublished = false
		})
	}
}
