package tray

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/NordSecurity/nordvpn-linux/cli"
	"github.com/NordSecurity/nordvpn-linux/client"
	"github.com/NordSecurity/nordvpn-linux/daemon/pb"
	"github.com/NordSecurity/nordvpn-linux/internal"
	"github.com/NordSecurity/nordvpn-linux/log"
	"github.com/NordSecurity/nordvpn-linux/snapconf"

	"google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/status"
)

const (
	// Notification messages
	labelLoginSuccess       = "You've successfully logged in"
	labelLogout             = "You've logged out"
	labelNotificationsOn    = "Notifications for NordVPN turned on"
	labelNotificationsOff   = "Notifications for NordVPN turned off"
	labelTrayOn             = "Tray for NordVPN turned on"
	labelTrayOff            = "Tray for NordVPN turned off"
	labelDaemonReconnected  = "Reconnected to NordVPN's background service"
	labelDaemonDisconnected = "Couldn't connect to NordVPN's background service. Please ensure the service is running."
	labelConnectedFormat    = "Connected to %s"
	labelDisconnectedFormat = "Disconnected from %s"
)

func (ti *Instance) handleVersionHealthChange(health *pb.VersionHealthStatus) bool {
	switch int64(health.StatusCode) {
	case internal.CodeOffline:
		return ti.updateDaemonConnectionStatus(cli.ErrInternetConnection.Error())
	case internal.CodeOutdated:
		return ti.setNewVersionAvailable(true)
	case internal.CodeSuccess:
		return ti.setNewVersionAvailable(false)
	default:
		// For unknown status codes, assume success (no error)
		return ti.setNewVersionAvailable(false)
	}
}

// setNewVersionAvailable keeps the update notice apart from daemonError, which is reset when the daemon reconnects
func (ti *Instance) setNewVersionAvailable(available bool) bool {
	ti.state.mu.Lock()
	defer ti.state.mu.Unlock()

	changed := ti.state.newVersionAvailable != available
	ti.state.newVersionAvailable = available
	return changed
}

func (ti *Instance) MonitorConnection(ctx context.Context, conn *grpc.ClientConn) {
	log.Systray.Info("Starting to monitor daemon connection state")
	state := conn.GetState()
	// check if connection is already in ready state
	if state == connectivity.Ready {
		changed := ti.updateDaemonConnectionStatus("")
		changed = ti.update() || changed
		ti.redraw(changed)

		ti.state.mu.Lock()
		ti.state.initialSyncCompleted = true
		ti.state.mu.Unlock()
	}

	for {
		connExpired := !conn.WaitForStateChange(ctx, state)
		if connExpired {
			log.Systray.Info("Daemon connection state changed to: EXPIRED")
			return // ctx cancelled
		}

		dataChanged := false
		state = conn.GetState()
		switch state {
		case connectivity.Connecting:
		case connectivity.Idle:
		case connectivity.Ready:
			log.Systray.Info("Daemon connection state changed to: READY")
			dataChanged = ti.updateDaemonConnectionStatus("")
			dataChanged = ti.update() || dataChanged

		case connectivity.Shutdown:
			log.Systray.Info("Daemon connection state changed to: SHUTDOWN")
			return

		case connectivity.TransientFailure:
			// server likely down
			log.Systray.Info("Daemon connection state changed to: TRANSIENT_FAILURE")
			ti.state.mu.Lock()
			ti.state.initialSyncCompleted = false
			ti.state.mu.Unlock()

			err := internal.ErrDaemonConnectionRefused.Error()
			dataChanged = ti.updateDaemonConnectionStatus(err)
		}

		ti.redraw(dataChanged)
	}
}

func (ti *Instance) update() bool {
	needsRedraw := false

	changed := ti.updateSettings()
	needsRedraw = changed

	changed = ti.updateLoginStatus()
	needsRedraw = needsRedraw || changed

	changed = ti.updateAccountInfo()
	needsRedraw = needsRedraw || changed

	changed = ti.updateVpnStatus()
	needsRedraw = needsRedraw || changed

	changed = ti.updateCountryList()
	needsRedraw = needsRedraw || changed

	changed = ti.updateSpecialtyServerList()
	needsRedraw = needsRedraw || changed

	changed = ti.updateRecentConnections()
	needsRedraw = needsRedraw || changed

	return needsRedraw
}

func (ti *Instance) updateLoginStatus() bool {
	changed := false
	resp, err := ti.client.IsLoggedIn(context.Background(), &pb.Empty{})
	if err != nil {
		changed = ti.updateDaemonConnectionStatus(messageForDaemonError(err))
		return changed
	}

	loggedIn := resp.GetIsLoggedIn()

	if !loggedIn {
		// If logged out, meshnet will be disabled therefore
		// the communication with fileshare is not needed
		ti.fileshare.UpdateFileshareConnection(false)

		if ti.state.loggedIn && ti.state.vpnStatus == pb.ConnectionState_CONNECTED {
			// reset the VPN info if the user logs out while connected to VPN
			changedVpn := ti.setVpnStatus(pb.ConnectionState_DISCONNECTED, "", "", "", "", "", false, 0)
			if changedVpn {
				changed = true
			}
		}
	}

	var notificationText string
	func() {
		ti.state.mu.Lock()
		defer ti.state.mu.Unlock()

		if !ti.state.loggedIn && loggedIn {
			ti.state.loggedIn = true
			changed = true
			notificationText = labelLoginSuccess
		} else if ti.state.loggedIn && !loggedIn {
			ti.state.loggedIn = false
			ti.accountInfo.reset()
			ti.state.accountName = ""
			changed = true
			notificationText = labelLogout
		}
	}()

	if notificationText != "" {
		ti.n.Alert(notificationText).Show()
	}
	return changed
}

func (ti *Instance) updateVpnStatus() bool {
	resp, err := ti.client.Status(context.Background(), &pb.Empty{})
	if err != nil {
		log.Systray.Error("Error getting VPN status:", err)
		changed := ti.updateDaemonConnectionStatus(messageForDaemonError(err))
		return changed
	}

	vpnStatus := resp.State
	vpnHostname := resp.Hostname
	vpnCity := resp.City
	vpnCountry := resp.Country
	vpnName := resp.Name
	if vpnName == "" {
		vpnName = vpnHostname
	}

	vpnGroupLabel := client.SpecialtyGroupLabel(resp)

	changed := ti.setVpnStatus(vpnStatus, vpnName, vpnHostname, vpnCity, vpnCountry, vpnGroupLabel, resp.IsMeshPeer, resp.PauseRemainingDurationSec)
	return changed
}

func (ti *Instance) updateCountryList() bool {
	ti.state.connSelector.mu.RLock()
	oldCountryList := slices.Clone(ti.state.connSelector.countries)
	ti.state.connSelector.mu.RUnlock()

	newList, err := ti.state.connSelector.fetchCountries(ti.client)
	if err != nil {
		log.Systray.Error("Error retrieving available country list:", err)
		return false
	}

	return !slices.Equal(oldCountryList, newList)
}

func (ti *Instance) updateSpecialtyServerList() bool {
	ti.state.mu.Lock()
	oldList := slices.Clone(ti.state.connSelector.specialtyServers)
	ti.state.mu.Unlock()

	newList, err := ti.state.connSelector.fetchSpecialtyServers(ti.client)
	if err != nil {
		log.Systray.Error("Error retrieving available specialty server list:", err)
		return false
	}

	return !slices.Equal(oldList, newList)
}

func (ti *Instance) updateRecentConnections() bool {
	oldConnectionsList := slices.Clone(ti.recentConnections.GetRecentConnections())

	err := ti.recentConnections.UpdateRecentConnections()
	if err != nil {
		log.Systray.Error("Error retrieving recent connections:", err)
		return false
	}

	newConnectionsList := ti.recentConnections.GetRecentConnections()
	return !slices.Equal(oldConnectionsList, newConnectionsList)
}

func (ti *Instance) setSettings(settings *pb.Settings) bool {
	if settings == nil {
		return false
	}

	userSettings := settings.UserSettings
	if userSettings == nil {
		return false
	}

	ti.fileshare.UpdateFileshareConnection(settings.Meshnet)

	changed := false
	var notificationsText, trayText string
	var forceNotifications, forceTray bool
	func() {
		ti.state.mu.Lock()
		defer ti.state.mu.Unlock()

		var newNotificationsStatus Status
		if userSettings.Notify {
			newNotificationsStatus = Enabled
			ti.n.Unmute()
		} else {
			newNotificationsStatus = Disabled
			ti.n.Mute()
		}

		if ti.state.notificationsStatus == Invalid {
			changed = true
			ti.state.notificationsStatus = newNotificationsStatus
		} else if ti.state.notificationsStatus != newNotificationsStatus {
			changed = true
			ti.state.notificationsStatus = newNotificationsStatus

			if newNotificationsStatus == Enabled {
				log.Info("Notifications for NordVPN turned on")
				notificationsText = labelNotificationsOn
				forceNotifications = true
			} else {
				log.Info("Notifications for NordVPN turned off")
				notificationsText = labelNotificationsOff
				forceNotifications = true
			}
		}

		var newTrayStatus Status
		if userSettings.Tray {
			newTrayStatus = Enabled
		} else {
			newTrayStatus = Disabled
		}

		if ti.state.trayStatus == Invalid {
			changed = true
			ti.state.trayStatus = newTrayStatus
		} else if ti.state.trayStatus != newTrayStatus {
			changed = true
			ti.state.trayStatus = newTrayStatus

			if newTrayStatus == Enabled {
				log.Info("Tray enabled")
				trayText = labelTrayOn
				forceTray = true
			} else {
				log.Info("Tray disabled")
				trayText = labelTrayOff
				forceTray = true
			}
		}
	}()

	if notificationsText != "" {
		b := ti.n.Alert(notificationsText)
		if forceNotifications {
			b = b.Urgent()
		}
		b.Show()
	}
	if trayText != "" {
		b := ti.n.Alert(trayText)
		if forceTray {
			b = b.Urgent()
		}
		b.Show()
	}

	return changed
}

func (ti *Instance) updateSettings() bool {
	const errorRetrievingSettingsLog = "Error retrieving settings:"

	resp, err := ti.client.Settings(context.Background(), &pb.Empty{})
	if err != nil {
		log.Error(errorRetrievingSettingsLog, err)
		return false
	}

	switch resp.Type {
	case internal.CodeConfigError:
		log.Error(errorRetrievingSettingsLog, client.ConfigMessage)
	case internal.CodeSuccess:
		return ti.setSettings(resp.Data)
	default:
		log.Error(errorRetrievingSettingsLog, internal.ErrUnhandled)
	}
	return false
}

func (ti *Instance) updateAccountInfo() bool {
	payload, err := ti.accountInfo.getAccountInfo(ti.client)
	if err != nil {
		if errMessage := messageForDaemonError(err); errMessage != internal.ErrDaemonConnectionRefused.Error() {
			ti.updateDaemonConnectionStatus(errMessage)
		}
		log.Error("Error retrieving account info:", err)
		return true
	}

	changed := false
	vpnActive := ti.state.vpnActive
	var accountName string

	switch payload.Type {
	case internal.CodeUnauthorized:
		log.Error(cli.AccountTokenUnauthorizedError)
	case internal.CodeExpiredRenewToken:
		log.Error("CodeExpiredRenewToken")
	case internal.CodeTokenRenewError:
		log.Error("CodeTokenRenewError")
	}

	if payload.Username != "" {
		accountName = payload.Username
	} else {
		accountName = payload.Email
	}

	switch payload.Type {
	case internal.CodeSuccess:
		vpnActive = true
	case internal.CodeNoService:
		vpnActive = false
	}

	ti.state.mu.Lock()

	if ti.state.vpnActive != vpnActive {
		ti.state.vpnActive = vpnActive
		changed = true
	}

	if ti.state.accountName != accountName {
		ti.state.accountName = accountName
		changed = true
	}

	ti.state.mu.Unlock()
	return changed
}

func (ti *Instance) redraw(result bool) {
	if result {
		select {
		case ti.renderChan <- struct{}{}:
		default:
		}
	}
}

func messageForDaemonError(err error) string {
	if err == nil {
		return ""
	}

	statusError, ok := status.FromError(err)
	if !ok {
		return ""
	}
	errorMessage := statusError.Message()

	if errorMessage == internal.ErrNotLoggedIn.Error() {
		// no error needs to be displayed in this case
		// the user is not logged in and will be handled when fetching the login status
		return ""
	}

	if strings.Contains(errorMessage, "no such file or directory") {
		message := "NordVPN daemon is not running\n\n"
		if snapconf.IsUnderSnap() {
			message += "sudo snap start nordvpn"
		} else {
			message += "sudo systemctl enable --now nordvpnd"
		}
		return message
	}

	if strings.Contains(errorMessage, "permission denied") || strings.Contains(errorMessage, "connection reset by peer") {
		return "Add the user to the nordvpn group and reboot the system\n\nsudo usermod -aG nordvpn $USER"
	}

	if snapconf.IsUnderSnap() {
		if snapErr := cli.RetrieveSnapConnsError(err); snapErr != nil {
			return fmt.Sprintf(cli.MsgSnapPermissionsErrorForTray, cli.JoinSnapMissingPermissions(snapErr))
		}
	}

	return internal.ErrDaemonConnectionRefused.Error()
}

func (ti *Instance) updateDaemonConnectionStatus(errorMessage string) bool {
	daemonAvailable := errorMessage == ""

	var notificationText string
	ti.state.mu.Lock()
	changed := false
	if ti.state.daemonAvailable != daemonAvailable {
		changed = true
		ti.state.daemonAvailable = daemonAvailable
		if daemonAvailable {
			notificationText = labelDaemonReconnected
		} else {
			notificationText = labelDaemonDisconnected
		}
	}

	if ti.state.daemonError != errorMessage {
		ti.state.daemonError = errorMessage
		changed = true
	}
	ti.state.mu.Unlock()

	if ti.state.initialSyncCompleted && notificationText != "" {
		ti.n.Alert(notificationText).Show()
	}
	return changed
}

func (ti *Instance) setVpnStatus(
	vpnStatus pb.ConnectionState,
	vpnName string,
	vpnHostname string,
	vpnCity string,
	vpnCountry string,
	vpnGroupLabel string,
	isMeshPeer bool,
	pauseRemainingDurationSec uint32,
) bool {
	changed := false
	var notificationText, notificationArg string

	func() {
		ti.state.mu.Lock()
		defer ti.state.mu.Unlock()

		oldVpnStatus := ti.state.vpnStatus
		oldServerName := ti.state.serverName()
		oldGroupLabel := ti.state.vpnGroupLabel

		ti.state.vpnName = vpnName
		ti.state.vpnGroupLabel = vpnGroupLabel
		ti.state.vpnCity = vpnCity
		ti.state.vpnCountry = vpnCountry
		ti.state.vpnHostname = vpnHostname
		ti.state.vpnStatus = vpnStatus
		ti.state.vpnIsMeshPeer = isMeshPeer
		newServerName := ti.state.serverName()

		statusChanged := oldVpnStatus != vpnStatus
		serverNameChanged := oldServerName != newServerName
		changed = statusChanged || serverNameChanged || oldGroupLabel != vpnGroupLabel

		if statusChanged {
			log.Systray.Infof("VPN status changed from %s to %s", oldVpnStatus, vpnStatus)
			switch vpnStatus {
			case pb.ConnectionState_CONNECTED:
				notificationText = labelConnectedFormat
				notificationArg = newServerName
				ti.stopPauseTimer()
			case pb.ConnectionState_PAUSED:
				if uint64(pauseRemainingDurationSec) < uint64(math.MaxInt) {
					ti.startPauseTimer(pauseRemainingDurationSec)
				} else {
					log.Error("Received pause remaining duration greater than MaxInt")
				}
				fallthrough
			case pb.ConnectionState_DISCONNECTED:
				if oldServerName != "" {
					notificationText = labelDisconnectedFormat
					notificationArg = oldServerName
				}
				if vpnStatus == pb.ConnectionState_DISCONNECTED {
					ti.stopPauseTimer()
				}
			case pb.ConnectionState_UNKNOWN_STATE, pb.ConnectionState_CONNECTING:
				ti.stopPauseTimer()
			}
		} else if serverNameChanged {
			log.Systray.Infof("VPN server name changed from %s to %s", oldServerName, ti.state.serverName())
			if ti.state.serverName() != "" && oldServerName != "" && vpnStatus == pb.ConnectionState_CONNECTED {
				notificationText = labelConnectedFormat
				notificationArg = newServerName
			}
		}
	}()

	if notificationText != "" {
		ti.n.Alert(fmt.Sprintf(notificationText, notificationArg)).Show()
	}

	return changed
}

func (ti *Instance) handlePauseEvent(event *pb.PauseEvent) bool {
	switch event.Type {
	case pb.PauseEventType_RECONNECT_FAILED:
		ti.n.Alert(fmt.Sprintf("Connect error: %s", client.ConnectCantConnect)).Show()
		log.Error("Reconnect failed after pause expired")
	default:
		log.Warn("Unexpected pause event received ", event.Type)
	}
	return false
}
