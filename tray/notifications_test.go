package tray

import (
	"errors"
	"fmt"
	"testing"

	"github.com/NordSecurity/nordvpn-linux/alert"
	"github.com/NordSecurity/nordvpn-linux/core"
	"github.com/NordSecurity/nordvpn-linux/daemon/pb"
	"github.com/NordSecurity/nordvpn-linux/internal"
	"github.com/NordSecurity/nordvpn-linux/test/category"
	mockalert "github.com/NordSecurity/nordvpn-linux/test/mock/alert"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGatedNotifierSuppressesUntilInitialSyncCompleted(t *testing.T) {
	category.Set(t, category.Unit)

	tests := []struct {
		name                 string
		initialSyncCompleted bool
		urgent               bool
		wantDelivered        bool
	}{
		{
			name:                 "normal alert suppressed before initial sync",
			initialSyncCompleted: false,
			urgent:               false,
			wantDelivered:        false,
		},
		{
			name:                 "urgent alert suppressed before initial sync",
			initialSyncCompleted: false,
			urgent:               true,
			wantDelivered:        false,
		},
		{
			name:                 "normal alert delivered after initial sync",
			initialSyncCompleted: true,
			urgent:               false,
			wantDelivered:        true,
		},
		{
			name:                 "urgent alert delivered after initial sync",
			initialSyncCompleted: true,
			urgent:               true,
			wantDelivered:        true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockalert.NotifierMock{}
			ready := tt.initialSyncCompleted
			g := &gatedNotifier{Notifier: mock, isReady: func() bool { return ready }}

			b := g.Alert("body")
			if tt.urgent {
				b = b.Urgent()
			}
			b.Show()

			if tt.wantDelivered {
				require.Len(t, mock.Alerts, 1)
				assert.Equal(t, "body", mock.Alerts[0].Body)
			} else {
				assert.Empty(t, mock.Alerts)
			}
		})
	}
}

func TestSessionLimitAlert_ReportsShowEventOnShow(t *testing.T) {
	category.Set(t, category.Unit)

	f := newTrayFixture(t)
	builder := f.instance.connectionResultAlert(&pb.Payload{Type: internal.CodeConnectionLimitReached})
	require.NotNil(t, builder)

	builder.Show()

	require.Len(t, f.client.uiEvents, 1)
	ev := f.client.uiEvents[0]
	assert.Equal(t, pb.UIEvent_TRAY, ev.FormReference)
	assert.Equal(t, pb.UIEvent_SESSION_LIMIT, ev.ItemName)
	assert.Equal(t, pb.UIEvent_SHOW, ev.ItemType)
	assert.Equal(t, pb.UIEvent_ITEM_VALUE_UNSPECIFIED, ev.ItemValue)
}

func TestSessionLimitAlert_OpensGuideOnActionAndReportsClickEvent(t *testing.T) {
	category.Set(t, category.Unit)

	f := newTrayFixture(t)

	builder := f.instance.connectionResultAlert(&pb.Payload{Type: internal.CodeConnectionLimitReached})
	require.NotNil(t, builder)

	builder.Show()
	require.Len(t, f.n.Alerts, 1)

	actions := f.n.Alerts[0].Actions
	require.Len(t, actions, 1)
	require.NotNil(t, actions[0].Callback)

	actions[0].Callback()

	assert.Equal(t, core.ConnectionLimitReachedGuideURL(core.TrayAppID), f.openedURI)

	require.Len(t, f.client.uiEvents, 2)
	ev := f.client.uiEvents[1]
	assert.Equal(t, pb.UIEvent_TRAY, ev.FormReference)
	assert.Equal(t, pb.UIEvent_SESSION_LIMIT, ev.ItemName)
	assert.Equal(t, pb.UIEvent_CLICK, ev.ItemType)
	assert.Equal(t, pb.UIEvent_ITEM_VALUE_LEARN_MORE, ev.ItemValue)
}

func TestContinueLoginInBrowserAlert(t *testing.T) {
	category.Set(t, category.Unit)

	const loginURL = "https://example.com/login?challenge=abc"
	bodyWithURL := fmt.Sprintf(loginPageNotOpenedWithURLMessage, loginURL)

	tests := []struct {
		name            string
		actionKey       string
		openErr         error
		wantFollowUpURL bool
	}{
		{
			name:            "open login page button opens the login URL",
			actionKey:       actionKeyOpenLoginPage,
			openErr:         nil,
			wantFollowUpURL: false,
		},
		{
			name:            "clicking the notification opens the login URL",
			actionKey:       "default",
			openErr:         nil,
			wantFollowUpURL: false,
		},
		{
			name:            "failure to open the login page shows the URL",
			actionKey:       actionKeyOpenLoginPage,
			openErr:         errors.New("no browser"),
			wantFollowUpURL: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newTrayFixture(t)
			var openedURI string
			f.instance.openURI = func(uri string) error {
				openedURI = uri
				return tt.openErr
			}

			f.instance.continueLoginInBrowserAlert(loginURL).Show()

			require.Len(t, f.n.Alerts, 1)
			loginAlert := f.n.Alerts[0]
			assert.Equal(t, loginPageNotOpenedMessage, loginAlert.Body)
			assert.Equal(t, bodyWithURL, loginAlert.BodyWithoutActions)
			assert.Equal(t, alert.UrgencyCritical, loginAlert.Urgency)

			require.Len(t, loginAlert.Actions, 2)
			actionsByKey := map[string]alert.Action{}
			for _, action := range loginAlert.Actions {
				actionsByKey[action.Key] = action
			}

			invokedAction, ok := actionsByKey[tt.actionKey]
			require.True(t, ok)
			require.NotNil(t, invokedAction.Callback)
			invokedAction.Callback()

			assert.Equal(t, loginURL, openedURI)
			if !tt.wantFollowUpURL {
				assert.Len(t, f.n.Alerts, 1, "no follow-up notification expected")
				return
			}
			require.Len(t, f.n.Alerts, 2)
			followUp := f.n.Alerts[1]
			assert.Equal(t, bodyWithURL, followUp.Body)
			assert.Equal(t, alert.UrgencyCritical, followUp.Urgency)
		})
	}
}
