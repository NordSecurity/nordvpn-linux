import pytest
import sh

import lib
from lib import IS_NIGHTLY
from lib.dynamic_parametrize import dynamic_parametrize
from lib.shell import sh_no_tty
from test_connect_basic import connect_base_test, disconnect_base_test, get_alias

pytestmark = pytest.mark.usefixtures("nordvpnd_scope_function")


@pytest.mark.parametrize("group", lib.ADDITIONAL_GROUPS)
@pytest.mark.parametrize("vpn_protocol", lib.STANDARD_VPN_PROTOCOLS_NO_NORDWHISPER)
def test_connect_to_group_additional(vpn_protocol, group):
    """Manual TC: LVPN-838"""

    lib.set_vpn_protocol(vpn_protocol)

    connect_base_test(vpn_protocol, target=group)
    disconnect_base_test()


@pytest.mark.parametrize("group", lib.ADDITIONAL_GROUPS_NORDWHISPER)
@pytest.mark.parametrize("vpn_protocol", lib.NORDWHISPER_VPN_PROTOCOL)
def test_nordwhisper_connect_to_group_additional(vpn_protocol, group):
    """Manual TC: LVPN-838"""

    lib.set_vpn_protocol(vpn_protocol)

    connect_base_test(vpn_protocol, target=group)
    disconnect_base_test()


@pytest.mark.parametrize("group", lib.DEDICATED_IP_GROUPS)
@pytest.mark.parametrize("vpn_protocol", lib.STANDARD_VPN_PROTOCOLS_NO_NORDWHISPER)
def test_connect_to_group_ovpn(vpn_protocol, group):
    """Manual TC: LVPN-838"""

    lib.set_vpn_protocol(vpn_protocol)

    connect_base_test(vpn_protocol, target=group)
    disconnect_base_test()


@pytest.mark.parametrize("group", lib.OBFUSCATED_GROUPS)
@pytest.mark.parametrize("vpn_protocol", lib.NORDWHISPER_VPN_PROTOCOL)
def test_connect_to_group_obfuscated(vpn_protocol, group):
    """Manual TC: LVPN-838"""

    lib.set_vpn_protocol(vpn_protocol)

    connect_base_test(vpn_protocol, target=group)
    disconnect_base_test()


@dynamic_parametrize(
    [
        "vpn_protocol", "group",
    ],
    ordered_source=[lib.STANDARD_VPN_PROTOCOLS_NO_NORDWHISPER],
    randomized_source=[lib.ADDITIONAL_GROUPS],
    generate_all=IS_NIGHTLY,
    id_pattern="{vpn_protocol}-{group}",
)
def test_connect_to_flag_group_additional(vpn_protocol, group):
    """Manual TC: LVPN-8615"""

    lib.set_vpn_protocol(vpn_protocol)

    connect_base_test(vpn_protocol, connect_flag="--group", target=group)
    disconnect_base_test()

    with pytest.raises(sh.ErrorReturnCode_1) as ex:
        sh_no_tty.nordvpn(get_alias(), "--group", group, group)

    print(ex.value)
    assert lib.is_connect_unsuccessful(ex), "Connection with duplicate group should fail"


@pytest.mark.parametrize("group", lib.ADDITIONAL_GROUPS_NORDWHISPER)
@pytest.mark.parametrize("vpn_protocol", lib.NORDWHISPER_VPN_PROTOCOL)
def test_nordwhisper_connect_to_flag_group_additional(vpn_protocol, group):
    """Manual TC: LVPN-8615"""

    lib.set_vpn_protocol(vpn_protocol)

    connect_base_test(vpn_protocol, connect_flag="--group", target=group)
    disconnect_base_test()

    with pytest.raises(sh.ErrorReturnCode_1) as ex:
        sh_no_tty.nordvpn(get_alias(), "--group", group, group)

    print(ex.value)
    assert lib.is_connect_unsuccessful(ex), "Connection with duplicate group should fail"


@pytest.mark.parametrize("group", lib.DEDICATED_IP_GROUPS)
@pytest.mark.parametrize("vpn_protocol", lib.STANDARD_VPN_PROTOCOLS_NO_NORDWHISPER)
def test_connect_to_flag_group_ovpn(vpn_protocol, group):
    """Manual TC: LVPN-8615"""

    lib.set_vpn_protocol(vpn_protocol)

    connect_base_test(vpn_protocol, connect_flag="--group", target=group)
    disconnect_base_test()

    with pytest.raises(sh.ErrorReturnCode_1) as ex:
        sh_no_tty.nordvpn(get_alias(), "--group", group, group)

    print(ex.value)
    assert lib.is_connect_unsuccessful(ex), "Connection with duplicate group should fail"


@pytest.mark.parametrize("group", lib.OBFUSCATED_GROUPS)
@pytest.mark.parametrize("vpn_protocol", lib.NORDWHISPER_VPN_PROTOCOL)
def test_connect_to_flag_group_obfuscated(vpn_protocol, group):
    """Manual TC: LVPN-8615"""

    lib.set_vpn_protocol(vpn_protocol)

    connect_base_test(vpn_protocol, connect_flag="--group", target=group)
    disconnect_base_test()

    with pytest.raises(sh.ErrorReturnCode_1) as ex:
        sh_no_tty.nordvpn(get_alias(), "--group", group, group)

    print(ex.value)
    assert lib.is_connect_unsuccessful(ex), "Connection with duplicate group should fail"
