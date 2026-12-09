package cli

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/urfave/cli/v2"

	"github.com/NordSecurity/nordvpn-linux/client"
	"github.com/NordSecurity/nordvpn-linux/daemon/pb"
	"github.com/NordSecurity/nordvpn-linux/log"
	"github.com/NordSecurity/nordvpn-linux/snapconf"
	"github.com/NordSecurity/nordvpn-linux/sysinfo"
	"github.com/NordSecurity/nordvpn-linux/uriopener"
)

const (
	GUIUsageText      = "Launches GUI application if installed in the system"
	GUIOpeningMessage = "Opening NordVPN app..."
)

var (
	ErrGUIRunAsRoot        = errors.New("The NordVPN app cannot be opened as root. Run this command without sudo.")
	ErrGUINoDesktopSession = errors.New("A desktop session was not detected, so the NordVPN app cannot be opened here.")
	ErrGUINotInstalled     = errors.New("The NordVPN app is not installed.")
	ErrGUISnapOverSSH      = errors.New("This command cannot open the NordVPN app over SSH.")
	ErrGUIOpenFailed       = errors.New("Couldn't open the NordVPN app.")
)

func (c *cmd) GUI(ctx *cli.Context) error {
	isSnap := snapconf.IsUnderSnap()
	launchFn := openGUIViaExec
	if isSnap {
		launchFn = openGUIViaURI
	}
	openFn := func() error {
		err := launchFn()
		reportCtx, cancel := context.WithTimeout(ctx.Context, time.Second)
		defer cancel()
		// #nosec G104 -- fire-and-forget analytics
		c.client.ReportUIEvent(reportCtx, &pb.UIEvent{
			FormReference: pb.UIEvent_CLI,
			ItemName:      pb.UIEvent_OPEN_APP,
			ItemValue:     pb.UIEvent_ITEM_VALUE_UNSPECIFIED,
			ItemType:      pb.UIEvent_CLICK,
		})
		return err
	}

	return openGUI(
		os.Geteuid() == 0,
		sysinfo.IsDisplayAvailable(),
		client.IsGUIInstalled(),
		isSnap && sysinfo.IsSSHSession(),
		openFn,
	)
}

func openGUI(isRoot, hasDisplay, isInstalled, isSnapOverSSH bool, openFn func() error) error {
	if isRoot {
		return ErrGUIRunAsRoot
	}

	if !hasDisplay {
		return ErrGUINoDesktopSession
	}

	if !isInstalled {
		return ErrGUINotInstalled
	}

	// the URI handler starts the app in the desktop session, not in the SSH one
	if isSnapOverSSH {
		return ErrGUISnapOverSSH
	}

	fmt.Println(GUIOpeningMessage)
	if err := openFn(); err != nil {
		log.Errorf("opening GUI: %v", err)
		return ErrGUIOpenFailed
	}
	return nil
}

// openGUIViaExec opens the GUI through its binary
func openGUIViaExec() error {
	// #nosec G204 -- fixed binary name, no user input
	cmd := exec.Command(client.GUIBinaryName)
	// closing the terminal or Ctrl+C will not kill the app
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	// do not keep the caller's directory busy (e.g. removable drive)
	cmd.Dir = homeDirOrRoot()
	return cmd.Start()
}

func homeDirOrRoot() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "/"
	}

	info, err := os.Stat(home)
	if err != nil || !info.IsDir() {
		return "/"
	}

	return home
}

// openGUIViaURI opens the GUI through its URI handler
func openGUIViaURI() error {
	return uriopener.Open(client.GUILaunchURI)
}
