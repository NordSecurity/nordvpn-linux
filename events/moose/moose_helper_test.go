//go:build moose

package moose

import (
	moose "moose/events"
	"testing"

	"github.com/NordSecurity/nordvpn-linux/config"
	"github.com/NordSecurity/nordvpn-linux/events"
	"github.com/NordSecurity/nordvpn-linux/test/category"
	"gotest.tools/v3/assert"
)

func TestIsAcceptedPaymentStatus(t *testing.T) {
	category.Set(t, category.Unit)
	for _, tt := range []struct {
		name   string
		status string
		valid  bool
	}{
		{name: "invalid status", valid: false, status: "invalid"},
		{name: "done status", valid: true, status: "done"},
		{name: "chargeback status", valid: true, status: "chargeback"},
		{name: "refunded status", valid: true, status: "refunded"},
		{name: "partially_refunded status", valid: true, status: "partially_refunded"},
		{name: "trial status", valid: true, status: "trial"},
		{name: "error status", valid: false, status: "error"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(
				t,
				tt.valid,
				isAcceptedPaymentStatus(tt.status),
			)
		})
	}
}

func TestAnalyticsConsentLevel(t *testing.T) {
	category.Set(t, category.Unit)

	cases := []struct {
		name  string
		input config.AnalyticsConsent
		want  moose.UserConsent
	}{
		{"granted", config.ConsentGranted, moose.UserConsentNonEssential},
		{"denied", config.ConsentDenied, moose.UserConsentEssential},
		{"undefined", config.ConsentUndefined, moose.UserConsentRejectAll},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.Equal(t, c.want, toAnalyticsConsentLevel(c.input))
		})
	}
}

func TestGetTokenRenewDate(t *testing.T) {
	category.Set(t, category.Unit)

	tests := []struct {
		name     string
		cfg      *config.Config
		expected string
	}{
		{
			name:     "nil config returns empty string",
			cfg:      nil,
			expected: "",
		},
		{
			name:     "nil TokensData returns empty string",
			cfg:      &config.Config{TokensData: nil},
			expected: "",
		},
		{
			name: "missing user ID returns empty string",
			cfg: &config.Config{
				AutoConnectData: config.AutoConnectData{ID: 123},
				TokensData:      map[int64]config.TokenData{},
			},
			expected: "",
		},
		{
			name: "returns TokenRenewDate for current user",
			cfg: &config.Config{
				AutoConnectData: config.AutoConnectData{ID: 123},
				TokensData: map[int64]config.TokenData{
					123: {TokenRenewDate: "2024-01-15 10:30:00"},
				},
			},
			expected: "2024-01-15 10:30:00",
		},
		{
			name: "returns empty string when TokenRenewDate is empty",
			cfg: &config.Config{
				AutoConnectData: config.AutoConnectData{ID: 123},
				TokensData: map[int64]config.TokenData{
					123: {TokenRenewDate: ""},
				},
			},
			expected: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := getTokenRenewDate(tt.cfg)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestHasSensitiveServerGroup(t *testing.T) {
	category.Set(t, category.Unit)

	cases := []struct {
		name   string
		groups []config.ServerGroup
		want   bool
	}{
		{
			name: "contains_dedicated_ip",
			groups: []config.ServerGroup{
				config.ServerGroup_DEDICATED_IP,
				config.ServerGroup_STANDARD_VPN_SERVERS,
			},
			want: true,
		},
		{
			name:   "only_dedicated_ip",
			groups: []config.ServerGroup{config.ServerGroup_DEDICATED_IP},
			want:   true,
		},
		{
			name: "no_sensitive_groups",
			groups: []config.ServerGroup{
				config.ServerGroup_STANDARD_VPN_SERVERS,
			},
			want: false,
		},
		{
			name:   "empty_slice",
			groups: []config.ServerGroup{},
			want:   false,
		},
		{
			name:   "nil_slice",
			groups: nil,
			want:   false,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			assert.Equal(t, c.want, hasSensitiveServerGroup(c.groups))
		})
	}
}

func TestVPNConnReasonToInternalType(t *testing.T) {
	category.Set(t, category.Unit)
	tests := []struct {
		name             string
		trigger          events.VPNConnectionReason
		wantMooseTrigger moose.NordvpnappVpnConnectionTrigger
	}{
		{
			name:             "server maintenance",
			trigger:          events.VPNConnectionReasonServerMaintenance,
			wantMooseTrigger: moose.NordvpnappVpnConnectionTriggerServerMaintenance,
		},
		{
			name:             "auto-connect",
			trigger:          events.VPNConnectionReasonAutoConnect,
			wantMooseTrigger: moose.NordvpnappVpnConnectionTriggerAutoConnectUserSetting,
		},
		{
			name:             "none",
			trigger:          events.VPNConnectionReasonNone,
			wantMooseTrigger: moose.NordvpnappVpnConnectionTriggerNone,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.wantMooseTrigger, vpnConnReasonToInternalType(tt.trigger))
		})
	}
}

func TestUiItemType(t *testing.T) {
	category.Set(t, category.Unit)
	tests := []struct {
		name     string
		itemType string
		want     moose.NordvpnappUserInterfaceItemType
	}{
		{
			name:     "textbox maps to text box",
			itemType: "textbox",
			want:     moose.NordvpnappUserInterfaceItemTypeTextBox,
		},
		{
			name:     "click maps to button",
			itemType: "click",
			want:     moose.NordvpnappUserInterfaceItemTypeButton,
		},
		{
			name:     "empty maps to button",
			itemType: "",
			want:     moose.NordvpnappUserInterfaceItemTypeButton,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, uiItemType(tt.itemType))
		})
	}
}
