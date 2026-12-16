package daemon

import (
	"context"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/NordSecurity/nordvpn-linux/config"
	"github.com/NordSecurity/nordvpn-linux/daemon/pb"
	"github.com/NordSecurity/nordvpn-linux/daemon/serverpicker"
	"github.com/NordSecurity/nordvpn-linux/daemon/state"
	"github.com/NordSecurity/nordvpn-linux/daemon/state/types"
	"github.com/NordSecurity/nordvpn-linux/events"
	"github.com/NordSecurity/nordvpn-linux/internal"
	"github.com/NordSecurity/nordvpn-linux/test/category"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/peer"
)

const (
	testIP            = "192.168.13.37"
	testUID           = 42
	testServerName    = "test server"
	testCountry       = "test country"
	testCity          = "test city"
	testCountryCode   = "XX"
	testServerDefault = "server1337"
)

var (
	testServerGroup      = config.ServerGroup_ONION_OVER_VPN
	testConnectionParams = serverpicker.ServerParameters{
		ServerName:  testServerName,
		Country:     testCountry,
		City:        testCity,
		Group:       testServerGroup,
		CountryCode: testCountryCode,
	}
)

type testSetup struct {
	srv        *testStateServer
	stateChan  chan any
	stopChan   chan struct{}
	cancel     context.CancelFunc
	connParams *RequestedConnParamsStorage
}

func setupTest(t *testing.T) *testSetup {
	t.Helper()

	stateChan := make(chan any)
	stopChan := make(chan struct{})

	var wg sync.WaitGroup
	wg.Add(1)

	ctx, cancel := context.WithCancel(context.Background())
	srv := &testStateServer{
		ctx:    ctx,
		wg:     &wg,
		states: make([]*pb.AppState, 0),
	}

	connParams := &RequestedConnParamsStorage{}
	connParams.Set(
		pb.ConnectionSource_MANUAL,
		testConnectionParams,
	)

	return &testSetup{
		srv:        srv,
		stateChan:  stateChan,
		stopChan:   stopChan,
		cancel:     cancel,
		connParams: connParams,
	}
}

func verifyConnectionStatus(t *testing.T, expected types.ConnectionStatus, actual *pb.StatusResponse) {
	t.Helper()
	assert.Equal(t, expected.State, actual.State)
	assert.Equal(t, expected.VPNProtocol, actual.VpnProtocol)
	assert.Equal(t, expected.IP.String(), actual.Ip)
	assert.Equal(t, expected.Name, actual.Name)
}

func verifyConnectionParameters(t *testing.T, params *pb.ConnectionParameters) {
	t.Helper()
	require.NotNil(t, params)
	assert.Equal(t, testServerName, params.ServerName)
	assert.Equal(t, pb.ConnectionSource_MANUAL, params.Source)
	assert.Equal(t, testCountry, params.Country)
	assert.Equal(t, testCity, params.City)
	assert.Equal(t, testServerGroup, params.Group)
	assert.Equal(t, testCountryCode, params.CountryCode)
}

type testStateServer struct {
	pb.Daemon_SubscribeToStateChangesServer
	ctx    context.Context
	wg     *sync.WaitGroup
	states []*pb.AppState
}

func (s *testStateServer) Send(state *pb.AppState) error {
	s.states = append(s.states, state)
	s.wg.Done()
	return nil
}

func (s *testStateServer) Context() context.Context {
	return s.ctx
}

// recordingStateServer hands every state sent to the subscriber over to the test
type recordingStateServer struct {
	pb.Daemon_SubscribeToStateChangesServer
	ctx  context.Context
	sent chan *pb.AppState
}

func (s *recordingStateServer) Send(state *pb.AppState) error {
	s.sent <- state
	return nil
}

func (s *recordingStateServer) Context() context.Context {
	return s.ctx
}

// nextSentState waits for the next state sent to the subscriber
func nextSentState(t *testing.T, srv *recordingStateServer) *pb.AppState {
	t.Helper()

	select {
	case sentState := <-srv.sent:
		return sentState
	case <-time.After(time.Second):
		require.FailNow(t, "the subscriber was not sent the next state")
		return nil
	}
}

func TestConfigToProtobuf_ECH(t *testing.T) {
	category.Set(t, category.Unit)

	newCfg := func() *config.Config {
		return &config.Config{
			UsersData: &config.UsersData{
				NotifyOff: config.UidBoolMap{},
				TrayOff:   config.UidBoolMap{},
			},
		}
	}

	t.Run("defaults to enabled when unset", func(t *testing.T) {
		settings := configToProtobuf(newCfg(), testUID)
		assert.True(t, settings.Ech)
	})

	t.Run("reflects explicit disable", func(t *testing.T) {
		cfg := newCfg()
		cfg.AutoConnectData.ECH.Set(false)
		settings := configToProtobuf(cfg, testUID)
		assert.False(t, settings.Ech)
	})

	t.Run("reflects explicit enable", func(t *testing.T) {
		cfg := newCfg()
		cfg.AutoConnectData.ECH.Set(true)
		settings := configToProtobuf(cfg, testUID)
		assert.True(t, settings.Ech)
	})
}

func TestSubscribeToStateChanges_NoPeerContext(t *testing.T) {
	category.Set(t, category.Unit)

	var wg sync.WaitGroup
	wg.Add(1)
	ctx := t.Context()
	srv := &testStateServer{ctx: ctx, wg: &wg, states: make([]*pb.AppState, 0)}

	r := testRPC()
	err := r.SubscribeToStateChanges(&pb.Empty{}, srv)

	wg.Wait()

	assert.NoError(t, err)
	require.Len(t, srv.states, 1)
	assert.Equal(t, pb.AppStateError_FAILED_TO_GET_UID, srv.states[0].GetError())
}

func TestSubscribeToStateChanges_SubscriberAfterVersionCheckGetsVersionHealth(t *testing.T) {
	category.Set(t, category.Unit)

	r := testRPC()
	r.statePublisher = state.NewState()
	r.statePublisher.SetVersionHealth(&pb.VersionHealthStatus{StatusCode: int32(internal.CodeOutdated)})

	peerCtx := peer.NewContext(t.Context(), &peer.Peer{
		AuthInfo: internal.UcredAuth{Pid: 1, Uid: testUID, Gid: testUID},
	})
	ctx, cancel := context.WithCancel(peerCtx)
	defer cancel()
	srv := &recordingStateServer{ctx: ctx, sent: make(chan *pb.AppState, 8)}

	subscribeErr := make(chan error, 1)
	go func() {
		subscribeErr <- r.SubscribeToStateChanges(&pb.Empty{}, srv)
	}()

	firstState := nextSentState(t, srv)
	secondState := nextSentState(t, srv)
	cancel()
	require.NoError(t, <-subscribeErr)

	assert.NotNil(t, firstState.GetConnectionStatus(), "the connection status comes first")
	require.NotNil(t, secondState.GetVersionHealth(), "the version health comes second")
	assert.Equal(t, int32(internal.CodeOutdated), secondState.GetVersionHealth().StatusCode)
	assert.Empty(t, srv.sent, "nothing else is sent to a new subscriber")
}

// TestRpcState_HandleDataConnectChangedEvents tests the functionality of statusStream function
// in handling DataConnectChangeNotif events. It verifies that:
//   - When connection state is DISCONNECTED, no connection parameters shall be provided in the app state
//   - When connection state is CONNECTED, all connection parameters shall be provided in the app state
func TestRpcState_HandleDataConnectChangedEvents(t *testing.T) {
	category.Set(t, category.Unit)

	tests := []struct {
		name                     string
		connectionStatus         types.ConnectionStatus
		connectionParamsProvided bool
	}{
		{
			name: "when disconnected connection parameters shall not be provided",
			connectionStatus: types.ConnectionStatus{
				State:       pb.ConnectionState_DISCONNECTED,
				VPNProtocol: config.VPNProtocol_VPN_PROTOCOL_NORDLYNX,
				IP:          netip.MustParseAddr(testIP),
				Name:        testServerDefault,
			},
			connectionParamsProvided: false,
		},
		{
			name: "when connected connection parameters shall be provided",
			connectionStatus: types.ConnectionStatus{
				State:       pb.ConnectionState_CONNECTED,
				VPNProtocol: config.VPNProtocol_VPN_PROTOCOL_NORDLYNX,
				IP:          netip.MustParseAddr(testIP),
				Name:        testServerDefault,
			},
			connectionParamsProvided: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := setupTest(t)

			go statusStream(ts.stateChan, ts.stopChan, testUID, ts.srv, ts.connParams)

			ts.stateChan <- events.DataConnectChangeNotif{
				Status: tt.connectionStatus,
			}

			ts.srv.wg.Wait()

			require.Len(t, ts.srv.states, 1)
			status := ts.srv.states[0].GetConnectionStatus()
			require.NotNil(t, status)

			verifyConnectionStatus(t, tt.connectionStatus, status)

			if tt.connectionParamsProvided {
				verifyConnectionParameters(t, status.Parameters)
			} else {
				require.Nil(t, status.Parameters)
			}
		})
	}
}

// TestRpcState_PauseEvents tests the handling of the pb.PauseEvent
func TestRpcState_HandlePauseEvents(t *testing.T) {
	category.Set(t, category.Unit)

	t.Run("pause event reconnect failure", func(t *testing.T) {
		ts := setupTest(t)

		go statusStream(ts.stateChan, ts.stopChan, testUID, ts.srv, ts.connParams)

		ts.stateChan <- &pb.PauseEvent{Type: pb.PauseEventType_RECONNECT_FAILED}

		ts.srv.wg.Wait()

		require.Len(t, ts.srv.states, 1)
		status := ts.srv.states[0].GetPauseEvent()
		require.NotNil(t, status)
		require.Equal(t, pb.PauseEventType_RECONNECT_FAILED, status.Type)
	})
}

func TestRpcState_PreliminaryGroupAttachedToConnectingStatus(t *testing.T) {
	category.Set(t, category.Unit)

	tests := []struct {
		name          string
		prelimGroup   config.ServerGroup
		expectedGroup config.ServerGroup
	}{
		{
			name:          "specialty group is attached to connecting status",
			prelimGroup:   config.ServerGroup_DOUBLE_VPN,
			expectedGroup: config.ServerGroup_DOUBLE_VPN,
		},
		{
			name:          "undefined group when connecting by server name",
			prelimGroup:   config.ServerGroup_UNDEFINED,
			expectedGroup: config.ServerGroup_UNDEFINED,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ts := setupTest(t)
			ts.connParams.Set(
				pb.ConnectionSource_MANUAL,
				serverpicker.ServerParameters{Group: tt.prelimGroup},
			)

			go statusStream(ts.stateChan, ts.stopChan, testUID, ts.srv, ts.connParams)

			ts.stateChan <- events.DataConnectChangeNotif{
				Status: types.ConnectionStatus{
					State: pb.ConnectionState_CONNECTING,
					IP:    netip.MustParseAddr(testIP),
				},
			}

			ts.srv.wg.Wait()

			require.Len(t, ts.srv.states, 1)
			status := ts.srv.states[0].GetConnectionStatus()
			require.NotNil(t, status)
			assert.Equal(t, pb.ConnectionState_CONNECTING, status.State)
			require.NotNil(t, status.Parameters)
			assert.Empty(t, status.Parameters.ServerName)
			assert.Empty(t, status.Parameters.Country)
			assert.Empty(t, status.Parameters.City)
			assert.Equal(t, tt.expectedGroup, status.Parameters.Group)
		})
	}
}
