package daemon

import (
	"context"
	"testing"

	"github.com/NordSecurity/nordvpn-linux/daemon/pb"
	"github.com/NordSecurity/nordvpn-linux/internal"
	"github.com/NordSecurity/nordvpn-linux/test/category"
	"github.com/coreos/go-semver/semver"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRPCPing(t *testing.T) {
	category.Set(t, category.Unit)

	tests := []struct {
		name                  string
		latestVersion         string
		newerVersionAvailable bool
		expectedType          int64
		expectedLatestVersion string
	}{
		{
			name:                  "newer version available",
			latestVersion:         "6.1.0-0",
			newerVersionAvailable: true,
			expectedType:          internal.CodeOutdated,
			expectedLatestVersion: "6.1.0",
		},
		{
			name:                  "app is up to date",
			latestVersion:         "6.0.0-0",
			newerVersionAvailable: false,
			expectedType:          internal.CodeSuccess,
			expectedLatestVersion: "",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			rpc := RPC{
				version: "6.0.0",
				dm: &DataManager{versionData: VersionData{
					version:               *semver.New(test.latestVersion),
					newerVersionAvailable: test.newerVersionAvailable,
				}},
			}

			resp, err := rpc.Ping(context.Background(), &pb.Empty{})

			require.NoError(t, err)
			assert.Equal(t, test.expectedType, resp.Type)
			assert.Equal(t, test.expectedLatestVersion, resp.LatestVersion)
			assert.Equal(t, int64(6), resp.Major)
			assert.Equal(t, int64(0), resp.Minor)
		})
	}
}
