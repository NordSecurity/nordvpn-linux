import socket
from urllib.parse import urlparse

import pytest
import sh

import lib
from lib import (
    allowlist,
    firewall,
    network,
)
from lib.shell import sh_no_tty

pytestmark = pytest.mark.usefixtures("add_and_delete_random_route", "nordvpnd_scope_function")

CIDR_32 = "/32"


@pytest.mark.parametrize("subnet", lib.SUBNETS)
@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_allowlist_does_not_create_new_routes_when_adding_deleting_subnets_disconnected(vpn_protocol, subnet):
    """Manual TC: LVPN-8789"""

    lib.set_vpn_protocol(vpn_protocol)

    output_before_add = sh_no_tty.ip.route.show.table(firewall.IP_ROUTE_TABLE)
    allowlist.add_subnet_to_allowlist([subnet])
    assert not firewall.is_active(), "Subnet should not be active when disconnected"
    output_after_add = sh_no_tty.ip.route.show.table(firewall.IP_ROUTE_TABLE)
    allowlist.remove_subnet_from_allowlist([subnet])
    assert not firewall.is_active(), "Subnet should not be active when disconnected"

    output_after_delete = sh_no_tty.ip.route.show.table(firewall.IP_ROUTE_TABLE)

    assert str(output_before_add) == str(output_after_add), "Route table should not change after adding subnet"
    assert str(output_after_add) == str(output_after_delete), "Route table should not change after removing subnet"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_connect_allowlist_subnet(vpn_protocol):
    """Manual TC: LVPN-786"""

    lib.set_vpn_protocol(vpn_protocol)

    my_ip = network.get_external_device_ip()

    sh_no_tty.nordvpn.connect()
    assert network.is_connected(), "VPN should be connected"
    assert my_ip != network.get_external_device_ip(), "IP should change when connected"

    ip_provider_addresses = socket.gethostbyname_ex(urlparse(lib.API_EXTERNAL_IP).netloc)[2]
    ip_addresses_with_subnet = [ip + CIDR_32 for ip in ip_provider_addresses]
    allowlist.add_subnet_to_allowlist(ip_addresses_with_subnet)
    assert not firewall.is_ip_routed_via_VPN(ip_addresses_with_subnet), "Subnet should be active when connected"
    assert my_ip == network.get_external_device_ip(), "IP should return to original when subnet is allowlisted"

    sh_no_tty.nordvpn.disconnect()
    assert not firewall.is_active(), "Subnet should not be active when disconnected"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_allowlist_subnet_connect(vpn_protocol):
    """Manual TC: LVPN-8788"""

    lib.set_vpn_protocol(vpn_protocol)

    my_ip = network.get_external_device_ip()

    ip_provider_addresses = socket.gethostbyname_ex(urlparse(lib.API_EXTERNAL_IP).netloc)[2]
    ip_addresses_with_subnet = [ip + CIDR_32 for ip in ip_provider_addresses]

    allowlist.add_subnet_to_allowlist(ip_addresses_with_subnet)
    assert not firewall.is_active(), "Firewall should not be active when disconnected"

    sh_no_tty.nordvpn.connect()
    assert not firewall.is_ip_routed_via_VPN(ip_addresses_with_subnet), "Whitelisted address is not routed thru VPN"
    assert my_ip == network.get_external_device_ip(), "IP should return to original when subnet is allowlisted"

    sh_no_tty.nordvpn.disconnect()
    assert not firewall.is_active(), "Firewall is not active after disconnect"


@pytest.mark.parametrize("subnet", lib.SUBNETS)
@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_allowlist_subnet_twice_disconnected(vpn_protocol, subnet):
    """Manual TC: LVPN-3766"""

    lib.set_vpn_protocol(vpn_protocol)

    allowlist.add_subnet_to_allowlist([subnet])

    with pytest.raises(sh.ErrorReturnCode_1) as ex:
        sh_no_tty.nordvpn("allowlist", "add", "subnet", subnet)

    expected_message = allowlist.MSG_ALLOWLIST_SUBNET_ADD_ERROR % subnet
    assert expected_message in ex.value.stdout.decode("utf-8"), "Error message should indicate subnet add failed"
    assert str(sh_no_tty.nordvpn.settings()).count(subnet) == 1, "Subnet should appear once in settings"
    assert not firewall.is_active(), "Expected to have firewall empty after disconnect"


@pytest.mark.parametrize("subnet", lib.SUBNETS)
@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_allowlist_subnet_twice_connected(vpn_protocol, subnet):
    """Manual TC: LVPN-8786"""

    lib.set_vpn_protocol(vpn_protocol)

    sh_no_tty.nordvpn.connect()

    allowlist.add_subnet_to_allowlist([subnet])

    with pytest.raises(sh.ErrorReturnCode_1) as ex:
        sh_no_tty.nordvpn("allowlist", "add", "subnet", subnet)

    expected_message = allowlist.MSG_ALLOWLIST_SUBNET_ADD_ERROR % subnet
    assert expected_message in ex.value.stdout.decode("utf-8"), "Error message should indicate subnet add failed"
    assert str(sh_no_tty.nordvpn.settings()).count(subnet) == 1, "Subnet should appear once in settings"
    assert not firewall.is_ip_routed_via_VPN([subnet]), "Whitelisted IP is not routed thru the tunnel"

    sh_no_tty.nordvpn.disconnect()
    assert not firewall.is_active(), "Firewall is not active after VPN disconnect"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_allowlist_subnet_and_remove_disconnected(vpn_protocol):
    """Manual TC: LVPN-8788"""

    lib.set_vpn_protocol(vpn_protocol)

    ip_provider_addresses = socket.gethostbyname_ex(urlparse(lib.API_EXTERNAL_IP).netloc)[2]
    ip_addresses_with_subnet = [ip + CIDR_32 for ip in ip_provider_addresses]

    allowlist.add_subnet_to_allowlist(ip_addresses_with_subnet)
    assert not firewall.is_active(), "Firewall is not configured"

    allowlist.remove_subnet_from_allowlist(ip_addresses_with_subnet)
    assert not firewall.is_active(), "Firewall is not configured"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_allowlist_subnet_and_remove_connected(vpn_protocol):
    """Manual TC: LVPN-786"""

    # TODO: remove conditional timeout, once LVPN-10169 gets fixed
    timeout = 30 if vpn_protocol == "nordwhisper" else 5

    lib.set_vpn_protocol(vpn_protocol)

    my_ip = network.get_external_device_ip(timeout)

    sh_no_tty.nordvpn.connect()
    assert my_ip != network.get_external_device_ip(timeout), "IP should change when connected"

    ip_provider_addresses = socket.gethostbyname_ex(urlparse(lib.API_EXTERNAL_IP).netloc)[2]
    ip_addresses_with_subnet = [ip + CIDR_32 for ip in ip_provider_addresses]

    allowlist.add_subnet_to_allowlist(ip_addresses_with_subnet)
    assert not firewall.is_ip_routed_via_VPN(ip_addresses_with_subnet), "Whitelisted IP is not routet thru VPN"
    assert my_ip == network.get_external_device_ip(timeout), "IP should return to original when subnet is allowlisted"

    allowlist.remove_subnet_from_allowlist(ip_addresses_with_subnet)
    assert firewall.is_active() and firewall.is_ip_routed_via_VPN(ip_addresses_with_subnet), "Firewall is configured and whitelisted IP is routed thru the tunnel"
    assert my_ip != network.get_external_device_ip(timeout), "IP is not the real IP address"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
@pytest.mark.parametrize("subnet", lib.SUBNETS)
def test_allowlist_subnet_remove_nonexistent_disconnected(vpn_protocol, subnet):
    """Manual TC: LVPN-3766"""

    lib.set_vpn_protocol(vpn_protocol)

    with pytest.raises(sh.ErrorReturnCode_1) as ex:
        sh_no_tty.nordvpn("allowlist", "remove", "subnet", subnet)

    expected_message = allowlist.MSG_ALLOWLIST_SUBNET_REMOVE_ERROR % subnet
    assert expected_message in ex.value.stdout.decode("utf-8"), "Error message should indicate subnet remove failed"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
@pytest.mark.parametrize("subnet", lib.SUBNETS)
def test_allowlist_subnet_remove_nonexistent_connected(vpn_protocol, subnet):
    """Manual TC: LVPN-8786"""

    lib.set_vpn_protocol(vpn_protocol)

    sh_no_tty.nordvpn.connect()

    with pytest.raises(sh.ErrorReturnCode_1) as ex:
        sh_no_tty.nordvpn("allowlist", "remove", "subnet", subnet)

    expected_message = allowlist.MSG_ALLOWLIST_SUBNET_REMOVE_ERROR % subnet
    assert expected_message in ex.value.stdout.decode("utf-8"), "Error message should indicate subnet remove failed"
