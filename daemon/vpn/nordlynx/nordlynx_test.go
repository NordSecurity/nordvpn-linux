package nordlynx

import (
	"context"
	"encoding/base64"
	"net"
	"net/netip"
	"strings"
	"testing"

	"github.com/NordSecurity/nordvpn-linux/daemon/vpn"
	"github.com/NordSecurity/nordvpn-linux/events"
	"github.com/NordSecurity/nordvpn-linux/test/category"

	"github.com/stretchr/testify/assert"
)

var testValidKey = base64.StdEncoding.EncodeToString(make([]byte, keySize))

func TestValidateKey(t *testing.T) {
	category.Set(t, category.Unit)

	tests := []struct {
		name    string
		key     string
		wantErr error
	}{
		{
			name: "valid key",
			key:  testValidKey,
		},
		{
			name:    "empty key",
			key:     "",
			wantErr: errInvalidKey,
		},
		{
			name:    "embedded newline",
			key:     testValidKey[:20] + "\n" + testValidKey[20:],
			wantErr: errInvalidKey,
		},
		{
			name:    "embedded CRLF",
			key:     testValidKey[:10] + "\r\n" + testValidKey[10:],
			wantErr: errInvalidKey,
		},
		{
			name:    "trailing newline",
			key:     testValidKey + "\n",
			wantErr: errInvalidKey,
		},
		{
			name:    "added peer",
			key:     testValidKey + "\n[Peer]\nPublicKey=" + testValidKey + "\nEndpoint=192.0.2.1:51820\nAllowedIPs=0.0.0.0/0",
			wantErr: errInvalidKey,
		},
		{
			name:    "wrong decoded length",
			key:     strings.Repeat("A", encodedKeySize),
			wantErr: errInvalidKey,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.ErrorIs(t, validateKey(tt.key), tt.wantErr)
		})
	}
}

func TestKernelSpaceStart_RejectsInvalidKeysBeforeSystemChanges(t *testing.T) {
	category.Set(t, category.Unit)

	tests := []struct {
		name       string
		privateKey string
		publicKey  string
	}{
		{
			name:       "invalid private key",
			privateKey: testValidKey + "\n[Peer]",
			publicKey:  testValidKey,
		},
		{
			name:       "invalid public key",
			privateKey: testValidKey,
			publicKey:  strings.Repeat("A", encodedKeySize),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			pub := vpn.NewInternalVPNEvents()
			published := 0
			pub.Connected.Subscribe(func(vpn.ConnectEvent) error {
				published++
				return nil
			})
			pub.Disconnected.Subscribe(func(events.TypeEventStatus) error {
				published++
				return nil
			})

			k := NewKernelSpace(0, pub)
			err := k.Start(
				context.Background(),
				vpn.Credentials{NordLynxPrivateKey: tt.privateKey},
				vpn.ServerData{NordLynxPublicKey: tt.publicKey, IP: netip.MustParseAddr("192.0.2.1")},
			)

			assert.ErrorIs(t, err, errInvalidKey)
			assert.False(t, k.active)
			assert.Nil(t, k.tun)
			assert.Equal(t, vpn.ServerData{}, k.serverData)
			assert.Zero(t, published)
		})
	}
}

func TestNordLynxDefaultIp(t *testing.T) {
	category.Set(t, category.Unit)
	assert.Equal(t, DefaultPrefix, netip.MustParsePrefix("10.5.0.2/16"))
}

func TestUpWGInterface(t *testing.T) {
	category.Set(t, category.Link)

	iName := "winterface"
	_, err := net.InterfaceByName(iName)
	assert.Error(t, err)

	err = upWGInterface(iName)
	assert.NoError(t, err)

	iface, err := net.InterfaceByName(iName)
	assert.NoError(t, err)
	defer deleteInterface(*iface)
}

func TestAddDevice(t *testing.T) {
	category.Set(t, category.Link)

	t.Run("successful adding", func(t *testing.T) {
		device := "testdev"
		defer removeDevice(device)

		err := addDevice(device)
		assert.NoError(t, err)
	})

	t.Run("duplicate adding", func(t *testing.T) {
		device := "faildev"
		defer removeDevice(device)

		err := addDevice(device)
		assert.NoError(t, err)

		err = addDevice(device)
		assert.Error(t, err)
	})
}

func TestRemoveDevice(t *testing.T) {
	category.Set(t, category.Link)

	t.Run("non existing device", func(t *testing.T) {
		device := "nodev"

		_, err := removeDevice(device)
		assert.Error(t, err)
	})
}
