package tray

import (
	"context"
	"testing"

	"github.com/NordSecurity/nordvpn-linux/cli"
	"github.com/NordSecurity/nordvpn-linux/daemon/pb"
	"github.com/NordSecurity/nordvpn-linux/internal"
	"github.com/NordSecurity/nordvpn-linux/test/category"
	"github.com/stretchr/testify/assert"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

// notLoggedInDaemonClient fails AccountInfo with the same error the daemon gives when nobody is logged in
type notLoggedInDaemonClient struct {
	pb.DaemonClient
}

func (notLoggedInDaemonClient) AccountInfo(
	context.Context,
	*pb.AccountRequest,
	...grpc.CallOption,
) (*pb.AccountResponse, error) {
	return nil, status.Error(codes.Unknown, internal.ErrNotLoggedIn.Error())
}

// unknownStatusCode is a status the tray has no handling for
const unknownStatusCode = 9999

func versionHealthState(statusCode int64) *pb.AppState {
	return &pb.AppState{State: &pb.AppState_VersionHealth{
		VersionHealth: &pb.VersionHealthStatus{StatusCode: int32(statusCode)},
	}}
}

// redrawRequested tells if the tray asked for the menu to be drawn again, and takes that request
func redrawRequested(ti *Instance) bool {
	select {
	case <-ti.renderChan:
		return true
	default:
		return false
	}
}

func TestVersionHealth_UpdateNoticeInMenu(t *testing.T) {
	category.Set(t, category.Unit)

	updateAvailable := cli.ErrUpdateAvailable.Error()
	daemonNotRunning := internal.ErrDaemonConnectionRefused.Error()

	tests := []struct {
		name            string
		events          func(ti *Instance)
		expectedMessage string
	}{
		{
			name: "notice survives the account check of a logged out user",
			events: func(ti *Instance) {
				ti.onDaemonStateEvent(versionHealthState(internal.CodeOutdated))
				ti.updateAccountInfo()
			},
			expectedMessage: updateAvailable,
		},
		{
			name: "notice returns when the daemon reconnects",
			events: func(ti *Instance) {
				ti.onDaemonStateEvent(versionHealthState(internal.CodeOutdated))
				ti.updateDaemonConnectionStatus(daemonNotRunning)
				ti.updateDaemonConnectionStatus("")
			},
			expectedMessage: updateAvailable,
		},
		{
			name: "notice does not hide a daemon error that is already there",
			events: func(ti *Instance) {
				ti.updateDaemonConnectionStatus(daemonNotRunning)
				ti.onDaemonStateEvent(versionHealthState(internal.CodeOutdated))
			},
			expectedMessage: daemonNotRunning,
		},
		{
			name: "up to date status clears the notice",
			events: func(ti *Instance) {
				ti.onDaemonStateEvent(versionHealthState(internal.CodeOutdated))
				ti.onDaemonStateEvent(versionHealthState(internal.CodeSuccess))
			},
			expectedMessage: "",
		},
		{
			name: "unknown status clears the notice",
			events: func(ti *Instance) {
				ti.onDaemonStateEvent(versionHealthState(internal.CodeOutdated))
				ti.onDaemonStateEvent(versionHealthState(unknownStatusCode))
			},
			expectedMessage: "",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ti := &Instance{client: notLoggedInDaemonClient{}, n: &mockNotifier{}}

			test.events(ti)

			assert.Equal(t, test.expectedMessage, ti.state.menuNotice())
		})
	}
}

func TestVersionHealth_MenuIsRedrawnOnlyWhenTheNoticeChanges(t *testing.T) {
	category.Set(t, category.Unit)

	// the steps run in order on one tray, each builds on the previous one
	steps := []struct {
		name           string
		statusCode     int64
		expectedRedraw bool
	}{
		{name: "newer version found", statusCode: internal.CodeOutdated, expectedRedraw: true},
		{name: "same status again", statusCode: internal.CodeOutdated, expectedRedraw: false},
		{name: "app was updated", statusCode: internal.CodeSuccess, expectedRedraw: true},
		{name: "still up to date", statusCode: internal.CodeSuccess, expectedRedraw: false},
	}

	ti := &Instance{client: notLoggedInDaemonClient{}, n: &mockNotifier{}, renderChan: make(chan struct{}, 1)}
	for _, step := range steps {
		ti.onDaemonStateEvent(versionHealthState(step.statusCode))

		assert.Equal(t, step.expectedRedraw, redrawRequested(ti), step.name)
	}
}
