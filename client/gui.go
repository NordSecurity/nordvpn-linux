package client

import (
	"github.com/NordSecurity/nordvpn-linux/internal"
	"github.com/NordSecurity/nordvpn-linux/snapconf"
)

const (
	GUIBinaryName = "nordvpn-gui"
	GUILaunchURI  = "nordvpn-gui://open"
)

// IsGUIInstalled checks whether the system already has the GUI application
func IsGUIInstalled() bool {
	if snapconf.IsUnderSnap() {
		return true
	}
	return internal.IsCommandAvailable(GUIBinaryName)
}
