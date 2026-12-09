import random

import pytest
import sh

import lib
from lib import allowlist, firewall
from lib.dynamic_parametrize import dynamic_parametrize
from lib.shell import sh_no_tty

pytestmark = pytest.mark.usefixtures("add_and_delete_random_route", "nordvpnd_scope_function")


def setup_module(module):  # noqa: ARG001
    firewall.setup_port_sock_server(None)


def test_allowlist_add_multiple_ports_cli_output():
    """Test adding multiple ports to allowlist and verify CLI output reflects the changes."""
    allowlist.add_ports_to_allowlist([lib.Port("3000", lib.Protocol.UDP)])
    allowlist.add_ports_to_allowlist([lib.Port("5000", lib.Protocol.TCP)])
    allowlist.add_ports_to_allowlist([lib.Port("6000", lib.Protocol.ALL)])

    port_list = allowlist.get_allow_list_ports()
    assert len(port_list) == 3, "Allowlist should contain 3 ports"


def test_allowlist_add_multiple_port_ranges_cli_output():
    """Test adding multiple port ranges to allowlist and verify CLI output reflects the changes."""
    allowlist.add_ports_to_allowlist([lib.Port("3000:3010", lib.Protocol.UDP)])
    allowlist.add_ports_to_allowlist([lib.Port("5000:5010", lib.Protocol.TCP)])
    allowlist.add_ports_to_allowlist([lib.Port("6000:6010", lib.Protocol.ALL)])

    port_list = allowlist.get_allow_list_ports()
    assert len(port_list) == 3, "Allowlist should contain 3 ports"


@dynamic_parametrize(
    [
        "port",
        "vpn_protocol",
    ],
    ordered_source=[lib.PORTS + lib.PORTS_RANGE],
    randomized_source=[lib.VPN_PROTOCOLS],
    id_pattern="{port.protocol}-{port.value}-{vpn_protocol}",
    always_pair=lib.VPN_PROTOCOLS_BASIC1[0],
)
def test_allowlist_does_not_create_new_routes_when_adding_deleting_port_disconnected(vpn_protocol, port):
    """Manual TC: LVPN-8956"""

    lib.set_vpn_protocol(vpn_protocol)
    output_before_add = sh_no_tty.ip.route.show.table(firewall.IP_ROUTE_TABLE)
    allowlist.add_ports_to_allowlist([port])
    assert not firewall.is_active(), "Firewall is not configured"
    output_after_add = sh_no_tty.ip.route.show.table(firewall.IP_ROUTE_TABLE)
    allowlist.remove_ports_from_allowlist([port])
    assert not firewall.is_active(), "Firewall is not configured"
    output_after_delete = sh_no_tty.ip.route.show.table(firewall.IP_ROUTE_TABLE)

    assert str(output_before_add) == str(output_after_add), "Route table should not change after adding port"
    assert str(output_after_add) == str(output_after_delete), "Route table should not change after removing port"


@dynamic_parametrize(
    [
        "port",
        "vpn_protocol",
    ],
    ordered_source=[lib.PORTS + lib.PORTS_RANGE],
    randomized_source=[lib.VPN_PROTOCOLS],
    id_pattern="{port.protocol}-{port.value}-{vpn_protocol}",
    always_pair=lib.VPN_PROTOCOLS_BASIC1[0],
)
def test_allowlist_does_not_create_new_routes_when_adding_deleting_port_connected(vpn_protocol, port):
    """Manual TC: LVPN-8957"""
    lib.set_vpn_protocol(vpn_protocol)

    sh_no_tty.nordvpn.connect()

    output_before_add = sh_no_tty.ip.route.show.table(firewall.IP_ROUTE_TABLE)
    allowlist.add_ports_to_allowlist([port])
    assert firewall.is_source_port_reachable([port]), "Whitelisted port is sending traffic outside of the tunnel"
    output_after_add = sh_no_tty.ip.route.show.table(firewall.IP_ROUTE_TABLE)
    allowlist.remove_ports_from_allowlist([port])
    assert not firewall.is_source_port_reachable([port]), "Port is sending traffic thru the tunnel"

    output_after_delete = sh_no_tty.ip.route.show.table(firewall.IP_ROUTE_TABLE)

    assert str(output_before_add) == str(output_after_add), "Route table should not change after adding port"
    assert str(output_after_add) == str(output_after_delete), "Route table should not change after removing port"


@dynamic_parametrize(
    [
        "port",
        "vpn_protocol",
    ],
    ordered_source=[lib.PORTS],
    randomized_source=[lib.VPN_PROTOCOLS],
    id_pattern="{port.protocol}-{port.value}-{vpn_protocol}",
    always_pair=lib.VPN_PROTOCOLS_BASIC1[0],
)
def test_allowlist_port_twice_disconnected(vpn_protocol, port):
    """Manual TC: LVPN-8958"""

    lib.set_vpn_protocol(vpn_protocol)

    allowlist.add_ports_to_allowlist([port])

    with pytest.raises(sh.ErrorReturnCode_1) as ex:
        if port.protocol == lib.Protocol.ALL:
            sh_no_tty.nordvpn("allowlist", "add", "port", port.value)
        else:
            sh_no_tty.nordvpn("allowlist", "add", "port", port.value, "protocol", port.protocol)

    expected_message = allowlist.MSG_ALLOWLIST_PORT_ADD_ERROR % (port.value, port.protocol)
    assert expected_message in ex.value.stdout.decode("utf-8"), "Error message should indicate port add failed"
    assert str(sh_no_tty.nordvpn.settings()).count(port.value) == 1, "Port should appear once in settings"
    assert not firewall.is_active() and firewall.is_source_port_reachable([port]), "Firewall is not configured and traffic from port is not blocked"


@dynamic_parametrize(
    [
        "port",
        "vpn_protocol",
    ],
    ordered_source=[lib.PORTS],
    randomized_source=[lib.VPN_PROTOCOLS_BASIC2],
    id_pattern="{port.protocol}-{port.value}-{vpn_protocol}",
    always_pair=lib.VPN_PROTOCOLS_BASIC1[0],
)
def test_allowlist_port_twice_connected(vpn_protocol, port):
    """Manual TC: LVPN-8958"""

    lib.set_vpn_protocol(vpn_protocol)

    sh_no_tty.nordvpn.connect()
    assert not firewall.is_source_port_reachable([port])

    allowlist.add_ports_to_allowlist([port])

    with pytest.raises(sh.ErrorReturnCode_1) as ex:
        if port.protocol == lib.Protocol.ALL:
            sh_no_tty.nordvpn("allowlist", "add", "port", port.value)
        else:
            sh_no_tty.nordvpn("allowlist", "add", "port", port.value, "protocol", port.protocol)

    expected_message = allowlist.MSG_ALLOWLIST_PORT_ADD_ERROR % (port.value, port.protocol)
    assert expected_message in ex.value.stdout.decode("utf-8"), "Error message should indicate port add failed"
    assert str(sh_no_tty.nordvpn.settings()).count(port.value) == 1, "Port should appear once in settings"
    assert firewall.is_active() and firewall.is_source_port_reachable([port]), "Firewall is configured and traffic from the port is reachable"

    sh_no_tty.nordvpn.disconnect()
    assert not firewall.is_active() and firewall.is_source_port_reachable([port]), "Firewall is not configured and traffic from the port is reachable"


@dynamic_parametrize(
    [
        "port",
        "vpn_protocol",
    ],
    ordered_source=[lib.PORTS + lib.PORTS_RANGE],
    randomized_source=[lib.VPN_PROTOCOLS],
    id_pattern="{port.protocol}-{port.value}-{vpn_protocol}",
    always_pair=lib.VPN_PROTOCOLS_BASIC1[0],
)
def test_allowlist_port_and_remove_disconnected(vpn_protocol, port):
    """Manual TC: LVPN-8959"""

    lib.set_vpn_protocol(vpn_protocol)

    allowlist.add_ports_to_allowlist([port])
    assert not firewall.is_active() and firewall.is_source_port_reachable([port]), "Firewall is not configured and traffic from the port is reachable"

    allowlist.remove_ports_from_allowlist([port])
    assert not firewall.is_active() and firewall.is_source_port_reachable([port]), "Firewall is not configured and traffic from the port is reachable"


@dynamic_parametrize(
    [
        "port",
        "vpn_protocol",
    ],
    ordered_source=[lib.PORTS + lib.PORTS_RANGE],
    randomized_source=[lib.VPN_PROTOCOLS],
    id_pattern="{port.protocol}-{port.value}-{vpn_protocol}",
    always_pair=lib.VPN_PROTOCOLS_BASIC1[0],
)
def test_allowlist_port_and_remove_connected(vpn_protocol, port):
    """Manual TC: LVPN-8959"""

    lib.set_vpn_protocol(vpn_protocol)

    sh_no_tty.nordvpn.connect()
    assert not firewall.is_source_port_reachable([port])

    allowlist.add_ports_to_allowlist([port])
    assert firewall.is_source_port_reachable([port]), "Traffic from the port is reachable"

    allowlist.remove_ports_from_allowlist([port])
    assert firewall.is_active() and not firewall.is_source_port_reachable([port]), "Firewall is configured and traffic from the port is blocked"


@dynamic_parametrize(
    [
        "port",
        "vpn_protocol",
    ],
    ordered_source=[lib.PORTS],
    randomized_source=[lib.VPN_PROTOCOLS],
    id_pattern="{port.protocol}-{port.value}-{vpn_protocol}",
    always_pair=lib.VPN_PROTOCOLS_BASIC1[0],
)
def test_allowlist_port_remove_nonexistent_disconnected(vpn_protocol, port):
    """Manual TC: LVPN-8960"""

    lib.set_vpn_protocol(vpn_protocol)

    with pytest.raises(sh.ErrorReturnCode_1) as ex:
        if port.protocol == lib.Protocol.ALL:
            sh_no_tty.nordvpn("allowlist", "remove", "port", port.value)
        else:
            sh_no_tty.nordvpn("allowlist", "remove", "port", port.value, "protocol", port.protocol)

    expected_message = allowlist.MSG_ALLOWLIST_PORT_REMOVE_ERROR % (port.value, port.protocol)
    assert expected_message in ex.value.stdout.decode("utf-8"), "Error message should indicate port remove failed"


@dynamic_parametrize(
    [
        "port",
        "vpn_protocol",
    ],
    ordered_source=[lib.PORTS],
    randomized_source=[lib.VPN_PROTOCOLS],
    id_pattern="{port.protocol}-{port.value}-{vpn_protocol}",
    always_pair=lib.VPN_PROTOCOLS_BASIC1[0],
)
def test_allowlist_port_remove_nonexistent_connected(vpn_protocol, port):
    """Manual TC: LVPN-8960"""

    lib.set_vpn_protocol(vpn_protocol)

    sh_no_tty.nordvpn.connect()

    with pytest.raises(sh.ErrorReturnCode_1) as ex:
        if port.protocol == lib.Protocol.ALL:
            sh_no_tty.nordvpn("allowlist", "remove", "port", port.value)
        else:
            sh_no_tty.nordvpn("allowlist", "remove", "port", port.value, "protocol", port.protocol)

    expected_message = allowlist.MSG_ALLOWLIST_PORT_REMOVE_ERROR % (port.value, port.protocol)
    assert expected_message in ex.value.stdout.decode("utf-8"), "Error message should indicate port remove failed"


@dynamic_parametrize(
    [
        "port",
        "vpn_protocol",
    ],
    ordered_source=[lib.PORTS_RANGE],
    randomized_source=[lib.VPN_PROTOCOLS],
    id_pattern="{port.protocol}-{port.value}-{vpn_protocol}",
    always_pair=lib.VPN_PROTOCOLS_BASIC1[0],
)
def test_allowlist_port_range_remove_nonexistent_disconnected(vpn_protocol, port):
    """Manual TC: LVPN-8961"""

    port_range = port.value.split(":")

    lib.set_vpn_protocol(vpn_protocol)

    with pytest.raises(sh.ErrorReturnCode_1) as ex:
        if port.protocol == lib.Protocol.ALL:
            sh_no_tty.nordvpn("allowlist", "remove", "ports", port_range[0], port_range[1])
        else:
            sh_no_tty.nordvpn("allowlist", "remove", "ports", port_range[0], port_range[1], "protocol", port.protocol)

    expected_message = allowlist.MSG_ALLOWLIST_PORT_RANGE_REMOVE_ERROR % (port.value.replace(":", " - "), port.protocol)
    assert expected_message in ex.value.stdout.decode("utf-8"), "Error message should indicate port range remove failed"


@dynamic_parametrize(
    [
        "port",
        "vpn_protocol",
    ],
    ordered_source=[lib.PORTS_RANGE],
    randomized_source=[lib.VPN_PROTOCOLS],
    id_pattern="{port.protocol}-{port.value}-{vpn_protocol}",
    always_pair=lib.VPN_PROTOCOLS_BASIC1[0],
)
def test_allowlist_port_range_remove_nonexistent_connected(vpn_protocol, port):
    """Manual TC: LVPN-8961"""

    port_range = port.value.split(":")

    lib.set_vpn_protocol(vpn_protocol)

    sh_no_tty.nordvpn.connect()

    with pytest.raises(sh.ErrorReturnCode_1) as ex:
        if port.protocol == lib.Protocol.ALL:
            sh_no_tty.nordvpn("allowlist", "remove", "ports", port_range[0], port_range[1])
        else:
            sh_no_tty.nordvpn("allowlist", "remove", "ports", port_range[0], port_range[1], "protocol", port.protocol)

    expected_message = allowlist.MSG_ALLOWLIST_PORT_RANGE_REMOVE_ERROR % (port.value.replace(":", " - "), port.protocol)
    assert expected_message in ex.value.stdout.decode("utf-8"), "Error message should indicate port range remove failed"


@dynamic_parametrize(
    [
        "port",
        "vpn_protocol",
    ],
    ordered_source=[lib.PORTS_RANGE],
    randomized_source=[lib.VPN_PROTOCOLS],
    id_pattern="{port.protocol}-{port.value}-{vpn_protocol}",
    always_pair=lib.VPN_PROTOCOLS_BASIC1[0],
)
def test_allowlist_port_range_twice_disconnected(vpn_protocol, port):
    """Manual TC: LVPN-8962"""

    lib.set_vpn_protocol(vpn_protocol)

    for _ in range(2):
        allowlist.add_ports_to_allowlist([port])

    assert not firewall.is_active() and firewall.is_source_port_reachable([port]), "Firewall is not configured and traffic from the port is reachable"


@dynamic_parametrize(
    [
        "port",
        "vpn_protocol",
    ],
    ordered_source=[lib.PORTS_RANGE],
    randomized_source=[lib.VPN_PROTOCOLS],
    id_pattern="{port.protocol}-{port.value}-{vpn_protocol}",
    always_pair=lib.VPN_PROTOCOLS_BASIC1[0],
)
def test_allowlist_port_range_twice_connected(vpn_protocol, port):
    """Manual TC: LVPN-8962"""

    lib.set_vpn_protocol(vpn_protocol)

    sh_no_tty.nordvpn.connect()

    for _ in range(2):
        allowlist.add_ports_to_allowlist([port])

    assert firewall.is_active() and firewall.is_source_port_reachable([port]), "Firewall is configured and traffic from the port is reachable"


@dynamic_parametrize(
    [
        "port",
        "vpn_protocol",
    ],
    ordered_source=[lib.PORTS_RANGE],
    randomized_source=[lib.VPN_PROTOCOLS],
    id_pattern="{port.protocol}-{port.value}-{vpn_protocol}",
    always_pair=lib.VPN_PROTOCOLS_BASIC1[0],
)
def test_allowlist_port_range_when_port_from_range_already_allowlisted_disconnected(vpn_protocol, port):
    """Manual TC: LVPN-8963"""

    port_range = port.value.split(":")
    random_port_from_port_range = str(random.randint(int(port_range[0]), int(port_range[1])))

    lib.set_vpn_protocol(vpn_protocol)

    already_allowlisted_port = lib.Port(random_port_from_port_range, port.protocol)
    allowlist.add_ports_to_allowlist([already_allowlisted_port])
    assert not firewall.is_active() and firewall.is_source_port_reachable([already_allowlisted_port]), "Firewall is not configured and traffic from the port is reachable"

    allowlist.add_ports_to_allowlist([port])
    assert not firewall.is_active() and firewall.is_source_port_reachable([already_allowlisted_port]), "Firewall is not configured and traffic from the port is reachable"


@dynamic_parametrize(
    [
        "port",
        "vpn_protocol",
    ],
    ordered_source=[lib.PORTS_RANGE],
    randomized_source=[lib.VPN_PROTOCOLS],
    id_pattern="{port.protocol}-{port.value}-{vpn_protocol}",
    always_pair=lib.VPN_PROTOCOLS_BASIC1[0],
)
def test_allowlist_port_range_when_port_from_range_already_allowlisted_connected(vpn_protocol, port):
    """Manual TC: LVPN-8963"""

    port_range = port.value.split(":")
    random_port_from_port_range = str(random.randint(int(port_range[0]), int(port_range[1])))

    lib.set_vpn_protocol(vpn_protocol)

    sh_no_tty.nordvpn.connect()

    already_allowlisted_port = lib.Port(random_port_from_port_range, port.protocol)
    allowlist.add_ports_to_allowlist([already_allowlisted_port])
    assert firewall.is_source_port_reachable([already_allowlisted_port]), "Traffic from the port is reachable"

    allowlist.add_ports_to_allowlist([port])
    assert firewall.is_active() and firewall.is_source_port_reachable([port]) and firewall.is_source_port_reachable([already_allowlisted_port]), (
        "Firewall is configured and traffic from the whitelisted ports is not blocked"
    )
