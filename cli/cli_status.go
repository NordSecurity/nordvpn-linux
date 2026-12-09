package cli

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/NordSecurity/nordvpn-linux/client"
	"github.com/NordSecurity/nordvpn-linux/daemon/pb"
	"github.com/NordSecurity/nordvpn-linux/internal"
	"github.com/NordSecurity/nordvpn-linux/nstrings"

	"github.com/hako/durafmt"
	"github.com/urfave/cli/v2"
)

// StatusUsageText is shown next to status command by nordvpn --help
const StatusUsageText = "Shows connection status"

func (c *cmd) Status(ctx *cli.Context) error {
	resp, err := c.client.Status(context.Background(), &pb.Empty{})
	if err != nil {
		return formatError(err)
	}
	fmt.Print(Status(resp))
	return nil
}

func formatDuration(secs uint32) string {
	h := secs / 3600
	m := (secs % 3600) / 60
	s := secs % 60

	if h > 0 {
		return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%02d:%02d", m, s)
}

// Status returns ready to print status string.
func Status(resp *pb.StatusResponse) string {
	state := "Disconnected"
	//exhaustive:ignore
	switch resp.State {
	case pb.ConnectionState_CONNECTED:
		state = "Connected"
	case pb.ConnectionState_CONNECTING:
		state = "Connecting"
	case pb.ConnectionState_PAUSED:
		state = "Paused"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Status: %s\n", state)

	if resp.PauseRemainingDurationSec != 0 {
		duration := formatDuration(resp.PauseRemainingDurationSec)
		fmt.Fprintf(&b, "Pause time left: %s\n", duration)
	}

	if resp.Name != "" {
		fmt.Fprintf(&b, "Server: %s\n", resp.Name)
	}

	if resp.Hostname != "" {
		fmt.Fprintf(&b, "Hostname: %s\n", resp.Hostname)
	}

	if resp.Ip != "" {
		fmt.Fprintf(&b, "IP: %s\n", resp.Ip)
	}

	if resp.Country != "" {
		fmt.Fprintf(&b, "Country: %s\n", resp.Country)
	}

	if resp.City != "" {
		fmt.Fprintf(&b, "City: %s\n", resp.City)
	}

	if group := client.SpecialtyGroupLabel(resp); group != "" {
		fmt.Fprintf(&b, "Group: %s\n", group)
	}

	if resp.Uptime != -1 {
		fmt.Fprintf(&b, "Protocol: %s\n", resp.VpnProtocol.DisplayName())

		fmt.Fprintf(&b, "Post-quantum VPN: %s\n",
			internal.Title(nstrings.GetBoolLabel(resp.PostQuantum)))

		if resp.VpnProtocol.IsNordWhisper() {
			fmt.Fprintf(&b, "ECH: %s\n",
				internal.Title(nstrings.GetBoolLabel(resp.Ech)))
		}
	}

	// show transfer rates only if running
	if resp.Download != 0 || resp.Upload != 0 {
		fmt.Fprintf(&b, "Transfer: %s received, %s sent\n",
			uint64ToHumanBytes(resp.Download), uint64ToHumanBytes(resp.Upload))
	}

	if resp.Uptime != -1 {
		// truncate to skip milliseconds from being displayed
		uptime := time.Duration(resp.Uptime).Truncate(1000 * time.Millisecond)
		fmt.Fprintf(&b, "Uptime: %s\n", durafmt.Parse(uptime).String())
	}
	return b.String()
}
