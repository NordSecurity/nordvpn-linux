import time

import pytest

import lib
from lib import allowlist, daemon, firewall, network, settings, CliToggle
from lib.shell import sh_no_tty

pytestmark = pytest.mark.usefixtures("add_and_delete_random_route", "nordvpnd_scope_function")


def get_network_interface(vpn_protocol):
    if vpn_protocol.startswith("openvpn"):
        return "nordtun"
    if vpn_protocol == "nordwhisper":
        return "qtun"
    return "nordlynx"


SUBNET_1 = "2.2.2.2"
SUBNET_2 = "3.3.3.3"
SUBNET_3 = "4.4.4.4"

MSG_ROUTING_OFF = "Routing is set to 'disabled' successfully."
MSG_ROUTING_ON = "Routing is set to 'enabled' successfully."
MSG_ROUTING_OFF_ALREADY = "Routing is already set to 'disabled'."
MSG_ROUTING_ON_ALREADY = "Routing is already set to 'enabled'."
MSG_ROUTING_USED_BY_MESH = "Routing is currently used by Meshnet. Disable it first."


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_routing_enabled_connect(vpn_protocol):
    """Manual TC: LVPN-898"""

    lib.set_vpn_protocol(vpn_protocol)

    allowlist.add_subnet_to_allowlist([f"{SUBNET_1}/32", f"{SUBNET_2}/32", f"{SUBNET_3}/32"])

    print(sh_no_tty.nordvpn.connect())
    assert network.is_available(), "Network should be available when connected"

    assert "fwmark" in sh_no_tty.ip.rule.show.table(firewall.IP_ROUTE_TABLE), "fwmark should be in policy rules"

    policy_rules = sh_no_tty.ip.rule.show()
    assert SUBNET_1 in policy_rules, f"Subnet {SUBNET_1} should be in policy rules"
    assert SUBNET_2 in policy_rules, f"Subnet {SUBNET_2} should be in policy rules"
    assert SUBNET_3 in policy_rules, f"Subnet {SUBNET_3} should be in policy rules"

    policy_routes = sh_no_tty.ip.route.show.table(firewall.IP_ROUTE_TABLE)
    assert get_network_interface(vpn_protocol) in policy_routes, "Network interface should be in policy routes"

    assert settings.is_routing_enabled(), "Routing should be enabled"


@pytest.mark.skip("LVPN-3273; LVPN-1574")
@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_routing_disabled_connect(vpn_protocol):
    """Manual TC: LVPN-900"""

    lib.set_vpn_protocol(vpn_protocol)

    allowlist.add_subnet_to_allowlist([f"{SUBNET_1}/32"])

    assert MSG_ROUTING_OFF in sh_no_tty.nordvpn.set.routing(CliToggle.OFF), "Routing should be disabled successfully"
    assert not settings.is_routing_enabled(), "Routing should be disabled"

    print(sh_no_tty.nordvpn.connect())

    assert network.is_not_available(), "Network should not be available when routing is disabled"

    assert "fwmark" not in sh_no_tty.ip.rule.show.table(firewall.IP_ROUTE_TABLE), "fwmark should not be in policy rules when routing is disabled"
    assert SUBNET_1 not in sh_no_tty.ip.route(), f"Subnet {SUBNET_1} should not be in routes when routing is disabled"

    assert get_network_interface(vpn_protocol) not in sh_no_tty.ip.route.show.table(firewall.IP_ROUTE_TABLE), "Network interface should not be in policy routes when routing is disabled"

    assert MSG_ROUTING_ON_ALREADY in sh_no_tty.nordvpn.set.routing(CliToggle.ON), "Routing should be enabled (already was enabled)"
    assert settings.is_routing_enabled(), "Routing should be enabled"


@pytest.mark.skip("LVPN-3273")
@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_connected_routing_disable_enable(vpn_protocol):
    """Manual TC: LVPN-714"""

    lib.set_vpn_protocol(vpn_protocol)

    print(sh_no_tty.nordvpn.connect())
    assert network.is_available(), "Network should be available when connected"

    assert MSG_ROUTING_OFF in sh_no_tty.nordvpn.set.routing(CliToggle.OFF), "Routing should be disabled successfully"
    assert not settings.is_routing_enabled(), "Routing should be disabled"
    assert get_network_interface(vpn_protocol) not in sh_no_tty.ip.route.show.table(firewall.IP_ROUTE_TABLE), "Network interface should not be in policy routes when routing is disabled"
    assert "mark" not in sh_no_tty.ip.rule(), "mark should not be in rules when routing is disabled"
    assert network.is_not_available(), "Network should not be available when routing is disabled"

    assert MSG_ROUTING_ON in sh_no_tty.nordvpn.set.routing(CliToggle.ON), "Routing should be enabled successfully"
    assert settings.is_routing_enabled(), "Routing should be enabled"
    assert get_network_interface(vpn_protocol) in sh_no_tty.ip.route.show.table(firewall.IP_ROUTE_TABLE), "Network interface should be in policy routes when routing is enabled"
    assert "mark" in sh_no_tty.ip.rule(), "mark should be in rules when routing is enabled"
    assert network.is_available(), "Network should be available when routing is enabled"


@pytest.mark.skip("LVPN-3273; LVPN-1574")
@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_connected_routing_enable_disable(vpn_protocol):
    """Manual TC: LVPN-716"""

    lib.set_vpn_protocol(vpn_protocol)

    assert MSG_ROUTING_OFF in sh_no_tty.nordvpn.set.routing(CliToggle.OFF), "Routing should be disabled successfully"
    assert not settings.is_routing_enabled(), "Routing should be disabled"

    print(sh_no_tty.nordvpn.connect())
    assert network.is_not_available(), "Network should not be available when routing is disabled"

    assert MSG_ROUTING_ON in sh_no_tty.nordvpn.set.routing(CliToggle.ON), "Routing should be enabled successfully"
    assert settings.is_routing_enabled(), "Routing should be enabled"
    assert get_network_interface(vpn_protocol) in sh_no_tty.ip.route.show.table(firewall.IP_ROUTE_TABLE), "Network interface should be in policy routes when routing is enabled"
    assert "mark" in sh_no_tty.ip.rule(), "mark should be in rules when routing is enabled"
    assert network.is_available(), "Network should be available when routing is enabled"

    assert MSG_ROUTING_OFF in sh_no_tty.nordvpn.set.routing(CliToggle.OFF), "Routing should be disabled successfully"
    assert not settings.is_routing_enabled(), "Routing should be disabled"
    assert get_network_interface(vpn_protocol) not in sh_no_tty.ip.route.show.table(firewall.IP_ROUTE_TABLE), "Network interface should not be in policy routes when routing is disabled"
    assert "mark" not in sh_no_tty.ip.rule(), "mark should not be in rules when routing is disabled"
    assert network.is_not_available(), "Network should not be available when routing is disabled"


@pytest.mark.skip("LVPN-4360")
@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS_BASIC1)
def test_meshnet_on_routing_disable(vpn_protocol):
    """Manual TC: LVPN-892"""

    lib.set_vpn_protocol(vpn_protocol)

    sh_no_tty.nordvpn.set.mesh(CliToggle.ON)
    assert MSG_ROUTING_USED_BY_MESH in sh_no_tty.nordvpn.set.routing(CliToggle.OFF), "Should not allow disabling routing when meshnet is enabled"
    assert settings.is_routing_enabled(), "Routing should remain enabled when meshnet is active"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_routing_already_enabled(vpn_protocol):
    """Manual TC: LVPN-8758"""

    lib.set_vpn_protocol(vpn_protocol)
    lib.set_routing(CliToggle.ON)

    assert MSG_ROUTING_ON_ALREADY in sh_no_tty.nordvpn.set.routing(CliToggle.ON), "Should show routing already enabled message"
    assert settings.is_routing_enabled(), "Routing should be enabled"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_routing_already_disabled(vpn_protocol):
    """Manual TC: LVPN-8759"""

    lib.set_vpn_protocol(vpn_protocol)
    lib.set_routing(CliToggle.OFF)

    assert MSG_ROUTING_OFF_ALREADY in sh_no_tty.nordvpn.set.routing(CliToggle.OFF), "Should show routing already disabled message"
    assert not settings.is_routing_enabled(), "Routing should be disabled"


@pytest.mark.skip("LVPN-3273")
@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_toggle_routing_in_the_middle_of_the_connection(vpn_protocol):
    """"Manual TC is unavailable since toggling routing mid-connection and validating dynamic ip rule/routing table changes requires automation to observe state transitions accurately."""

    lib.set_vpn_protocol(vpn_protocol)

    print(sh_no_tty.nordvpn.connect())

    routes = sh_no_tty.ip.route.show.table(firewall.IP_ROUTE_TABLE)
    rules = sh_no_tty.ip.rule()
    assert get_network_interface(vpn_protocol) in routes, "Network interface should be in policy routes when connected"
    assert "mark" in rules, "mark should be in rules when connected"
    assert network.is_available(), "Network should be available when connected"

    lib.set_routing(CliToggle.OFF)
    routes = sh_no_tty.ip.route.show.table(firewall.IP_ROUTE_TABLE)
    rules = sh_no_tty.ip.rule()
    assert get_network_interface(vpn_protocol) not in routes, "Network interface should not be in policy routes when routing is disabled"
    assert "mark" not in rules, "mark should not be in rules when routing is disabled"
    assert network.is_not_available(), "Network should not be available when routing is disabled"

    lib.set_routing(CliToggle.ON)
    routes = sh_no_tty.ip.route.show.table(firewall.IP_ROUTE_TABLE)
    rules = sh_no_tty.ip.rule()
    assert get_network_interface(vpn_protocol) in routes, "Network interface should be in policy routes when routing is enabled"
    assert "mark" in rules, "mark should be in rules when routing is enabled"
    assert network.is_available(), "Network should be available when routing is enabled"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_routing_when_iprule_already_exists(vpn_protocol):
    """"Manual TC is unavailable since this test manipulates low-level ip rule and routing table entries that cannot be reliably reproduced or validated without automation."""

    lib.set_vpn_protocol(vpn_protocol)

    print(sh_no_tty.nordvpn.connect())

    routes = sh_no_tty.ip.route.show.table(firewall.IP_ROUTE_TABLE)
    rules = sh_no_tty.ip.rule()
    assert f"default dev {get_network_interface(vpn_protocol)}" in routes, "Default route should include network interface when connected"
    assert "mark" in rules, "mark should be in rules when routing is enabled"
    assert network.is_available(), "Network should be available when connected"

    rule = []
    for line in rules:
        if "fwmark" in line:
            rule = line.split()[1:]

    print(sh_no_tty.nordvpn.disconnect())
    daemon.stop()

    with lib.Defer(lambda: sh_no_tty.sudo.ip.rule('del', *rule, _ok_code=(0, 2))):
        sh_no_tty.sudo.ip.rule.add(*rule)
        daemon.start()
        time.sleep(5)

        print(sh_no_tty.nordvpn.connect())

        routes = sh_no_tty.ip.route.show.table(firewall.IP_ROUTE_TABLE)
        rules = sh_no_tty.ip.rule()
        assert f"default dev {get_network_interface(vpn_protocol)}" in routes, "Default route should include network interface when connected"
        assert "mark" in rules, "mark should be in rules when routing is enabled"
        assert network.is_available(), "Network should be available when connected"

        routes = sh_no_tty.ip.route.show.table("main")
        assert f"default dev {get_network_interface(vpn_protocol)}" not in routes, "Network interface should not be in main route table"


def test_routing_applied_after_set_defaults_with_routing_disabled():
    """Manual TC: LVPN-11185"""
    """Routing disabled before setting defaults is enabled again, so routing rules are applied on connect."""

    lib.set_routing(CliToggle.OFF)
    assert not settings.is_routing_enabled(), "Routing should be disabled before setting defaults"

    sh_no_tty.nordvpn.set.defaults()
    assert settings.is_routing_enabled(), "Routing should be enabled after setting defaults"

    print(sh_no_tty.nordvpn.connect())

    routes = sh_no_tty.ip.route.show.table(firewall.IP_ROUTE_TABLE)
    rules = sh_no_tty.ip.rule()
    assert f"default dev {get_network_interface('nordlynx')}" in routes, "Default route should include network interface when connected"
    assert "fwmark" in rules, "fwmark should be in rules when routing is enabled"
    assert network.is_available(), "Network should be available when connected"
