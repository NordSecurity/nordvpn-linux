package sysinfo

import (
	"testing"

	"github.com/NordSecurity/nordvpn-linux/test/category"
)

func Test_IsDisplayAvailable(t *testing.T) {
	category.Set(t, category.Unit)

	tests := []struct {
		name           string
		waylandDisplay string
		display        string
		want           bool
	}{
		{"Wayland only", "wayland-0", "", true},
		{"X11 only", "", ":0", true},
		{"Wayland with XWayland", "wayland-0", ":0", true},
		{"No display", "", "", false},
	}

	for _, tt := range tests {
		mockReader := func(in string) string {
			switch in {
			case "WAYLAND_DISPLAY":
				return tt.waylandDisplay
			case "DISPLAY":
				return tt.display
			}
			return ""
		}
		t.Run(tt.name, func(t *testing.T) {
			if got := isDisplayAvailable(mockReader); got != tt.want {
				t.Errorf("isDisplayAvailable() = %v, want %v", got, tt.want)
			}
		})
	}
}
