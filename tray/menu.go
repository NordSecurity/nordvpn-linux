package tray

import (
	"fmt"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/NordSecurity/systray"

	"github.com/NordSecurity/nordvpn-linux/cli"
	"github.com/NordSecurity/nordvpn-linux/client"
	"github.com/NordSecurity/nordvpn-linux/config"
	"github.com/NordSecurity/nordvpn-linux/daemon/pb"
	"github.com/NordSecurity/nordvpn-linux/internal"
	"github.com/NordSecurity/nordvpn-linux/log"
	"github.com/NordSecurity/nordvpn-linux/norduser"
	"github.com/NordSecurity/nordvpn-linux/uievent"
)

const (
	// Menu item labels
	labelServerPrefix          = "Server:"
	labelCityPrefix            = "City:"
	labelCountryPrefix         = "Country:"
	labelDisconnect            = "Disconnect"
	labelPause                 = "Pause"
	labelSecureMyConnection    = "Secure my connection"
	labelConnectionSelection   = "All connections"
	labelRecentConnections     = "Recent Connections:"
	labelReconnectTo           = "Reconnect to"
	labelConnectTo             = "Connect to"
	labelCountries             = "Countries:"
	labelSpecialtyServers      = "Specialty servers:"
	labelActiveGoroutines      = "Active goroutines"
	labelActiveGoroutinesCount = "Active goroutines: %d"
	labelQuit                  = "Quit"
	labelAccount               = "Account"
	labelLogOut                = "Log out"
	labelLogIn                 = "Log in..."
	labelSettings              = "Settings"
	labelOpenGUI               = "Open NordVPN app"
	labelDownloadGUI           = "Download NordVPN app"
	labelNotifications         = "Notifications"
	labelTrayIcon              = "Tray icon"
	labelPause5Min             = "Pause for 5 minutes"
	labelPause15Min            = "Pause for 15 minutes"
	labelPause30Min            = "Pause for 30 minutes"
	labelPause1H               = "Pause for 1 hour"
	labelPause24H              = "Pause for 24 hours"
	labelSecured               = "Secured"
	labelNotSecured            = "Not secured"
	labelConnecting            = "Connecting…"

	// Menu item tooltips
	tooltipConnectionSelection = "Choose connection type"
	tooltipRecentConnections   = "Select recent connection"
	tooltipCountries           = "Select Country"
	tooltipSpecialtyServers    = "Select Specialty server"
	tooltipActiveGoroutines    = "Shows number of active background processes"
	tooltipQuit                = "Close NordVPN tray application"
	tooltipAccount             = "Account information"
	tooltipLogOut              = "Sign out of your NordVPN account"
	tooltipLogIn               = "Sign in to your NordVPN account"
	tooltipSettings            = "Configure application preferences"
	tooltipOpenGUI             = "Open the NordVPN app"
	tooltipDownloadGUI         = "Download the NordVPN app"
	tooltipNotifications       = "Toggle desktop notifications"
	tooltipTrayIcon            = "Show or hide tray icon"

	// System messages
	msgShutdownNotification = "Shutting down norduserd. To restart the process, run the \"nordvpn set tray on command\"."
)

func handleMenuItemClick(item *systray.MenuItem, action func()) {
	if item == nil || action == nil {
		return
	}
	go func() {
		for {
			_, open := <-item.ClickedCh
			if !open {
				return
			}
			action()
		}
	}()
}

func handleMenuItemClickWithRetry(item *systray.MenuItem, action func() bool) {
	if item == nil || action == nil {
		return
	}
	go func() {
		success := false
		for !success {
			_, open := <-item.ClickedCh
			if !open {
				return
			}
			success = action()
		}
	}()
}

func handleCheckboxOption(ti *Instance, item *systray.MenuItem, setter func(bool) bool) {
	if ti == nil || item == nil || setter == nil {
		return
	}

	ti.checkboxSync.HandleCheckboxOption(newSystrayMenuItemAdapter(item), setter)
}

// systrayMenuItemAdapter wraps a *systray.MenuItem to satisfy the CheckableMenuItem interface.
type systrayMenuItemAdapter struct {
	item *systray.MenuItem
}

func newSystrayMenuItemAdapter(item *systray.MenuItem) *systrayMenuItemAdapter {
	return &systrayMenuItemAdapter{item: item}
}

func (a *systrayMenuItemAdapter) ClickedCh() <-chan struct{} {
	return a.item.ClickedCh
}

func (a *systrayMenuItemAdapter) Checked() bool {
	return a.item.Checked()
}

func (a *systrayMenuItemAdapter) Check() {
	a.item.Check()
}

func (a *systrayMenuItemAdapter) Uncheck() {
	a.item.Uncheck()
}

func addDebugSection(ti *Instance) {
	if ti == nil {
		return
	}
	if !ti.debugMode {
		return
	}

	m := systray.AddMenuItem(labelActiveGoroutines, tooltipActiveGoroutines)
	m.Disable()
	go func() {
		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case _, open := <-m.ClickedCh:
				if !open {
					return
				}
			case <-ticker.C:
				m.SetTitle(fmt.Sprintf(labelActiveGoroutinesCount, runtime.NumGoroutine()))
			}
		}
	}()
	systray.AddSeparator()
}

func buildQuitButton(ti *Instance) {
	if ti == nil {
		return
	}

	m := systray.AddMenuItem(labelQuit, tooltipQuit)
	m.Enable()
	go func() {
		_, open := <-m.ClickedCh
		if !open {
			return
		}
		log.Info(msgShutdownNotification)
		ti.n.Alert(msgShutdownNotification).Urgent().Show()
		select {
		case ti.quitChan <- norduser.StopRequest{}:
		default:
		}
	}()
}

func buildDaemonErrorSection(ti *Instance) {
	if ti == nil {
		return
	}
	message := ti.state.menuNotice()
	if message == "" {
		return
	}

	mError := systray.AddMenuItem(message, message)
	mError.Disable()
	systray.AddSeparator()
}

// menuNotice is the menu line for a daemon problem if there is one, otherwise for the update notice.
func (s *trayState) menuNotice() string {
	if s.daemonError == "" && s.newVersionAvailable {
		return cli.ErrUpdateAvailable.Error()
	}
	return s.daemonError
}

func buildConnectionSection(ti *Instance) {
	if ti == nil {
		return
	}
	if !ti.state.daemonAvailable || !ti.state.loggedIn {
		return
	}

	buildVPNStatusLabel(ti)

	if ti.state.vpnStatus == pb.ConnectionState_PAUSED {
		buildPauseTimer(ti)
	}

	if ti.state.vpnStatus == pb.ConnectionState_CONNECTED {
		buildConnectedToSection(ti)
		if ti.state.vpnIsMeshPeer {
			buildDisconnectButton(ti)
		} else {
			buildPauseMenu(ti)
		}
	} else {
		buildQuickConnectButton(ti)
	}

	buildConnectToItem(ti)
	systray.AddSeparator()
}

func vpnStateToStatusLabel(state pb.ConnectionState, groupLabel string) string {
	switch state {
	case pb.ConnectionState_CONNECTED:
		if groupLabel != "" {
			return fmt.Sprintf("%s: %s", labelSecured, groupLabel)
		}
		return labelSecured
	case pb.ConnectionState_CONNECTING:
		return labelConnecting
	case pb.ConnectionState_UNKNOWN_STATE:
		fallthrough
	case pb.ConnectionState_PAUSED:
		fallthrough
	case pb.ConnectionState_DISCONNECTED:
		fallthrough
	default:
		return labelNotSecured
	}
}

func buildVPNStatusLabel(ti *Instance) {
	if ti == nil {
		return
	}
	label := vpnStateToStatusLabel(ti.state.vpnStatus, ti.state.vpnGroupLabel)
	mStatus := systray.AddMenuItem(label, label)
	mStatus.Disable()
}

func buildConnectedToSection(ti *Instance) {
	if ti == nil {
		return
	}
	if ti.state.vpnStatus != pb.ConnectionState_CONNECTED {
		return
	}

	if serverName := ti.state.serverName(); serverName != "" {
		label := fmt.Sprintf("%s %s", labelServerPrefix, serverName)
		mHostname := systray.AddMenuItem(label, label)
		mHostname.Disable()
	}

	if ti.state.vpnCity != "" {
		label := fmt.Sprintf("%s %s", labelCityPrefix, ti.state.vpnCity)
		mCity := systray.AddMenuItem(label, label)
		mCity.Disable()
	}

	if ti.state.vpnCountry != "" {
		label := fmt.Sprintf("%s %s", labelCountryPrefix, ti.state.vpnCountry)
		mCountry := systray.AddMenuItem(label, label)
		mCountry.Disable()
	}
}

func buildDisconnectButton(ti *Instance) {
	if ti == nil {
		return
	}
	item := systray.AddMenuItem(labelDisconnect, labelDisconnect)
	go handleDisconnectClick(ti, item, pb.UIEvent_DISCONNECT, pb.UIEvent_ITEM_VALUE_UNSPECIFIED)
}

func buildQuickConnectButton(ti *Instance) {
	if ti == nil {
		return
	}
	item := systray.AddMenuItem(labelSecureMyConnection, labelSecureMyConnection)
	go handleQuickConnectClick(ti, item)
}

type pauseLength struct {
	Name            string
	Tooltip         string
	DurationSeconds uint32
	EventValue      pb.UIEvent_ItemValue
}

// newPauseLength builds a pause menu entry, deriving the reported UI event
// item value from the duration.
func newPauseLength(label string, durationSeconds uint32) pauseLength {
	return pauseLength{
		Name:            label,
		Tooltip:         label,
		DurationSeconds: durationSeconds,
		EventValue:      uievent.PauseDurationToItemValue(durationSeconds),
	}
}

var pauseLengths = []pauseLength{
	newPauseLength(labelPause5Min, internal.PauseSeconds5Min),
	newPauseLength(labelPause15Min, internal.PauseSeconds15Min),
	newPauseLength(labelPause30Min, internal.PauseSeconds30Min),
	newPauseLength(labelPause1H, internal.PauseSeconds1Hour),
	newPauseLength(labelPause24H, internal.PauseSeconds24Hour),
}

func buildPauseMenu(ti *Instance) {
	if ti == nil {
		return
	}

	pauseMenu := systray.AddMenuItem(labelPause, labelPause)
	for _, pauseLength := range pauseLengths {
		pause := pauseMenu.AddSubMenuItem(pauseLength.Name, pauseLength.Tooltip)
		go handlePauseClick(ti, pause, pauseLength)
	}

	disconnect := pauseMenu.AddSubMenuItem(labelDisconnect, labelDisconnect)
	go handleDisconnectClick(ti, disconnect, pb.UIEvent_PAUSE, pb.UIEvent_PAUSE_DISCONNECT)
}

func buildPauseTimer(ti *Instance) {
	// Read current time from goroutine's tracker, not from stale initial state
	ti.pauseTimerMu.RLock()

	if ti.pauseTimer == nil {
		ti.pauseTimerMu.RUnlock()
		return
	}

	// Use goroutine's current tracked value for accurate countdown
	currentMin := ti.pauseTimer.lastDisplayedMin
	ti.pauseTimerMu.RUnlock()

	if currentMin <= 0 {
		return
	}

	// Create menu item for this render cycle (systray.ResetMenu destroys all items each render)
	menuItem := systray.AddMenuItem(
		buildTimerString(currentMin), "",
	)
	menuItem.Disable()

	// Update pauseTimer.menuItem reference so goroutine can use it to update the display
	// The goroutine is already running (started by startPauseTimer) and will use this reference
	ti.pauseTimerMu.Lock()
	if ti.pauseTimer != nil {
		ti.pauseTimer.menuItem = menuItem
	}
	ti.pauseTimerMu.Unlock()
}

func buildTimerString(remainingMin int) string {
	hours := remainingMin / 60
	minutes := remainingMin % 60

	if hours > 0 {
		if minutes > 0 {
			return fmt.Sprintf("VPN connection resumes in %dh %dmin", hours, minutes)
		}
		return fmt.Sprintf("VPN connection resumes in %dh", hours)
	}
	return fmt.Sprintf("VPN connection resumes in %dmin", minutes)
}

func handlePauseClick(ti *Instance, item *systray.MenuItem, pauseLength pauseLength) {
	if ti == nil {
		return
	}
	handleMenuItemClick(item, func() { ti.pause(pauseLength) })
}

func handleDisconnectClick(ti *Instance, item *systray.MenuItem, itemName pb.UIEvent_ItemName, itemValue pb.UIEvent_ItemValue) {
	if ti == nil {
		return
	}
	handleMenuItemClick(item, func() { ti.disconnect(itemName, itemValue) })
}

func handleQuickConnectClick(ti *Instance, item *systray.MenuItem) {
	if ti == nil {
		return
	}
	handleMenuItemClick(item, func() { ti.connect("", "") })
}

func handleLogoutClick(ti *Instance, item *systray.MenuItem) {
	if ti == nil {
		return
	}
	handleMenuItemClickWithRetry(item, func() bool { return ti.logout() })
}

func handleLoginClick(ti *Instance, item *systray.MenuItem) {
	if ti == nil {
		return
	}
	handleMenuItemClick(item, func() { ti.login() })
}

func buildConnectToItem(ti *Instance) {
	if ti == nil {
		return
	}
	connectionSelector := systray.AddMenuItem(labelConnectionSelection, tooltipConnectionSelection)
	countries := slices.Clone(ti.state.connSelector.countries)
	specialtyServers := slices.Clone(ti.state.connSelector.specialtyServers)
	recentConnections := ti.recentConnections.GetRecentConnections()

	if len(recentConnections) > 0 {
		buildRecentConnectionsSection(ti, connectionSelector, recentConnections)
	}

	buildSpecialtyServersSection(ti, connectionSelector, specialtyServers)
	buildCountriesSection(ti, connectionSelector, countries)
}

func buildRecentConnectionsSection(
	ti *Instance,
	parent *systray.MenuItem,
	connections []RecentConnection,
) {
	if ti == nil || parent == nil {
		return
	}

	parent.AddSubMenuItem(labelRecentConnections, tooltipRecentConnections).Disable()
	for _, conn := range connections {
		displayLabel := makeDisplayLabel(&conn)
		if displayLabel == "" {
			continue
		}

		tooltip := fmt.Sprintf("%s %s", labelReconnectTo, displayLabel)
		item := parent.AddSubMenuItem(displayLabel, tooltip)

		go handleRecentConnectionClick(ti, item, &conn)
	}
}

func buildCountriesSection(ti *Instance, parent *systray.MenuItem, countries []Server) {
	if ti == nil || parent == nil {
		return
	}

	parent.AddSubMenuItem(labelCountries, tooltipCountries).Disable()
	for _, country := range countries {
		title := country.displayLabel
		tooltip := fmt.Sprintf("%s %s", labelConnectTo, title)
		item := parent.AddSubMenuItem(title, tooltip)

		go handleCountryClick(ti, item, country.name)
	}
}

func buildSpecialtyServersSection(ti *Instance, parent *systray.MenuItem, specialtyServers []Server) {
	if ti == nil || parent == nil {
		return
	}

	parent.AddSubMenuItem(labelSpecialtyServers, tooltipSpecialtyServers).Disable()
	for _, server := range specialtyServers {
		title := server.displayLabel
		tooltip := fmt.Sprintf("%s%s", labelConnectTo, title)
		item := parent.AddSubMenuItem(title, tooltip)

		go handleSpecialtyServerClick(ti, item, server.name)
	}
}

func handleRecentConnectionClick(ti *Instance, item *systray.MenuItem, model *RecentConnection) {
	if ti == nil || model == nil {
		return
	}
	handleMenuItemClick(item, func() { connectByConnectionModel(ti, model) })
}

func handleCountryClick(ti *Instance, item *systray.MenuItem, country string) {
	if ti == nil {
		return
	}
	handleMenuItemClick(item, func() { ti.connect(country, "") })
}

func handleSpecialtyServerClick(ti *Instance, item *systray.MenuItem, server string) {
	if ti == nil {
		return
	}
	itemValue := pb.UIEvent_ITEM_VALUE_UNSPECIFIED
	serverSearchStr := strings.ToLower(server)
	if group, ok := config.GroupMap[serverSearchStr]; ok {
		itemValue = ItemValueFromServerGroup(group)
	}
	handleMenuItemClick(item, func() {
		ti.connectWithUIEvent("", server, pb.UIEvent_CONNECT, itemValue)
	})
}

func buildAppSection(ti *Instance) {
	if ti == nil {
		return
	}

	buildGUIItem(ti)
	buildSettingsMenu(ti)
	buildAccountMenu(ti)
	systray.AddSeparator()
}

func buildAccountMenu(ti *Instance) {
	if ti == nil {
		return
	}
	if !ti.state.daemonAvailable || !ti.state.loggedIn {
		return
	}

	accountMenu := systray.AddMenuItem(labelAccount, tooltipAccount)
	if ti.state.accountName != "" {
		accountNameItem := accountMenu.AddSubMenuItem(ti.state.accountName, ti.state.accountName)
		accountNameItem.Disable()
		accountMenu.AddSeparator()
	}

	logoutItem := accountMenu.AddSubMenuItem(labelLogOut, tooltipLogOut)
	go handleLogoutClick(ti, logoutItem)
}

func buildLoginSection(ti *Instance) {
	if ti == nil {
		return
	}
	if !ti.state.daemonAvailable || ti.state.loggedIn {
		return
	}

	item := systray.AddMenuItem(labelLogIn, tooltipLogIn)
	go handleLoginClick(ti, item)
	systray.AddSeparator()
}

func buildSettingsMenu(ti *Instance) {
	if ti == nil {
		return
	}
	if !ti.state.daemonAvailable {
		return
	}

	item := systray.AddMenuItem(labelSettings, tooltipSettings)
	buildSettingsSubitems(ti, item)
}

func buildSettingsSubitems(ti *Instance, menu *systray.MenuItem) {
	if ti == nil || menu == nil {
		return
	}

	notificationsEnabled := ti.state.notificationsStatus == Enabled
	trayEnabled := ti.state.trayStatus == Enabled

	notificationsCheckbox := menu.AddSubMenuItemCheckbox(
		labelNotifications,
		tooltipNotifications,
		notificationsEnabled,
	)
	trayCheckbox := menu.AddSubMenuItemCheckbox(
		labelTrayIcon,
		tooltipTrayIcon,
		trayEnabled,
	)

	go handleNotificationsOption(ti, notificationsCheckbox)
	go handleTrayOption(ti, trayCheckbox)
}

func buildGUIItem(ti *Instance) {
	if ti == nil {
		return
	}

	if client.IsGUIInstalled() {
		item := systray.AddMenuItem(labelOpenGUI, tooltipOpenGUI)
		handleMenuItemClick(item, ti.openGUI)
	} else {
		item := systray.AddMenuItem(labelDownloadGUI, tooltipDownloadGUI)
		handleMenuItemClick(item, ti.openGUIDownloadPage)
	}
}

func handleTrayOption(ti *Instance, item *systray.MenuItem) {
	if ti == nil {
		return
	}
	handleCheckboxOption(ti, item, func(flag bool) bool { return ti.setTray(flag) })
}

func handleNotificationsOption(ti *Instance, item *systray.MenuItem) {
	if ti == nil {
		return
	}
	handleCheckboxOption(ti, item, func(flag bool) bool { return ti.setNotify(flag) })
}
