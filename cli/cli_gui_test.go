package cli

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/NordSecurity/nordvpn-linux/test/category"
	"github.com/stretchr/testify/assert"
)

func TestOpenGUI(t *testing.T) {
	category.Set(t, category.Unit)

	tests := []struct {
		name          string
		isRoot        bool
		hasDisplay    bool
		isInstalled   bool
		isSnapOverSSH bool
		openErr       error
		wantErr       error
		wantOpened    bool
	}{
		{
			name:        "root",
			isRoot:      true,
			hasDisplay:  true,
			isInstalled: true,
			wantErr:     ErrGUIRunAsRoot,
		},
		{
			name:        "no desktop session",
			hasDisplay:  false,
			isInstalled: true,
			wantErr:     ErrGUINoDesktopSession,
		},
		{
			name:        "not installed",
			hasDisplay:  true,
			isInstalled: false,
			wantErr:     ErrGUINotInstalled,
		},
		{
			name:          "snap over SSH",
			hasDisplay:    true,
			isInstalled:   true,
			isSnapOverSSH: true,
			wantErr:       ErrGUISnapOverSSH,
		},
		{
			name:        "open fails",
			hasDisplay:  true,
			isInstalled: true,
			openErr:     errors.New("executable file not found"),
			wantErr:     ErrGUIOpenFailed,
			wantOpened:  true,
		},
		{
			name:        "opened",
			hasDisplay:  true,
			isInstalled: true,
			wantOpened:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			opened := false
			open := func() error {
				opened = true
				return tt.openErr
			}

			err := openGUI(tt.isRoot, tt.hasDisplay, tt.isInstalled, tt.isSnapOverSSH, open)

			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
			} else {
				assert.NoError(t, err)
			}
			assert.Equal(t, tt.wantOpened, opened, "app opened")
		})
	}
}

func TestHomeDirOrRoot(t *testing.T) {
	category.Set(t, category.Unit)

	existingHome := t.TempDir()

	tests := []struct {
		name string
		home string
		want string
	}{
		{
			name: "home exists",
			home: existingHome,
			want: existingHome,
		},
		{
			name: "home does not exist",
			home: filepath.Join(existingHome, "missing"),
			want: "/",
		},
		{
			name: "home is not set",
			home: "",
			want: "/",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("HOME", tt.home)

			assert.Equal(t, tt.want, homeDirOrRoot())
		})
	}
}

func TestOpenGUIViaExec_MissingBinary(t *testing.T) {
	category.Set(t, category.Unit)

	t.Setenv("PATH", t.TempDir())

	assert.Error(t, openGUIViaExec())
}
