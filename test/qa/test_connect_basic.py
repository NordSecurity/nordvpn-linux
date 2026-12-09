import random
import socket
import time

import pytest
import sh

import lib
from lib import capture_utils, daemon, network, server, CliToggle
from lib.shell import sh_no_tty
from test_routing import get_network_interface

pytestmark = pytest.mark.usefixtures("nordvpnd_scope_function")


CONNECT_ALIAS = [
    "connect",
    "c"
]


def get_alias() -> str:
    """
    This function randomly picks an alias from the predefined list 'CONNECT_ALIAS' and returns it.

    Returns:
        str: A randomly selected alias from CONNECT_ALIAS.
    """
    return random.choice(CONNECT_ALIAS)


def connect_base_test(connection_settings: str, connect_flag: str="", target: str="", name="", hostname=""):
    """
    Test basic NordVPN connection functionality.

    Executes a NordVPN connection command and verifies that the connection is
    established successfully with the expected network configuration.

    Args:
        connection_settings: Current protocol, that we expect the app to be using.
        connect_flag: Optional flag to pass to the nordvpn connect command, e.g. `--group`.
        target: Optional connection target (e.g., country, city, server).
        name: Optional expected name to verify in connection output message.
        hostname: Optional expected hostname to verify in connection output message.

    Raises:
        AssertionError: If the connection fails, the network interface is not
            present, the connection target is incorrect, or network is unavailable.
    """
    print(connection_settings)
    output = sh_no_tty.nordvpn(get_alias(), connect_flag, target, _tty_out=False)
    print(output)

    assert lib.is_connect_successful(output, name, hostname), "Connection should be successful"
    assert get_network_interface(connection_settings) in sh.ip.a(), f"{get_network_interface(connection_settings)} should be present in `ip a` output"
    connection_target_correct, message = lib.verify_connection_target(target)
    assert connection_target_correct, message
    assert network.is_available(), "Network should be available"


def disconnect_base_test():
    output = sh_no_tty.nordvpn.disconnect()
    print(output)
    assert lib.is_disconnect_successful(output), "Disconnect should be successful"
    assert network.is_disconnected(), "Network should be disconnected"
    assert "nordlynx" not in sh_no_tty.ip.a() and "nordtun" not in sh_no_tty.ip.a() and "qtun" not in sh_no_tty.ip.a(), "VPN interfaces should be removed"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_quick_connect(vpn_protocol):
    """Manual TC: LVPN-559, LVPN-530"""

    lib.set_vpn_protocol(vpn_protocol)

    connect_base_test(vpn_protocol)

    cap = capture_utils.BackgroundCapture("any", display_filter=f"ip.dst == {daemon.get_status_data()['ip']}")
    cap.start()
    network.generate_traffic(1)
    cap.stop()

    assert len(cap.packets) > 0, f"No packets captured for {vpn_protocol}"

    for p in cap.packets:
        if vpn_protocol == "nordwhisper" or vpn_protocol == "openvpn_tcp":
            assert p.ip.proto == capture_utils.IPProtocol.TCP, f"TCP packets should travel to VPN server, detected {p.ip.proto} instead"
        if vpn_protocol == "nordlynx" or vpn_protocol == "openvpn_udp":
            assert p.ip.proto == capture_utils.IPProtocol.UDP, f"UDP packets should travel to VPN server, detected {p.ip.proto} instead"

    disconnect_base_test()


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_connect_to_server_random_by_name(vpn_protocol):
    """Manual TC: LVPN-5800"""

    lib.set_vpn_protocol(vpn_protocol)

    server_info = server.get_hostname_by(vpn_protocol)
    connect_base_test(vpn_protocol, target=server_info.hostname.split(".")[0], name=server_info.name, hostname=server_info.hostname)
    disconnect_base_test()


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_quick_connect_double_disconnect(vpn_protocol):
    """Manual TC: LVPN-1058"""

    lib.set_vpn_protocol(vpn_protocol)

    for _ in range(2):
        connect_base_test(vpn_protocol)
        disconnect_base_test()


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_status_connected(vpn_protocol):
    """Manual TC: LVPN-676"""

    lib.set_vpn_protocol(vpn_protocol)

    assert network.is_disconnected(), "Network should be disconnected initially"
    assert "Disconnected" in sh_no_tty.nordvpn.status(), "Status should show Disconnected initially"

    server_info = server.get_hostname_by(vpn_protocol=vpn_protocol)
    sh_no_tty.nordvpn(get_alias(), server_info.hostname.split(".")[0])

    connect_time = time.monotonic()

    network.generate_traffic(retry=5)

    status_info = daemon.get_status_data()
    status_time = time.monotonic()

    print("status_info: " + str(status_info))
    print("actual_status: " + str(sh_no_tty.nordvpn.status()))

    assert "Connected" in status_info["status"], "Status should show Connected"

    assert server_info.hostname in status_info["hostname"], "Hostname should match connected server"
    assert server_info.name in status_info["server"], "Server name should match"

    assert socket.gethostbyname(server_info.hostname) in status_info["ip"], "IP address should match server"

    assert server_info.country in status_info["country"], "Country should match server location"
    assert server_info.city in status_info["city"], "City should match server location"

    assert status_info["protocol"] == lib.vpn_protocol_display_name(vpn_protocol), "Protocol should match current setting"

    transfer_received = float(status_info["transfer"].split(" ")[0])
    transfer_sent = float(status_info["transfer"].split(" ")[3])

    assert transfer_received >= 0, "Received transfer should be non-negative"
    assert transfer_sent > 0, "Sent transfer should be positive"

    time_connected = int(status_info["uptime"].split(" ")[0])
    time_passed = status_time - connect_time
    if "minute" in status_info["uptime"]:
        time_connected_seconds = int(status_info["uptime"].split(" ")[2])
        assert time_passed - 1 <= time_connected * 60 + time_connected_seconds <= time_passed + 1, "Uptime should be accurate"
    else:
        assert time_passed - 1 <= time_connected <= time_passed + 1, "Uptime should be accurate"

    disconnect_base_test()


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS_BASIC1)
def test_connect_to_post_quantum_server(vpn_protocol):
    """Manual TC: LVPN-5794"""

    lib.set_vpn_protocol(vpn_protocol)

    sh_no_tty.nordvpn.set.pq(CliToggle.ON)

    connect_base_test(vpn_protocol)

    assert "preshared key" in sh_no_tty.sudo.wg.show(), "Wireguard should have preshared key configured"

    disconnect_base_test()


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS_BASIC1)
def test_pq_off_after_set_defaults_with_pq_enabled(vpn_protocol):
    lib.set_vpn_protocol(vpn_protocol)
    sh_no_tty.nordvpn.set.pq(CliToggle.ON)
    lib.set_defaults_wrapped()
    with lib.Defer(sh_no_tty.nordvpn.disconnect):
        sh_no_tty.nordvpn.connect()
        assert "preshared key" not in sh_no_tty.sudo.wg.show(), "Wireguard should not have preshared key configured"
