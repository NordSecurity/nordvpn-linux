import time

import pytest
import sh

import lib
from lib import daemon, network, settings, CliToggle, IS_NIGHTLY
from lib.shell import sh_no_tty
from lib.dynamic_parametrize import dynamic_parametrize
from lib import capture_utils
from test_routing import get_network_interface

pytestmark = pytest.mark.usefixtures("nordvpnd_scope_function")


def autoconnect_base_test(vpn_protocol, group):
    lib.set_vpn_protocol(vpn_protocol)

    output = sh_no_tty.nordvpn.set.autoconnect(CliToggle.ON, group)
    print(output)
    assert settings.MSG_AUTOCONNECT_ENABLE_SUCCESS in output, "Should show autoconnect enable success message"

    daemon.restart()
    daemon.wait_for_autoconnect()
    assert network.is_connected(), "Network should be connected after autoconnect"

    status_info = daemon.get_status_data()
    assert "Connected" in status_info["status"], "Status should show Connected"

    connection_target_correct, message = lib.verify_connection_target(group)
    assert connection_target_correct, message

    assert get_network_interface(vpn_protocol) in sh_no_tty.ip.a(), f"{get_network_interface(vpn_protocol)} should be present in `ip a` output"
    if vpn_protocol in lib.OVPN_VPN_PROTOCOLS:
        capture_utils.verify_ovpn_traffic(vpn_protocol)

    output = sh_no_tty.nordvpn.set.autoconnect(CliToggle.OFF)
    print(output)
    assert settings.MSG_AUTOCONNECT_DISABLE_SUCCESS in output, "Should show autoconnect disable success message"

    output = sh_no_tty.nordvpn.disconnect()
    print(output)
    assert lib.is_disconnect_successful(output), "Disconnect should be successful"
    assert network.is_disconnected(), "Network should be disconnected"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_autoconnect_default(vpn_protocol):
    """Manual TC: LVPN-6779"""

    autoconnect_base_test(vpn_protocol, "")


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_not_autoconnect(vpn_protocol):
    """Manual TC: LVPN-6780"""

    lib.set_vpn_protocol(vpn_protocol)

    with lib.Defer(lambda: sh_no_tty.nordvpn.set.autoconnect(CliToggle.OFF)):
        output = sh_no_tty.nordvpn.set.autoconnect(CliToggle.ON)
        print(output)

    daemon.restart()
    assert network.is_disconnected(), "Network should be disconnected when autoconnect is off"


@dynamic_parametrize(
    [
        "vpn_protocol", "group",
    ],
    ordered_source=[lib.VPN_PROTOCOLS],
    randomized_source=[lib.COUNTRIES + lib.COUNTRY_CODES],
    generate_all=IS_NIGHTLY,
    id_pattern="{vpn_protocol}-{group}",
)
def test_autoconnect_to_country(vpn_protocol, group):
    """Manual TC: LVPN-6781"""

    autoconnect_base_test(vpn_protocol, group)


@dynamic_parametrize(
    [
        "vpn_protocol", "group",
    ],
    ordered_source=[lib.VPN_PROTOCOLS],
    randomized_source=[lib.CITIES],
    generate_all=IS_NIGHTLY,
    id_pattern="{vpn_protocol}-{group}",
)
def test_autoconnect_to_city(vpn_protocol, group):
    """Manual TC: LVPN-6784"""

    autoconnect_base_test(vpn_protocol, group)


@dynamic_parametrize(
    [
        "vpn_protocol", "group",
    ],
    ordered_source=[lib.STANDARD_VPN_PROTOCOLS_NO_NORDWHISPER],
    randomized_source=[lib.ADDITIONAL_GROUPS],
    generate_all=IS_NIGHTLY,
    id_pattern="{vpn_protocol}-{group}",
)
def test_autoconnect_to_additional_group(vpn_protocol, group):
    """Manual TC: LVPN-6786"""

    autoconnect_base_test(vpn_protocol, group)


@dynamic_parametrize(
    [
        "vpn_protocol", "group",
    ],
    ordered_source=[lib.NORDWHISPER_VPN_PROTOCOL],
    randomized_source=[lib.ADDITIONAL_GROUPS_NORDWHISPER],
    generate_all=IS_NIGHTLY,
    id_pattern="{vpn_protocol}-{group}",
)
def test_nordwhisper_autoconnect_to_additional_group(vpn_protocol, group):
    """Manual TC: LVPN-6786"""

    autoconnect_base_test(vpn_protocol, group)


@pytest.mark.parametrize("group", lib.DEDICATED_IP_GROUPS)
@pytest.mark.parametrize("vpn_protocol", lib.STANDARD_VPN_PROTOCOLS_NO_NORDWHISPER)
def test_autoconnect_to_ovpn_group(vpn_protocol, group):
    """Manual TC: LVPN-6786"""

    autoconnect_base_test(vpn_protocol, group)


@pytest.mark.parametrize("group", lib.OBFUSCATED_GROUPS)
@pytest.mark.parametrize("vpn_protocol", lib.NORDWHISPER_VPN_PROTOCOL)
def test_autoconnect_to_obfuscated_group(vpn_protocol, group):
    """Manual TC: LVPN-6786"""

    autoconnect_base_test(vpn_protocol, group)


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_autoconnect_to_unavailable_groups(vpn_protocol):
    """Manual TC: LVPN-8431"""

    lib.set_vpn_protocol(vpn_protocol)

    unavailable_groups = daemon.get_unavailable_groups()

    for group in unavailable_groups:
        with pytest.raises(sh.ErrorReturnCode_1) as ex:
            sh_no_tty.nordvpn.set.autoconnect(CliToggle.ON, group)

        print(ex.value)
        assert lib.is_connect_unsuccessful(ex), "Connection should be unsuccessful"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS_BASIC2)
def test_autoconnect_off_after_set_defaults_with_autoconnect_enabled(vpn_protocol):
    lib.set_vpn_protocol(vpn_protocol)
    sh_no_tty.nordvpn.set.autoconnect(CliToggle.ON)
    sh_no_tty.nordvpn.set.defaults()
    daemon.restart()
    time.sleep(10)
    assert daemon.is_disconnected(), "Autoconnect should not work, after setting defaults"
