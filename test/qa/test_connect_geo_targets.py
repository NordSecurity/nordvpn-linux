import pytest

import lib
from lib import network, server, IS_NIGHTLY
from lib.dynamic_parametrize import dynamic_parametrize
from lib.shell import sh_no_tty
from test_connect_basic import connect_base_test, disconnect_base_test

pytestmark = pytest.mark.usefixtures("nordvpnd_scope_function")


@dynamic_parametrize(
    [
        "vpn_protocol", "group",
    ],
    ordered_source=[lib.STANDARD_VPN_PROTOCOLS_NO_NORDWHISPER],
    randomized_source=[lib.ADDITIONAL_GROUPS],
    generate_all=IS_NIGHTLY,
    id_pattern="{vpn_protocol}-{group}",
)
def test_connect_to_group_random_server_by_name_additional(vpn_protocol, group):
    """Manual TC: LVPN-8847"""

    lib.set_vpn_protocol(vpn_protocol)

    server_info = server.get_hostname_by(vpn_protocol, group)
    connect_base_test(vpn_protocol, target=server_info.hostname.split(".")[0], name=server_info.name, hostname=server_info.hostname)

    disconnect_base_test()


@pytest.mark.parametrize("group", lib.ADDITIONAL_GROUPS_NORDWHISPER)
@pytest.mark.parametrize("vpn_protocol", lib.NORDWHISPER_VPN_PROTOCOL)
def test_nordwhisper_connect_to_group_random_server_by_name_additional(vpn_protocol, group):
    """Manual TC: LVPN-8847"""

    lib.set_vpn_protocol(vpn_protocol)

    server_info = server.get_hostname_by(vpn_protocol, group)
    connect_base_test(vpn_protocol, target=server_info.hostname.split(".")[0], name=server_info.name, hostname=server_info.hostname)

    disconnect_base_test()


@dynamic_parametrize(
    [
        "vpn_protocol", "country",
    ],
    ordered_source=[lib.VPN_PROTOCOLS],
    randomized_source=[lib.COUNTRIES],
    generate_all=IS_NIGHTLY,
    id_pattern="{vpn_protocol}-{country}",
)
def test_connect_to_country(vpn_protocol, country):
    """Manual TC: LVPN-489"""

    lib.set_vpn_protocol(vpn_protocol)

    connect_base_test(vpn_protocol, target=country)
    disconnect_base_test()


@dynamic_parametrize(
    [
        "vpn_protocol", "country_code",
    ],
    ordered_source=[lib.VPN_PROTOCOLS],
    randomized_source=[lib.COUNTRY_CODES],
    generate_all=IS_NIGHTLY,
    id_pattern="{vpn_protocol}-{country_code}",
)
def test_connect_to_country_code(vpn_protocol, country_code):
    """Manual TC: LVPN-843"""

    lib.set_vpn_protocol(vpn_protocol)

    connect_base_test(vpn_protocol, target=country_code)
    disconnect_base_test()


@dynamic_parametrize(
    [
        "vpn_protocol", "city",
    ],
    ordered_source=[lib.VPN_PROTOCOLS],
    randomized_source=[lib.CITIES],
    generate_all=IS_NIGHTLY,
    id_pattern="{vpn_protocol}-{city}",
)
def test_connect_to_city(vpn_protocol, city):
    """Manual TC: LVPN-815"""

    lib.set_vpn_protocol(vpn_protocol)

    connect_base_test(vpn_protocol, target=city)
    disconnect_base_test()


@pytest.mark.parametrize("vpn_protocol", lib.STANDARD_VPN_PROTOCOLS_NO_NORDWHISPER)
def test_connect_to_dedicated_ip(vpn_protocol):
    """Manual TC: LVPN-8847"""

    lib.set_vpn_protocol(vpn_protocol)

    server_info = server.get_dedicated_ip()

    connect_base_test(vpn_protocol, target=server_info.hostname.split(".")[0], name=server_info.name, hostname=server_info.hostname)
    disconnect_base_test()

    assert network.is_disconnected(), "Network should be disconnected after disconnect"
    assert "nordlynx" not in sh_no_tty.ip.a() and "nordtun" not in sh_no_tty.ip.a(), "VPN interfaces should be removed"
