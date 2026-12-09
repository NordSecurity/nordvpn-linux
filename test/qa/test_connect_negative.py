import time

import pytest
import sh
import grpc

from constants import NORDVPND_SOCKET
import lib
from lib import daemon, network, server
from lib.protobuf.daemon import (common_pb2, service_pb2_grpc)
from lib.shell import sh_no_tty
from test_grpc import pause_connection
from test_connect_basic import get_alias

pytestmark = pytest.mark.usefixtures("nordvpnd_scope_function")


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_connect_to_unavailable_groups(vpn_protocol):
    """Manual TC: LVPN-8517"""

    lib.set_vpn_protocol(vpn_protocol)

    unavailable_groups = daemon.get_unavailable_groups()

    for group in unavailable_groups:
        with pytest.raises(sh.ErrorReturnCode_1) as ex:
            sh_no_tty.nordvpn(get_alias(), group)

        print(ex.value)
        assert lib.is_connect_unsuccessful(ex), "Connection to unavailable group should fail"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_connect_to_unavailable_servers(vpn_protocol):
    """Manual TC: LVPN-422"""

    # TODO: LVPN-257
    time.sleep(3)

    lib.set_vpn_protocol(vpn_protocol)

    unavailable_groups = daemon.get_unavailable_groups()

    for group in unavailable_groups:
        if group == "Obfuscated_Servers": # API is not returning Obfuscated_Servers anymore, so skip it.
            continue
        server_info = server.get_hostname_by(group_name=group)
        name = server_info.hostname.split(".")[0]

        with pytest.raises(sh.ErrorReturnCode_1) as ex:
            sh_no_tty.nordvpn(get_alias(), name)

        print(ex.value)
        assert lib.is_connect_unsuccessful(ex), "Connection to unavailable server should fail"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_connect_to_server_absent(vpn_protocol):
    """Manual TC: LVPN-8668"""

    lib.set_vpn_protocol(vpn_protocol)

    with pytest.raises(sh.ErrorReturnCode_1) as ex:
        sh_no_tty.nordvpn(get_alias(), "moon")

    print(ex.value)
    assert lib.is_connect_unsuccessful(ex), "Connection to non-existent server should fail"
    assert network.is_disconnected(), "Network should be disconnected"


@pytest.mark.parametrize(("reconnect", "pause"), [(True, True), (True, False), (False, False)])
def test_ens_connection_limit(reconnect: bool, pause: bool):
    """Test ENS connection limit"""
    if "dev" not in sh_no_tty.nordvpn.version():
        pytest.skip("can run only for dev builds")

    ens_conn_limit_reached = 2

    lib.set_vpn_protocol("nordlynx")

    with lib.Defer(sh_no_tty.nordvpn.disconnect):
        if reconnect:
            sh_no_tty.nordvpn.connect()

        if pause:
            pause_connection(1)

        with grpc.insecure_channel(NORDVPND_SOCKET) as channel:
            stub = service_pb2_grpc.DaemonStub(channel)
            stub.InjectVpnConnectionError(common_pb2.InjectVpnConnectionErrorRequest(telio_code=ens_conn_limit_reached))

        time.sleep(0.5)  # let grpc's C-core threads settle before forking via `sh`

        if pause:
            while any(state in sh_no_tty.nordvpn.status() for state in ["Pause", "Connecting"]):
                time.sleep(1)
        else:
            with pytest.raises(sh.ErrorReturnCode_1) as ex:
                sh_no_tty.nordvpn.connect()

            ens_conn_limit_reached_msg = (
                "Too many connection attempts. Wait a while before trying again. "
                "Retrying now can make the waiting period longer. If the issue persists, "
                "check our help guide for other possible causes: "
                "https://support.nordvpn.com/hc/en-us/articles/47181405478417-"
                "I-get-the-Session-Limit-Reached-error-on-NordVPN?"
                "utm_medium=app&utm_source=nordvpn-linux-cli&utm_campaign=ens_error-session_limit&"
                "nm=app&ns=nordvpn-linux-cli&nc=ens_error-session_limit"
            )
            assert ens_conn_limit_reached_msg in ex.value.stdout.decode("utf-8"), "Wrong error message"

        assert "Disconnected" in sh_no_tty.nordvpn.status(), "Wrong status"
        assert network.is_available(), "Network should be available"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_connect_to_group_invalid(vpn_protocol):
    """Manual TC: LVPN-8633"""

    lib.set_vpn_protocol(vpn_protocol)

    with pytest.raises(sh.ErrorReturnCode_1) as ex:
        sh_no_tty.nordvpn(get_alias(), "--group", "nonexistent_group")

    print(ex.value)
    assert lib.is_connect_unsuccessful(ex), "Connection with invalid group should fail"
