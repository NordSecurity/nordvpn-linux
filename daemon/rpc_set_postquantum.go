package daemon

import (
	"context"
	"strconv"

	"github.com/NordSecurity/nordvpn-linux/config"
	"github.com/NordSecurity/nordvpn-linux/core"
	"github.com/NordSecurity/nordvpn-linux/daemon/pb"
	"github.com/NordSecurity/nordvpn-linux/events"
	"github.com/NordSecurity/nordvpn-linux/internal"
	"github.com/NordSecurity/nordvpn-linux/log"
)

func (r *RPC) SetPostQuantum(ctx context.Context, in *pb.SetGenericRequest) (*pb.Payload, error) {
	var cfg config.Config
	if err := r.cm.Load(&cfg); err != nil {
		log.Error(err)
	}

	if cfg.AutoConnectData.PostquantumVpn == in.GetEnabled() {
		return &pb.Payload{Type: internal.CodeNothingToDo}, nil
	}

	if cfg.Mesh && in.GetEnabled() {
		return &pb.Payload{Type: internal.CodePqAndMeshnetSimultaneously}, nil
	}

	if in.GetEnabled() && cfg.AutoConnect && cfg.AutoConnectData.Group == config.ServerGroup_DEDICATED_SERVER {
		return &pb.Payload{Type: internal.CodeDedicatedServersPq}, nil
	}

	if in.GetEnabled() && r.isConnectedToDedicatedServer() {
		return &pb.Payload{Type: internal.CodeDedicatedServersPq}, nil
	}

	if !cfg.VPNProtocol.IsNordLynx() {
		return &pb.Payload{Type: internal.CodePqWithoutNordlynx,
			Data: []string{cfg.VPNProtocol.DisplayName()}}, nil
	}

	if err := r.cm.SaveWith(func(c config.Config) config.Config {
		c.AutoConnectData.PostquantumVpn = in.GetEnabled()
		return c
	}); err != nil {
		log.Error(err)
		return &pb.Payload{
			Type: internal.CodeConfigError,
		}, nil
	}

	r.events.Settings.VPNProtocol.Publish(events.VPNProtocolPair{Protocol: cfg.VPNProtocol, IsPostQuantum: in.GetEnabled()})

	return &pb.Payload{
		Type: internal.CodeSuccess,
		Data: []string{strconv.FormatBool(r.netw.IsVPNActive())},
	}, nil
}

// isConnectedToDedicatedServer is true when connected to a Dedicated Server, or paused on one
func (r *RPC) isConnectedToDedicatedServer() bool {
	server := r.lastServerSelection.Server
	if server == nil || !core.IsServerDedicated(*server) {
		return false
	}
	return r.netw.IsVPNActive() || r.connectionInfo.IsPaused()
}
