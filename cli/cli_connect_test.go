package cli

import (
	"context"
	"flag"
	"testing"

	"github.com/NordSecurity/nordvpn-linux/daemon/pb"
	"github.com/NordSecurity/nordvpn-linux/internal"
	"github.com/NordSecurity/nordvpn-linux/test/category"
	"github.com/NordSecurity/nordvpn-linux/test/helpers"
	"github.com/NordSecurity/nordvpn-linux/test/mock"

	"github.com/stretchr/testify/assert"
	"github.com/urfave/cli/v2"
)

func TestConnectAutoComplete(t *testing.T) {
	category.Set(t, category.Unit)
	mockClient := mock.MockDaemonClient{}
	c := cmd{client: &mockClient}
	tests := []struct {
		name      string
		countries []*pb.ServerGroup
		groups    []*pb.ServerGroup
		cities    []*pb.ServerGroup
		expected  string
		input     string
	}{
		{
			name:      "autocomplete without input returns groups first plus countries second",
			countries: []*pb.ServerGroup{{Name: "France"}},
			cities:    []*pb.ServerGroup{{Name: "Paris"}},
			groups:    []*pb.ServerGroup{{Name: "Double_VPN"}},
			expected:  "Double_VPN\nFrance",
		},
		{
			name:      "cities autocomplete works with country name",
			countries: []*pb.ServerGroup{{Name: "France"}},
			cities:    []*pb.ServerGroup{{Name: "Paris"}},
			groups:    []*pb.ServerGroup{{Name: "Double_VPN"}},
			expected:  "Paris",
			input:     "FrAnCe",
		},
		{
			name:      "cities autocomplete works with country code",
			cities:    []*pb.ServerGroup{{Name: "Paris"}},
			countries: []*pb.ServerGroup{{Name: "France"}},
			groups:    []*pb.ServerGroup{{Name: "Double_VPN"}},
			expected:  "Paris",
			input:     "fR",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			app := cli.NewApp()
			set := flag.NewFlagSet("test", 0)
			mockClient.CitiesResponse = test.cities
			mockClient.CountriesResponse = test.countries
			mockClient.GroupsResponse = test.groups
			set.Parse([]string{test.input})
			ctx := cli.NewContext(app, set, &cli.Context{Context: context.Background()})

			result, err := helpers.CaptureOutput(func() {
				c.ConnectAutoComplete(ctx)
			})

			assert.Nil(t, err)

			assert.Equal(t, test.expected, result)
		})
	}
}

func TestConnect_DedicatedServerWithPostQuantum_ExplainsPostQuantumConflict(t *testing.T) {
	category.Set(t, category.Unit)
	mockClient := mock.MockDaemonClient{ConnectResponse: []*pb.Payload{{Type: internal.CodeDedicatedServersPq}}}
	c := cmd{client: &mockClient}
	set := flag.NewFlagSet("test", 0)
	set.Parse([]string{"Dedicated_Server"})
	ctx := cli.NewContext(cli.NewApp(), set, &cli.Context{Context: context.Background()})

	err := c.Connect(ctx)

	assert.EqualError(t, err, "Post-quantum encryption is not compatible with Dedicated Server.")
}
