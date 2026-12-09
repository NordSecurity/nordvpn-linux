package daemon

import (
	"context"
	"fmt"

	"github.com/coreos/go-semver/semver"

	"github.com/NordSecurity/nordvpn-linux/daemon/pb"
	"github.com/NordSecurity/nordvpn-linux/internal"
)

func (r *RPC) Ping(ctx context.Context, in *pb.Empty) (*pb.PingResponse, error) {
	versionData := r.dm.GetVersionData()
	currentVersion := semver.New(r.version)

	var responseType int64
	var latestVersion string
	if versionData.newerVersionAvailable {
		responseType = internal.CodeOutdated
		// drop the package revision (this -N postfix for example -0 in 6.1.1-0)
		latestVersion = fmt.Sprintf(
			"%d.%d.%d",
			versionData.version.Major,
			versionData.version.Minor,
			versionData.version.Patch,
		)
	} else {
		responseType = internal.CodeSuccess
	}

	return &pb.PingResponse{
		Type:          responseType,
		Major:         currentVersion.Major,
		Minor:         currentVersion.Minor,
		Patch:         currentVersion.Patch,
		Metadata:      currentVersion.Metadata,
		LatestVersion: latestVersion,
	}, nil
}
