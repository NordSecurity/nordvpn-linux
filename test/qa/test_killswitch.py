import subprocess

import pytest
import os
import glob
import time

from pathlib import Path

import lib
from lib import (
    daemon,
    firewall,
    login,
    logging,
    network,
    CliToggle,
    IS_NIGHTLY
)
from lib.dynamic_parametrize import dynamic_parametrize
from lib.log_reader import LogReader
from lib.shell import sh_no_tty

pytestmark = pytest.mark.usefixtures("nordvpnd_scope_module", "collect_logs")

PROJECT_ROOT = os.environ['WORKDIR']
DEB_PATH = glob.glob(f'{PROJECT_ROOT}/dist/app/deb/nordvpn_*amd64.deb')[0]

SNAP_PATH = None
if daemon.is_under_snap():
    SNAP_PATH = glob.glob(f'{PROJECT_ROOT}/dist/app/snap/nordvpn_*amd64.snap')[0]

MSG_KILLSWITCH_ON = "Kill Switch has been successfully set to 'enabled'."
MSG_KILLSWITCH_OFF = "Kill Switch has been successfully set to 'disabled'."


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_killswitch_on_disconnected(vpn_protocol):
    """Manual TC: LVPN-419"""

    lib.set_vpn_protocol(vpn_protocol)
    assert network.is_available(), "Network should be available"

    assert MSG_KILLSWITCH_ON in sh_no_tty.nordvpn.set.killswitch(CliToggle.ON), "Kill switch enable message should be shown"
    assert daemon.is_killswitch_on(), "Kill switch should be enabled"

    with lib.ErrorDefer(lambda: sh_no_tty.nordvpn.set.killswitch(CliToggle.OFF)):
        assert network.is_not_available(2), "Network should not be available when kill switch is on"

    assert MSG_KILLSWITCH_OFF in sh_no_tty.nordvpn.set.killswitch(CliToggle.OFF), "Kill switch disable message should be shown"
    assert not daemon.is_killswitch_on(), "Kill switch should be disabled"
    assert network.is_available(), "Network should be available"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_killswitch_on_connect(vpn_protocol):
    """Manual TC: LVPN-8707"""

    lib.set_vpn_protocol(vpn_protocol)
    assert network.is_available(), "Network should be available"

    assert MSG_KILLSWITCH_ON in sh_no_tty.nordvpn.set.killswitch(CliToggle.ON), "Kill switch enable message should be shown"
    assert daemon.is_killswitch_on(), "Kill switch should be enabled"

    with lib.ErrorDefer(lambda: sh_no_tty.nordvpn.set.killswitch(CliToggle.OFF)):
        assert network.is_not_available(2), "Network should not be available when kill switch is on"

        with lib.ErrorDefer(sh_no_tty.nordvpn.disconnect):
            output = sh_no_tty.nordvpn.connect()
            print(output)
            assert network.is_connected(), "Network should be connected"

    output = sh_no_tty.nordvpn.disconnect()
    print(output)

    with lib.ErrorDefer(lambda: sh_no_tty.nordvpn.set.killswitch(CliToggle.OFF)):
        assert network.is_not_available(2), "Network should not be available when kill switch is on"

    assert MSG_KILLSWITCH_OFF in sh_no_tty.nordvpn.set.killswitch(CliToggle.OFF), "Kill switch disable message should be shown"
    assert not daemon.is_killswitch_on(), "Kill switch should be disabled"
    assert network.is_available(), "Network should be available"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_killswitch_on_connected(vpn_protocol):
    """Manual TC: LVPN-1394"""

    lib.set_vpn_protocol(vpn_protocol)
    assert network.is_available(), "Network should be available"

    with lib.Defer(sh_no_tty.nordvpn.disconnect):
        output = sh_no_tty.nordvpn.connect()
        print(output)
        assert network.is_connected(), "Network should be connected"

        assert MSG_KILLSWITCH_ON in sh_no_tty.nordvpn.set.killswitch(CliToggle.ON), "Kill switch enable message should be shown"
        assert daemon.is_killswitch_on(), "Kill switch should be enabled"

    with lib.ErrorDefer(lambda: sh_no_tty.nordvpn.set.killswitch(CliToggle.OFF)):
        assert network.is_not_available(2), "Network should not be available when kill switch is on"

    assert MSG_KILLSWITCH_OFF in sh_no_tty.nordvpn.set.killswitch(CliToggle.OFF), "Kill switch disable message should be shown"
    assert not daemon.is_killswitch_on(), "Kill switch should be disabled"
    assert network.is_available(), "Network should be available"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_killswitch_off_connected(vpn_protocol):
    """Manual TC: LVPN-2195"""

    lib.set_vpn_protocol(vpn_protocol)
    assert network.is_available(), "Network should be available"

    assert MSG_KILLSWITCH_ON in sh_no_tty.nordvpn.set.killswitch(CliToggle.ON), "Kill switch enable message should be shown"
    assert daemon.is_killswitch_on(), "Kill switch should be enabled"

    with lib.ErrorDefer(lambda: sh_no_tty.nordvpn.set.killswitch(CliToggle.OFF)):
        assert network.is_not_available(2), "Network should not be available when kill switch is on"

        with lib.Defer(sh_no_tty.nordvpn.disconnect):
            output = sh_no_tty.nordvpn.connect()
            print(output)
            assert network.is_connected(), "Network should be connected"

            assert MSG_KILLSWITCH_OFF in sh_no_tty.nordvpn.set.killswitch(CliToggle.OFF), "Kill switch disable message should be shown"
            assert not daemon.is_killswitch_on(), "Kill switch should be disabled"
            assert network.is_available(), "Network should be available"

    assert network.is_available(), "Network should be available"


@dynamic_parametrize(
    [
        "vpn_protocol_from",
        "vpn_protocol_to",
    ],
    ordered_source=[lib.VPN_PROTOCOLS],
    randomized_source=[lib.VPN_PROTOCOLS],
    generate_all=IS_NIGHTLY,
    id_pattern="{vpn_protocol_from}-"
               "{vpn_protocol_to}",
)
def test_killswitch_reconnect(vpn_protocol_from, vpn_protocol_to):
    """Manual TC: LVPN-8716"""

    lib.set_vpn_protocol(vpn_protocol_from)
    assert network.is_available(), "Network should be available"

    assert MSG_KILLSWITCH_ON in sh_no_tty.nordvpn.set.killswitch(CliToggle.ON), "Kill switch enable message should be shown"
    assert daemon.is_killswitch_on(), "Kill switch should be enabled"

    with lib.ErrorDefer(lambda: sh_no_tty.nordvpn.set.killswitch(CliToggle.OFF)):
        assert network.is_not_available(2), "Network should not be available when kill switch is on"

        with lib.ErrorDefer(sh_no_tty.nordvpn.disconnect):
            output = sh_no_tty.nordvpn.connect()
            print(output)
            assert network.is_connected(), "Network should be connected"

            lib.set_vpn_protocol(vpn_protocol_to)
            assert network.is_connected(), "Network should be connected after changing protocol"
            output = sh_no_tty.nordvpn.connect()
            print(output)
            assert network.is_connected(), "Network should be connected"

    output = sh_no_tty.nordvpn.disconnect()
    print(output)
    assert daemon.is_disconnected(), "Daemon should be disconnected"

    with lib.ErrorDefer(lambda: sh_no_tty.nordvpn.set.killswitch(CliToggle.OFF)):
        assert network.is_not_available(2), "Network should not be available when kill switch is on"

    assert MSG_KILLSWITCH_OFF in sh_no_tty.nordvpn.set.killswitch(CliToggle.OFF), "Kill switch disable message should be shown"
    assert not daemon.is_killswitch_on(), "Kill switch should be disabled"
    assert network.is_available(), "Network should be available"


# Test for 3.8.7 hotfix. Account and login commands would not work when killswitch is on
# Issue 441
def test_fancy_transport():
    """Manual TC: LVPN-8717"""

    sh_no_tty.nordvpn.logout()
    output = sh_no_tty.nordvpn.set.killswitch(CliToggle.ON)
    assert MSG_KILLSWITCH_ON in output, "Kill switch enable message should be shown"

    output = login.login_as("default")
    print(output)
    assert "Welcome to NordVPN!" in output, "Login should show welcome message"

    with lib.ErrorDefer(lambda: sh_no_tty.nordvpn.set.killswitch(CliToggle.OFF)):
        output = sh_no_tty.nordvpn.account()
        print(output)
        assert "Account information" in output, "Account command should display account information"

    sh_no_tty.nordvpn.set.killswitch(CliToggle.OFF)
    assert network.is_available(), "Network should be available"


# This test assumes being run on docker
@pytest.mark.skipif(not Path("/.dockerenv").exists() and not Path("/vagrant").exists(), reason="Test must be executed in either a Docker or Vagrant environment")
def test_killswitch_on_after_update():
    sh_no_tty.nordvpn.set.killswitch(CliToggle.ON)
    assert daemon.is_killswitch_on(), "Kill switch should be enabled"
    logging.log(f"Settings before update {sh_no_tty.nordvpn.settings()}")
    assert network.is_not_available(2), "Network should not be available when kill switch is on"

    if daemon.is_under_snap():
        # Need to kill norduserd, as otherwise we cannot install Snap package on top
        pid = sh_no_tty.pgrep("norduserd").strip()
        sh_no_tty.sudo.kill("-9", pid)
        sh_no_tty.sudo.snap.install("--dangerous", SNAP_PATH)
    else:
        # Mocking ps to pretend as if we are in an initd system
        with lib.Defer(lambda: sh_no_tty.sudo.mv("/usr/bin/pso", "/usr/bin/ps")):
            sh_no_tty.sudo.mv("/usr/bin/ps", "/usr/bin/pso")
            sh_no_tty.sudo.cp("/etc/mock_ps.sh", "/usr/bin/ps")
            sh_no_tty.sudo.dpkg("-i", DEB_PATH)
    daemon.wait_until_daemon_is_running()
    logging.log(f"Settings after app update {sh_no_tty.nordvpn.settings()}")
    assert network.is_not_available(2), "Network should not be available when kill switch is on"
    assert daemon.is_killswitch_on(), "Kill switch should remain enabled after update"
    sh_no_tty.nordvpn.set.killswitch(CliToggle.OFF)
    assert network.is_available(), "Network should be available"


@pytest.mark.skipif(daemon.is_under_snap(), reason="TODO: LVPN-11038")
def test_nc_mqtt_connection_with_killswitch():
    """
    Verify MQTT Notification Centre connects successfully when kill switch is enabled.

    This test ensures that the NC client's socket has fwmark set correctly,
    allowing it to bypass kill switch firewall rules.
    """
    daemon_log_reader = LogReader(logging.FILE)

    assert network.is_available(), "Network should be available before test"

    # Enable kill switch - blocks all non-marked traffic
    output = sh_no_tty.nordvpn.set.killswitch(CliToggle.ON)
    assert MSG_KILLSWITCH_ON in output, "Kill switch enable message should be shown"
    assert daemon.is_killswitch_on(), "Kill switch should be enabled"

    with lib.ErrorDefer(lambda: sh_no_tty.nordvpn.set.killswitch(CliToggle.OFF)):
        # Verify network is blocked for regular traffic
        assert network.is_not_available(2), "Network should be blocked by kill switch"

        # Get cursor position before triggering NC reconnection
        cursor = daemon_log_reader.get_cursor()

        # Restart daemon to trigger fresh NC connection attempt
        # NC client starts on daemon startup when user is logged in
        daemon.restart()

        # Wait for NC connection success message in logs
        # NC should connect despite kill switch because its sockets have fwmark set
        nc_connected = daemon_log_reader.wait_for_messages(
            messages=["[NC] Connected"],
            cursor=cursor,
            timeout=90,
            interval=3,
        )

        if not nc_connected:
            # Collect NC logs for debugging on failure
            partial_log = daemon_log_reader.get_partial_log(cursor)
            nc_logs = [line for line in partial_log.splitlines() if "[NC]" in line]
            logging.log(f"NC logs during test: {nc_logs}")

        assert nc_connected, "NC client should connect successfully with kill switch enabled"

    # Cleanup
    output = sh_no_tty.nordvpn.set.killswitch(CliToggle.OFF)
    assert MSG_KILLSWITCH_OFF in output, "Kill switch disable message should be shown"
    assert network.is_available(), "Network should be available after test"


@pytest.mark.skipif(daemon.is_under_snap(), reason="Passing args to Snap daemon not possible.")
def test_killswitch_mode_daemon():
    sh_no_tty.nordvpn.set.killswitch(CliToggle.ON)
    daemon.stop()
    daemon.start_with_arg("--killswitch-mode")
    assert firewall.is_active(), "Firewall should have been setup by the killswitch mode daemon"
    assert network.is_not_available(), "Killswitch should be blocking network"
    assert not daemon.is_running(), "Killswitch mode daemon should stop running after setting up the firewall"
    daemon.start()
    assert firewall.is_active(), "Firewall should still be up after running regular daemon"
    assert network.is_not_available(), "Killswitch should still be blocking network after running regular daemon"
    sh_no_tty.nordvpn.set.killswitch(CliToggle.OFF)
    assert network.is_available(), "Network should be available"


def test_killswitch_autoconnect_to_fastest():
    device_country = network.get_external_device_country()
    assert device_country in ["Germany", "Finland"], "Perhaps device country changed?"
    sh_no_tty.nordvpn.set.killswitch(CliToggle.ON)
    sh_no_tty.nordvpn.set.autoconnect(CliToggle.ON)
    daemon.restart()
    start_time =  time.monotonic()
    daemon.wait_for_autoconnect()
    duration = time.monotonic() - start_time
    assert duration < 7, "Autoconnect with killswitch on should connect in less than 7 seconds"
    status_data = daemon.get_status_data()
    # list of closest countries that surround Germany
    assert status_data["country"] in lib.QUICK_CONNECT_COUNTRIES, "Fastest server should be in the same country"
    sh_no_tty.nordvpn.set.killswitch(CliToggle.OFF)
    sh_no_tty.nordvpn.set.autoconnect(CliToggle.OFF)


@pytest.mark.skipif(daemon.is_under_snap(), reason="feature is not supported on snap")
def test_killswitch_on_during_restart():
    sh_no_tty.nordvpn.set.killswitch(CliToggle.ON)
    daemon.non_blocking_restart()
    for _ in range(5):
        # doing five consecutive checks, to see if the table is not gone during the stopping and restarting
        assert firewall.is_active()
    assert network.is_not_available()
    sh_no_tty.nordvpn.set.killswitch(CliToggle.OFF)
    assert network.is_available(), "Network should be available"


def test_killswitch_lan():
    """
    Verify LAN device reachability under different settings:

    - Kill Switch only: gateway not reachable
    - Kill Switch + LAN Discovery: gateway reachable
    """
    def is_host_reachable(host: str, retry: int = 1, delay: int = 1):
        work_dir = os.environ.get("WORKDIR")
        result = subprocess.run(
            ["python3", f"{work_dir}/test/qa/scripts/is_host_alive.py", host, str(retry), str(delay)],
            capture_output=True,
            text=True
        )
        return "True" in result.stdout

    qapeer_ip = firewall.IP

    assert is_host_reachable(qapeer_ip), "LAN device should be reachable"
    with lib.Defer(lambda: sh_no_tty.nordvpn.set.killswitch(CliToggle.OFF)):
        sh_no_tty.nordvpn.set.killswitch(CliToggle.ON)
        assert not is_host_reachable(qapeer_ip), "LAN device should not be reachable with Kill Switch enabled"
        with lib.Defer(lambda: sh_no_tty.nordvpn.set("lan-discovery", CliToggle.OFF)):
            sh_no_tty.nordvpn.set("lan-discovery", CliToggle.ON)
            assert is_host_reachable(qapeer_ip), "LAN device should be reachable with Kill Switch enabled and LAN Discovery enabled"
