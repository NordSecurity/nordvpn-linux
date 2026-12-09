import socket

import pytest
import sh

import lib
from lib import daemon, info, logging, network
from lib.shell import sh_no_tty
from test_connect_basic import connect_base_test, disconnect_base_test, get_alias

pytestmark = pytest.mark.usefixtures("nordvpnd_scope_function")


@pytest.mark.skip("flaky test, LVPN-6277")
# the tun interface is recreated only for OpenVPN
@pytest.mark.parametrize("vpn_protocol", lib.OVPN_VPN_PROTOCOLS)
def test_connect_network_restart_recreates_tun_interface(vpn_protocol):
    """Manual TC is unavailable because reconnection timing and interface changes can’t be reliably checked without automation."""

    lib.set_vpn_protocol(vpn_protocol)

    connect_base_test(vpn_protocol)

    links = socket.if_nameindex()
    logging.log(links)
    default_gateway = network.stop()
    network.start(default_gateway)
    daemon.wait_for_reconnect(links)
    assert network.is_connected(), "Network should be connected after reconnect"
    logging.log(info.collect())

    disconnect_base_test()


# for Nordlynx normally the tunnel is not recreated
@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS_BASIC1)
def test_connect_network_restart_nordlynx(vpn_protocol):
    """Manual TC is unavailable because reconnection timing and interface changes can’t be reliably checked without automation."""

    if daemon.is_init_systemd():
        pytest.skip("LVPN-5733")

    lib.set_vpn_protocol(vpn_protocol)

    connect_base_test(vpn_protocol)

    links = socket.if_nameindex()
    logging.log(links)
    default_gateway = network.stop()
    network.start(default_gateway)

    # wait for internet
    network.is_available(10)

    assert network.is_connected(), "Network should be connected after restart"
    assert links == socket.if_nameindex(), "Network interfaces should remain the same"

    logging.log(info.collect())

    disconnect_base_test()


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_connect_network_gone(vpn_protocol):
    """Manual TC: LVPN-5796"""

    lib.set_vpn_protocol(vpn_protocol)

    default_gateway = network.stop()
    with lib.Defer(lambda: network.start(default_gateway)):
        with pytest.raises(sh.ErrorReturnCode_1) as ex:
            sh_no_tty.nordvpn(get_alias())
        print(ex.value)


def test_check_routing_table_for_lan():
    """Manual TC: LVPN-8728"""

    # check that the routing table is correctly configured when LAN is enabled and that the tunnel IP is correct
    lib.set_vpn_protocol("nordlynx")

    default_route = network.RouteInfo.default_route_info()
    connect_base_test("nordlynx")

    # check the tunnel IP
    nordlynx_route = network.RouteInfo(sh_no_tty.ip.route.show.dev("nordlynx").stdout.decode())
    assert nordlynx_route.destination == "10.5.0.0/16", "Nordlynx route destination should be correct"
    assert nordlynx_route.src == "10.5.0.2", "Nordlynx source IP should be correct"

    lan_ips = [
        "10.0.0.1",
        "172.16.0.1",
        "192.168.0.1",
        "169.254.0.1",
    ]

    private_vpn_ip = "10.5.0.1"

    # check LAN IP is not routed thru main
    assert all(not default_route.routes_ip(ip) for ip in lan_ips), "LAN IPs should not be routed through default route when LAN discovery is off"
    assert not default_route.routes_ip(private_vpn_ip), "Private VPN IP should not be routed through default route"
    assert nordlynx_route.routes_ip(private_vpn_ip), "Private VPN IP should be routed through nordlynx interface"

    # enable LAN discovery
    sh_no_tty.nordvpn.set("lan-discovery", "on")

    # check LAN IP is routed thru main
    assert all(default_route.routes_ip(ip) for ip in lan_ips), "LAN IPs should be routed through default route when LAN discovery is on"

    # IP from VPN private range is routed thru nordlynx interface
    assert not default_route.routes_ip(private_vpn_ip), "Private VPN IP should not be routed through default route"
    assert nordlynx_route.routes_ip(private_vpn_ip), "Private VPN IP should be routed through nordlynx interface"

    disconnect_base_test()
