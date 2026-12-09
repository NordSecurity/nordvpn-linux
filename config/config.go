// Package config provides functions for managing configuration of the daemon application.
package config

import (
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/NordSecurity/nordvpn-linux/core/mesh"
	"github.com/NordSecurity/nordvpn-linux/internal"
)

const defaultFWMarkValue uint32 = 0xe1f1

func newConfig(machineIDGetter MachineIDGetter) *Config {
	return &Config{
		VPNProtocol:      VPNProtocol_VPN_PROTOCOL_NORDLYNX,
		Firewall:         true,
		FirewallMark:     defaultFWMarkValue,
		MachineID:        machineIDGetter.GetMachineID(),
		UsersData:        &UsersData{NotifyOff: UidBoolMap{}, TrayOff: UidBoolMap{}},
		TokensData:       map[int64]TokenData{},
		AnalyticsConsent: ConsentUndefined,
		AutoConnectData:  AutoConnectData{PostquantumVpn: true},
	}
}

// Config stores application settings and tokens.
//
// Config should be evolved is such a way, that it does not
// require any use of constructors by the caller.
type Config struct {
	VPNProtocol  VPNProtocol `json:"vpn_protocol,omitempty"`
	Firewall     bool        `json:"firewall"` // omitempty breaks this
	FirewallMark uint32      `json:"fwmark"`
	Routing      TrueField   `json:"routing"`
	// AnalyticsConsent describes user decision about extra analytics.
	// If `ConsentMode_NONE`, the consent flow was not yet completed by user.
	AnalyticsConsent AnalyticsConsent `json:"analytics_consent"`
	Mesh             bool             `json:"mesh"`
	// DeviceKey is base64 encoded
	DeviceKey       string              `json:"mesh_private_key"`
	MeshDevice      *mesh.Machine       `json:"mesh_device"`
	KillSwitch      bool                `json:"kill_switch,omitempty"`
	AutoConnect     bool                `json:"auto_connect,omitempty"`
	Meshnet         meshnet             `json:"meshnet"`
	AutoConnectData AutoConnectData     `json:"auto_connect_data"` // omitempty breaks this
	UsersData       *UsersData          `json:"users_data,omitempty"`
	TokensData      map[int64]TokenData `json:"tokens_data,omitempty"`
	MachineID       uuid.UUID           `json:"machine_id,omitempty"`
	LanDiscovery    bool                `json:"lan_discovery"`
	RemoteConfig    string              `json:"remote_config,omitempty"`
	RCLastUpdate    time.Time           `json:"rc_last_update"`
	ARPIgnore       TrueField           `json:"arp_ignore"`
	DeviceUUID      uuid.UUID           `json:"device_uuid"`
}

// withLoginData makes a copy of current configuration
// with login data values from `other` configuration.
func (c Config) withLoginData(other *Config) Config {
	c.AutoConnectData.ID = other.AutoConnectData.ID
	c.TokensData = other.TokensData
	return c
}

// withAnalyticsConsent makes a copy of current configuration
// with analytics consent values from `other` configuration.
func (c Config) withAnalyticsConsent(value AnalyticsConsent) Config {
	c.AnalyticsConsent = value
	return c
}

type AutoConnectData struct {
	ID int64 `json:"id,omitempty"`
	// TODO: remove this in ~v4~ v7 and only use the country, city and group fields
	//
	// Deprecated: autoconnect targets Country/City; kept only to migrate older configs.
	ServerTag   string `json:"server_tag,omitempty"`
	Country     string
	CountryCode string
	City        string
	Group       ServerGroup
	// TODO: rename json key when v6 comes out.
	RealTimeProtection bool      `json:"realtimeprotection,omitempty"`
	Obfuscate          bool      `json:"obfuscate,omitempty"`
	DNS                DNS       `json:"dns,omitempty"`
	Allowlist          Allowlist `json:"allowlist"`
	// LegacyAllowlist is the allowlist saved by versions before 6.0.0, under the
	// "whitelist" key. Exists for the migration purposes only, and can be removed in the future.
	LegacyAllowlist *Allowlist `json:"whitelist,omitempty"`
	PostquantumVpn  bool       `json:"postquantum_vpn"`
	// ECH controls the NordWhisper Encrypted Client Hello feature. True by default.
	ECH TrueField `json:"ech"`
}

type DNS []string

// Or provides defaultValue in case of an empty/nil slice.
// Inspired by https://doc.rust-lang.org/std/option/enum.Option.html#method.or
func (d DNS) Or(defaultValue []string) DNS {
	if len(d) == 0 { // also covers nil slices
		return DNS(defaultValue)
	}
	return d
}

type NCData struct {
	UserID         uuid.UUID `json:"user_id,omitempty"`
	Username       string    `json:"username,omitempty"`
	Password       string    `json:"password,omitempty"`
	Endpoint       string    `json:"endpoint,omitempty"`
	ExpirationDate time.Time `json:"timestamp"`
}

type meshnet struct {
	EnabledByUID uint32 `json:"enabled_by_uid"` // Linux user which enabled meshnet
	EnabledByGID uint32 `json:"enabled_by_gid"` // Group of Linux user which enabled meshnet
}

func (d *NCData) IsUserIDEmpty() bool {
	return d.UserID == uuid.Nil
}

type AnalyticsConsent uint32

const (
	ConsentUndefined AnalyticsConsent = iota
	ConsentGranted
	ConsentDenied
)

func (ac AnalyticsConsent) String() string {
	//exhaustive:ignore
	switch ac {
	case ConsentGranted:
		return "ConsentGranted"
	case ConsentDenied:
		return "ConsentDenied"
	default:
		return "ConsentUndefined"
	}
}

func ServerTagFromAutoconnectData(data AutoConnectData) string {
	country := internal.SnakeCase(data.Country)
	city := internal.SnakeCase(data.City)
	return strings.ToLower(strings.Join(strings.Fields(country+" "+city), " "))
}
