import pytest

import lib
from lib import notify, settings, CliToggle
from lib.shell import sh_no_tty


pytestmark = pytest.mark.usefixtures("nordvpnd_scope_module", "collect_logs", "disable_notifications")


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_notifications_disabled_connect(vpn_protocol):
    lib.set_vpn_protocol(vpn_protocol)

    assert not settings.is_notify_enabled(), "Notifications should be disabled"

    connect_notification = notify.connect_and_capture_notifications(vpn_protocol)

    assert connect_notification == notify.NOTIFICATION_NOT_DETECTED, \
        notify.print_tidy_exception(connect_notification, notify.NOTIFICATION_NOT_DETECTED)

    disconnect_notification = notify.disconnect_and_capture_notifications()

    assert disconnect_notification == notify.NOTIFICATION_NOT_DETECTED, \
        notify.print_tidy_exception(connect_notification, notify.NOTIFICATION_NOT_DETECTED)


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_notifications_enabled_connect(vpn_protocol):
    lib.set_vpn_protocol(vpn_protocol)

    sh_no_tty.nordvpn.set.notify(CliToggle.ON)
    assert settings.is_notify_enabled(), "Notifications should be enabled"

    connect_notification = notify.connect_and_capture_notifications(vpn_protocol)

    # Should fail here, if tested with 3.16.6, since notification icon is missing
    assert connect_notification == notify.NOTIFICATION_DETECTED, \
        notify.print_tidy_exception(connect_notification, notify.NOTIFICATION_DETECTED)

    disconnect_notification = notify.disconnect_and_capture_notifications()

    assert disconnect_notification == notify.NOTIFICATION_DETECTED, \
        notify.print_tidy_exception(disconnect_notification, notify.NOTIFICATION_DETECTED)


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_notifications_enabled_connected_disable(vpn_protocol):
    lib.set_vpn_protocol(vpn_protocol)

    sh_no_tty.nordvpn.set.notify(CliToggle.ON)
    assert settings.is_notify_enabled(), "Notifications should be enabled"

    connect_notification = notify.connect_and_capture_notifications(vpn_protocol)

    # Should fail here, if tested with 3.16.6, since notification icon is missing
    assert connect_notification == notify.NOTIFICATION_DETECTED, \
        notify.print_tidy_exception(connect_notification, notify.NOTIFICATION_DETECTED)

    sh_no_tty.nordvpn.set.notify(CliToggle.OFF)
    assert not settings.is_notify_enabled(), "Notifications should be disabled"

    disconnect_notification = notify.disconnect_and_capture_notifications()
    assert disconnect_notification == notify.NOTIFICATION_NOT_DETECTED, \
        notify.print_tidy_exception(disconnect_notification, notify.NOTIFICATION_NOT_DETECTED)


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_notifications_disabled_connected_enable(vpn_protocol):
    lib.set_vpn_protocol(vpn_protocol)

    assert not settings.is_notify_enabled(), "Notifications should be disabled"

    connect_notification = notify.connect_and_capture_notifications(vpn_protocol)

    assert connect_notification == notify.NOTIFICATION_NOT_DETECTED, \
        notify.print_tidy_exception(connect_notification, notify.NOTIFICATION_NOT_DETECTED)

    sh_no_tty.nordvpn.set.notify(CliToggle.ON)
    assert settings.is_notify_enabled(), "Notifications should be enabled"

    # Should fail here, if tested with 3.16.6, since notification icon is missing
    disconnect_notification = notify.disconnect_and_capture_notifications()
    assert disconnect_notification == notify.NOTIFICATION_DETECTED, \
        notify.print_tidy_exception(disconnect_notification, notify.NOTIFICATION_DETECTED)


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_notify_already_enabled_disconnected(vpn_protocol):
    lib.set_vpn_protocol(vpn_protocol)

    sh_no_tty.nordvpn.set.notify(CliToggle.ON)
    assert settings.is_notify_enabled(), "Notifications should be enabled"

    output = sh_no_tty.nordvpn.set.notify(CliToggle.ON)
    assert notify.NOTIFY_MSG_ERROR_ALREADY_ENABLED in str(output), "Error message should indicate notifications are already enabled"
    assert settings.is_notify_enabled(), "Notifications should be enabled"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_notify_already_enabled_connected(vpn_protocol):
    lib.set_vpn_protocol(vpn_protocol)

    with lib.Defer(sh_no_tty.nordvpn.disconnect):
        sh_no_tty.nordvpn.connect()

        sh_no_tty.nordvpn.set.notify(CliToggle.ON)
        assert settings.is_notify_enabled(), "Notifications should be enabled"

        output = sh_no_tty.nordvpn.set.notify(CliToggle.ON)
        assert notify.NOTIFY_MSG_ERROR_ALREADY_ENABLED in str(output), "Error message should indicate notifications are already enabled"
        assert settings.is_notify_enabled(), "Notifications should be enabled"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_notify_already_disabled_disconnected(vpn_protocol):
    lib.set_vpn_protocol(vpn_protocol)

    assert not settings.is_notify_enabled(), "Notifications should be disabled"

    output = sh_no_tty.nordvpn.set.notify(CliToggle.OFF)
    assert notify.NOTIFY_MSG_ERROR_ALREADY_DISABLED in str(output), "Error message should indicate notifications are already disabled"
    assert not settings.is_notify_enabled(), "Notifications should be disabled"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_notify_already_disabled_connected(vpn_protocol):
    lib.set_vpn_protocol(vpn_protocol)

    with lib.Defer(sh_no_tty.nordvpn.disconnect):
        sh_no_tty.nordvpn.connect()

        assert not settings.is_notify_enabled(), "Notifications should be disabled"

        output = sh_no_tty.nordvpn.set.notify(CliToggle.OFF)
        assert notify.NOTIFY_MSG_ERROR_ALREADY_DISABLED in str(output), "Error message should indicate notifications are already disabled"
        assert not settings.is_notify_enabled(), "Notifications should be disabled"
