package sysinfo

import (
	"testing"

	"github.com/NordSecurity/nordvpn-linux/test/category"
)

func Test_IsSSHSession(t *testing.T) {
	category.Set(t, category.Unit)

	tests := []struct {
		name          string
		sshConnection string
		want          bool
	}{
		{"SSH session", "192.168.1.10 51234 192.168.1.20 22", true},
		{"Local session", "", false},
	}

	for _, tt := range tests {
		mockReader := func(in string) string {
			if in == "SSH_CONNECTION" {
				return tt.sshConnection
			}
			return ""
		}
		t.Run(tt.name, func(t *testing.T) {
			if got := isSSHSession(mockReader); got != tt.want {
				t.Errorf("isSSHSession() = %v, want %v", got, tt.want)
			}
		})
	}
}
