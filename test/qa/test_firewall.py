import contextlib
import os

import pytest
import socket
import subprocess
import time

import requests

import lib
from lib import CliToggle, IS_NIGHTLY, allowlist, daemon, firewall, network, settings
from lib.dynamic_parametrize import dynamic_parametrize
from lib import capture_utils
from lib.firewall import tun_interface_names
from lib.shell import sh_no_tty
from lib import ssh
from lib.meshnet import TestUtils
from test_routing import get_network_interface
from scripts.is_host_alive import is_host_alive

pytestmark = pytest.mark.usefixtures("nordvpnd_scope_module", "collect_logs")
ssh_client = ssh.Ssh("qa-peer", "root", "root")
work_dir = os.environ.get("WORKDIR")

def setup_module(module):  # noqa: ARG001
    if daemon.is_under_snap(): # TODO: LVPN-11026
        return
    firewall.setup_port_sock_server(None)


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_connected_firewall_disable(vpn_protocol):
    """Manual TC: LVPN-693"""

    with lib.Defer(sh_no_tty.nordvpn.disconnect):
        lib.set_vpn_protocol(vpn_protocol)

        lib.set_firewall(CliToggle.ON)
        assert not firewall.is_active(), "Firewall should not be active before connecting"

        sh_no_tty.nordvpn.connect()
        assert network.is_connected(), "Network should be connected"
        assert firewall.is_active(), "Firewall should be active when connected"
        assert not network.is_internet_reachable_outside_vpn(), "Internet should not be reachable outside VPN tunnel"

        lib.set_firewall(CliToggle.OFF)
        assert not firewall.is_active(), "Firewall should be inactive after disabling"
        assert network.is_internet_reachable_outside_vpn(), "Internet should be reachable outside VPN tunnel"
    assert network.is_disconnected(), "Network should be disconnected after context"
    assert not firewall.is_active(), "Firewall should be inactive after disconnecting"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_connected_firewall_enable(vpn_protocol):
    """Manual TC: LVPN-693"""

    with lib.Defer(sh_no_tty.nordvpn.disconnect):
        lib.set_vpn_protocol(vpn_protocol)

        lib.set_firewall(CliToggle.OFF)
        assert not firewall.is_active(), "Firewall should not be active when disabled"

        sh_no_tty.nordvpn.connect()
        assert network.is_connected(), "Network should be connected"
        assert not firewall.is_active(), "Firewall should remain inactive when disabled"
        assert network.is_internet_reachable_outside_vpn(), "Internet should be reachable outside VPN tunnel"

        lib.set_firewall(CliToggle.ON)
        assert firewall.is_active(), "Firewall should be active after enabling"
        assert not network.is_internet_reachable_outside_vpn(), "Internet should not be reachable outside VPN tunnel"
    assert network.is_disconnected(), "Network should be disconnected after context"
    assert not firewall.is_active(), "Firewall should be inactive after disconnecting"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_firewall_disable_connect(vpn_protocol):
    """Manual TC: LVPN-598"""

    with lib.Defer(sh_no_tty.nordvpn.disconnect):
        lib.set_vpn_protocol(vpn_protocol)

        lib.set_firewall(CliToggle.OFF)
        assert not firewall.is_active(), "Firewall should not be active when disabled"

        sh_no_tty.nordvpn.connect()
        assert network.is_connected(), "Network should be connected"
        assert not firewall.is_active(), "Firewall should remain inactive when disabled"
        assert network.is_internet_reachable_outside_vpn(), "Internet should be reachable outside VPN tunnel"
    assert network.is_disconnected(), "Network should be disconnected after context"
    assert not firewall.is_active(), "Firewall should be inactive after disconnecting"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_firewall_enable_connect(vpn_protocol):
    """Manual TC: LVPN-593"""

    with lib.Defer(sh_no_tty.nordvpn.disconnect):
        lib.set_vpn_protocol(vpn_protocol)

        lib.set_firewall(CliToggle.ON)
        assert not firewall.is_active(), "Firewall should not be active before connecting"

        sh_no_tty.nordvpn.connect()
        assert network.is_connected(), "Network should be connected"
        assert firewall.is_active(), "Firewall should be active when connected"
        assert not network.is_internet_reachable_outside_vpn(), "Internet should not be reachable outside VPN tunnel"
    assert network.is_disconnected(), "Network should be disconnected after context"
    assert not firewall.is_active(), "Firewall should be inactive after disconnecting"


@pytest.mark.skipif(daemon.is_under_snap(), reason="No peer in Snap env") # TODO: LVPN-11026
@dynamic_parametrize(
    [
        "vpn_protocol",
        "port",
    ],
    ordered_source=[lib.VPN_PROTOCOLS],
    randomized_source=[lib.PORTS],
    generate_all=IS_NIGHTLY,
    id_pattern="{vpn_protocol}-{port.protocol}-{port.value}",
)
def test_firewall_02_allowlist_port(vpn_protocol, port):
    """Manual TC: LVPN-8722"""

    with lib.Defer(lib.flush_allowlist):
        with lib.Defer(sh_no_tty.nordvpn.disconnect):
            lib.set_vpn_protocol(vpn_protocol)

            lib.set_firewall(CliToggle.ON)
            allowlist.add_ports_to_allowlist([port])
            assert not firewall.is_active(), "Firewall is not configured"
            assert firewall.is_source_port_reachable([port]), "Whitelisted port is not blocked"

            sh_no_tty.nordvpn.connect()
            assert network.is_connected(), "VPN is connected and there is internet"
            assert firewall.is_active(), "Firewall is configured"
            assert firewall.is_source_port_reachable([port]), "Whitelisted port is not blocked"

            lib.set_firewall(CliToggle.OFF)
            assert not firewall.is_active(), "Firewall is not configured"
            # Firewall off means that allowlisted packets are not told to not go through vpn
            assert not firewall.is_source_port_reachable([port]), "Routing to the ports is broken if firewall is off"
        assert network.is_disconnected(), "VPN is disconnected and internet is working"
    assert not firewall.is_active() and firewall.is_source_port_reachable([port]), "Firewall is not configured and whitelisted port is working"


@dynamic_parametrize(
    [
        "vpn_protocol",
        "ports",
    ],
    ordered_source=[lib.VPN_PROTOCOLS],
    randomized_source=[lib.PORTS_RANGE],
    generate_all=IS_NIGHTLY,
    id_pattern="{vpn_protocol}-{ports.protocol}-{ports.value}",
)
@pytest.mark.skipif(daemon.is_under_snap(), reason="No peer in Snap env") # TODO: LVPN-11026
def test_firewall_03_allowlist_ports_range(vpn_protocol, ports):
    """Manual TC: LVPN-8725"""

    with lib.Defer(lib.flush_allowlist):
        with lib.Defer(sh_no_tty.nordvpn.disconnect):
            lib.set_vpn_protocol(vpn_protocol)

            lib.set_firewall(CliToggle.ON)
            allowlist.add_ports_to_allowlist([ports])
            assert not firewall.is_active(), "Firewall is not configured"
            assert firewall.is_source_port_reachable([ports]), "Port is reachable"

            sh_no_tty.nordvpn.connect()
            assert network.is_connected(), "VPN is connected"
            assert firewall.is_active(), "Firewall is configured"
            assert firewall.is_source_port_reachable([ports]), "Port is reachable outside of the tunnel"

            lib.set_firewall(CliToggle.OFF)
            assert not firewall.is_active(), "Firewall is not configured"
            assert not firewall.is_source_port_reachable([ports]), "Port routing is broken because firewall is disabled"
        assert network.is_disconnected(), "VPN disconnected"
    assert not firewall.is_active(), "Firewall is not configured"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
@pytest.mark.parametrize("subnet", lib.SUBNETS)
def test_firewall_05_allowlist_subnet(vpn_protocol, subnet):
    """Manual TC: LVPN-8724"""

    with lib.Defer(lib.flush_allowlist):
        with lib.Defer(sh_no_tty.nordvpn.disconnect):
            lib.set_vpn_protocol(vpn_protocol)

            lib.set_firewall(CliToggle.ON)
            allowlist.add_subnet_to_allowlist([subnet])
            assert not firewall.is_ip_routed_via_VPN([subnet]), "Whitelisted IP not routed thru VPN"

            sh_no_tty.nordvpn.connect()
            assert network.is_connected(), "VPN is connected"
            assert not firewall.is_ip_routed_via_VPN([subnet]), "Whitelisted port is not routed thru VPN"

            lib.set_firewall(CliToggle.OFF)
            assert not firewall.is_ip_routed_via_VPN([subnet]), "Whitelisted port is not routed thru VPN"
        assert network.is_disconnected(), "VPN is disconnected"
    assert not firewall.is_ip_routed_via_VPN([subnet]), "Whitelisted port is not routed thru VPN"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_firewall_06_with_killswitch(vpn_protocol):
    """Manual TC: LVPN-8727"""

    with lib.Defer(lambda: sh_no_tty.nordvpn.set.killswitch(CliToggle.OFF)):
        lib.set_vpn_protocol(vpn_protocol)

        lib.set_firewall(CliToggle.ON)
        assert not firewall.is_active(), "Firewall should not be active before killswitch is enabled"

        lib.set_killswitch(CliToggle.ON)
        assert firewall.is_active(), "Firewall should be active when killswitch is enabled"
    assert not firewall.is_active(), "Firewall should be inactive after killswitch is disabled"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_firewall_07_with_killswitch_while_connected(vpn_protocol):
    """Manual TC: LVPN-8727"""

    with lib.Defer(lambda: sh_no_tty.nordvpn.set.killswitch(CliToggle.OFF)):
        with lib.Defer(sh_no_tty.nordvpn.disconnect):
            lib.set_vpn_protocol(vpn_protocol)

            lib.set_firewall(CliToggle.ON)
            assert not firewall.is_active(), "Firewall should not be active before killswitch is enabled"

            lib.set_killswitch(CliToggle.ON)
            assert firewall.is_active(), "Firewall should be active when killswitch is enabled"

            sh_no_tty.nordvpn.connect()
            assert network.is_connected(), "Network should be connected"
            assert firewall.is_active(), "Firewall should remain active when connected with killswitch"

            lib.set_killswitch(CliToggle.OFF)
            assert firewall.is_active(), "Firewall should remain active after killswitch is disabled"
        assert network.is_disconnected(), "Network should be disconnected after context"
    assert not firewall.is_active(), "Firewall should be inactive after killswitch is disabled"


def test_firewall_active_with_killswitch_after_set_defaults_with_firewall_disabled():
    """Manual TC: LVPN-11184"""
    """Firewall disabled before setting defaults is enabled again, so killswitch applies firewall rules."""

    lib.set_firewall(CliToggle.OFF)
    assert not settings.is_firewall_enabled(), "Firewall should be disabled before setting defaults"

    sh_no_tty.nordvpn.set.defaults()
    assert settings.is_firewall_enabled(), "Firewall should be enabled after setting defaults"
    assert not firewall.is_active(), "Firewall should not be active before killswitch is enabled"

    with lib.Defer(lambda: sh_no_tty.nordvpn.set.killswitch(CliToggle.OFF)):
        lib.set_killswitch(CliToggle.ON)
        assert firewall.is_active(), "Firewall should be active when killswitch is enabled"
    assert not firewall.is_active(), "Firewall should be inactive after killswitch is disabled"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS_BASIC2)
def test_firewall_active_with_vpn_on_after_set_defaults_with_firewall_disabled(vpn_protocol):
    lib.set_vpn_protocol(vpn_protocol)

    custom_fwmark = "0x5"
    sh_no_tty.nordvpn.set.fwmark(custom_fwmark)
    lib.set_firewall(CliToggle.OFF)
    assert not settings.is_firewall_enabled(), "Firewall should be disabled before setting defaults"

    lib.set_defaults_wrapped()
    assert settings.is_firewall_enabled(), "Firewall should be enabled after setting defaults"
    assert not firewall.is_active(), "Firewall should not be active before VPN connection"

    lib.set_vpn_protocol(vpn_protocol)

    with lib.Defer(sh_no_tty.nordvpn.disconnect):
        sh_no_tty.nordvpn.connect()
        assert firewall.is_active(), "Firewall should be active when connected to VPN"
        routes = sh_no_tty.ip.route.show.table(firewall.IP_ROUTE_TABLE)
        rules = sh_no_tty.ip.rule()
        assert f"default dev {get_network_interface('openvpn')}" in routes, "Default route should include network interface when connected"
        assert "fwmark" in rules, "fwmark should be in rules when routing is enabled"
        assert custom_fwmark not in sh_no_tty.ip.rule()

    assert not firewall.is_active(), "Firewall should be inactive after disconnecting from VPN"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
@pytest.mark.parametrize("before_connect", [True, False])
def test_firewall_lan_discovery(vpn_protocol, before_connect):
    """Manual TC: LVPN-8947"""
    tester_ip = tester_ip = socket.gethostbyname(socket.gethostname())

    with lib.Defer(lambda: sh_no_tty.nordvpn.set("lan-discovery", "off", _ok_code=(0, 1))):
        with lib.Defer(sh_no_tty.nordvpn.disconnect):
            lib.set_vpn_protocol(vpn_protocol)

            if before_connect:
                sh_no_tty.nordvpn.set("lan-discovery", "on")

            with lib.Defer(lambda: TestUtils.deallowlist_and_disconnect_ssh(ssh_client)):
                ssh_client.connect()

                TestUtils.allowlist_ssh(ssh_client, network.FWMARK)

                sh_no_tty.nordvpn.connect()

                if not before_connect:
                    sh_no_tty.nordvpn.set("lan-discovery", "on")

                for ip in firewall.LAN_DISCOVERY_IPS:
                    assert not firewall.is_ip_routed_via_VPN([ip]), f"{ip} is routed via VPN with LAN discovery on"
                assert "True" in ssh_client.exec_command(f"python3 {work_dir}/test/qa/scripts/is_host_alive.py {tester_ip} 1 1"),\
                "LAN peer should be able to reach tester, while tester is not connected to VPN"

                assert firewall.is_ip_routed_via_VPN(firewall.NON_LAN_DISCOVERY_MULTICAST_IPS), "Multicast outside LAN discovery ranges bypasses VPN"

                sh_no_tty.nordvpn.set("lan-discovery", "off")

                assert firewall.is_ip_routed_via_VPN(firewall.LAN_DISCOVERY_IPS), "LAN discovery IPs are not routed via VPN with LAN discovery off"
                assert "False" in ssh_client.exec_command(f"python3 {work_dir}/test/qa/scripts/is_host_alive.py {tester_ip} 1 1"),\
                    "LAN peer should be able to reach tester, while tester is not connected to VPN"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_firewall_lan_allowlist_interaction(vpn_protocol):
    """Manual TC: LVPN-8941"""

    with lib.Defer(lambda: sh_no_tty.nordvpn.set("lan-discovery", CliToggle.OFF, _ok_code=(0, 1))):
        with lib.Defer(sh_no_tty.nordvpn.disconnect):
            lib.set_vpn_protocol(vpn_protocol)

            sh_no_tty.nordvpn.connect()

            subnet = "192.168.0.0/18"
            # 192.168.200.255 is routed through tunnel iface since it it not in the 192.168.0.0/18 subnet
            ip_not_in_subnet = "192.168.200.255"
            sh_no_tty.nordvpn.allowlist.add.subnet(subnet)
            assert firewall.is_ip_routed_via_VPN([ip_not_in_subnet])
            sh_no_tty.nordvpn.set("lan-discovery", CliToggle.ON)
            # with lan discovery on 192.168.200.255 is in the lan discovery 192.168.0.0/16 subnet
            assert not firewall.is_ip_routed_via_VPN([ip_not_in_subnet]), "LAN discovery did not replace existing smaller subnet"

            sh_no_tty.nordvpn.set("lan-discovery", CliToggle.OFF)

            assert firewall.is_ip_routed_via_VPN([ip_not_in_subnet])


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_firewall_lan_allowlist_work_together(vpn_protocol):
    """Manual TC: LVPN-10010"""

    with lib.Defer(lambda: sh_no_tty.nordvpn.set("lan-discovery", CliToggle.OFF, _ok_code=(0, 1))):
        with lib.Defer(sh_no_tty.nordvpn.disconnect):
            subnet = "1.1.1.1/32"
            with lib.Defer(lambda: sh_no_tty.nordvpn.allowlist.remove.subnet(subnet, _ok_code=(0, 1))):
                lib.set_vpn_protocol(vpn_protocol)

                sh_no_tty.nordvpn.allowlist.add.subnet(subnet)
                sh_no_tty.nordvpn.set("lan-discovery", CliToggle.ON)
                sh_no_tty.nordvpn.connect()
                assert not firewall.is_ip_routed_via_VPN(["1.1.1.1"]), "Allowlisted subnet is not going through VPN"
                assert firewall.is_ip_routed_via_VPN(["1.0.0.1"]), "Not whitelisted subnet is going through VPN"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
@pytest.mark.skipif(daemon.is_under_snap(), reason="No peer in Snap env") # TODO: LVPN-11026
def test_firewall_dns_udp_53_to_lan_resolver_dropped(vpn_protocol):
    """
    Verify UDP port 53 to the local resolver is dropped when VPN is connected.

    Manual TC: LVPN-10477

    Steps:
      1. Connect to VPN.
      2. Assert the query fails, - port 53 must be blocked by the firewall.
      3. Disconnect from VPN.
      4. Assert UDP port 53 is reachable again after disconnecting.

    :raises AssertionError: If UDP port 53 is not reachable after VPN,
     or if it is reachable while VPN is connected.
    """
    lib.set_vpn_protocol(vpn_protocol)

    with lib.Defer(sh_no_tty.nordvpn.disconnect):
        sh_no_tty.nordvpn.connect()

        assert not firewall.is_port_accessible_UDP(src_port=53), (
            "UDP port 53 must be blocked by the firewall when VPN is connected"
        )

    assert firewall.is_port_accessible_UDP(src_port=53), (
        "UDP port 53 must be reachable again after disconnecting from VPN"
    )


@pytest.mark.skipif(daemon.is_under_snap(), reason="No peer in Snap env") # TODO: LVPN-11026
@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_firewall_dns_tcp_53_to_lan_resolver_dropped(vpn_protocol):
    """
    Verify TCP port 53 to the local resolver is dropped when VPN is connected.

    Manual TC: LVPN-10478

    Steps:
      1. Connect to VPN.
      2. Assert the connection fails, - port 53 must be blocked by the firewall.
      3. Disconnect from VPN.
      4. Assert TCP port 53 is reachable again after disconnecting.


    :raises AssertionError: If TCP port 53 is not reachable after VPN,
     or if it is reachable while VPN is connected.
    """
    lib.set_vpn_protocol(vpn_protocol)

    with lib.Defer(sh_no_tty.nordvpn.disconnect):
        sh_no_tty.nordvpn.connect()

        assert not firewall.is_port_accessible_TCP(src_port=53, dst_ip=firewall.IP, dst_port=firewall.TCP_DST_PORT), (
            "TCP port 53 must be blocked by the firewall when VPN is connected"
        )

    assert firewall.is_port_accessible_TCP(src_port=53, dst_ip=firewall.IP, dst_port=firewall.TCP_DST_PORT), (
        "TCP port 53 must be reachable again after disconnecting from VPN"
    )

@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_firewall_tcp_established_connection_response_accepted_via_tunnel(vpn_protocol):
    """
    Verify that response traffic for an established TCP connection is accepted via the tunnel.

    Manual TC: LVPN-10476

    Steps:
      1. Connect to VPN.
      2. Start tunnel packet capture.
      3. Send an HTTP request to nordvpn.com.
      4. Stop capture.
      5. Assert a valid HTTP response code is returned.
      6. Assert tunnel packets were captured traffic went through the VPN tunnel.
      7. Disconnect from VPN.

     :raises AssertionError: If HTTP request does not return a valid response code or no tunnel packets were captured.
    """
    lib.set_vpn_protocol(vpn_protocol)
    host = "nordvpn.com"

    with lib.Defer(sh_no_tty.nordvpn.disconnect):
        sh_no_tty.nordvpn.connect()

        nordvpn_ip = socket.gethostbyname(host)

        cap = capture_utils.BackgroundCapture(
            "any",
            bpf_filter=f"ip.addr == {nordvpn_ip}",
        )
        cap.start()

        try:
            response = requests.get(f"http://{host}", timeout=10, allow_redirects=False)
        except requests.exceptions.RequestException as e:
            pytest.fail(f"{host} must be reachable when connected to VPN: {e}")

        cap.stop()

        assert response.status_code in (200, 301, 302), (
            f"{host} must return a valid response when connected to VPN, got {response.status_code}"
        )

        assert all(
            capture_utils.ifindex_to_name(p.sll.ifindex) in tun_interface_names
            for p in cap.packets
        ), (
            f"Traffic to {host} must go through a tunnel interface {tun_interface_names}, "
            f"but packets were only seen on: "
            f"{set(capture_utils.ifindex_to_name(p.sll.ifindex) for p in cap.packets)}"
        )


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_firewall_outgoing_and_incoming_loopback_accepted(vpn_protocol):
    """
    Verify loopback traffic is accepted when VPN is connected.

    Manual TC: LVPN-10475

    Steps:
      1. Connect to VPN.
      2. Start a local HTTP server on port 18080.
      3. Send an HTTP request to http://127.0.0.1:18080.
      4. Assert a valid HTTP response code is returned, - both loopback directions verified.
      5. Disconnect from VPN.

    :raises AssertionError: If HTTP request does not return a valid HTTP response code.
    """
    local_http_port = 18080

    lib.set_vpn_protocol(vpn_protocol)

    with lib.Defer(sh_no_tty.nordvpn.disconnect):
        sh_no_tty.nordvpn.connect()

        http_server = subprocess.Popen(
            ["python3", "-m", "http.server", str(local_http_port)],
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
        )
        time.sleep(1)

        try:
            try:
                response = requests.get(f"http://127.0.0.1:{local_http_port}", timeout=5, allow_redirects=False)
            except requests.exceptions.RequestException as e:
                pytest.fail(f"Loopback traffic must be accepted when VPN is connected: {e}")

            assert response.status_code in (200, 301, 302), (
                f"Loopback traffic must be accepted when VPN is connected, got {response.status_code}"
            )
        finally:
            http_server.terminate()
            try:
                http_server.wait(timeout=5)
            except subprocess.TimeoutExpired:
                http_server.kill()


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_firewall_tcp_to_lan_host_goes_via_tunnel(vpn_protocol):
    """
    Verify TCP traffic to a LAN host routes through the VPN tunnel and not the physical interface.

    Manual TC: LVPN-10481

    Steps:
      1. Connect to VPN.
      2. Start packet capture on all interfaces filtered to other lan ip.
      3. Attempt HTTP request to other lan ip — no response expected.
      4. Assert other lan ip is routed via VPN.
      5. Assert all captured packets went through a known tunnel interface.
      6. Disconnect from VPN.

    :raises AssertionError: If other lan ip is not routed via VPN or packets appear outside the tunnel.
    """
    other_lan_ip = network.get_default_gateway()

    lib.set_vpn_protocol(vpn_protocol)

    with lib.Defer(sh_no_tty.nordvpn.disconnect):
        sh_no_tty.nordvpn.connect()

        cap = capture_utils.BackgroundCapture(
            "any",
            bpf_filter=f"ip.addr == {other_lan_ip}",
        )
        cap.start()

        with contextlib.suppress(requests.exceptions.RequestException):
            requests.get(f"http://{other_lan_ip}", timeout=3, allow_redirects=False)

        cap.stop()

        assert all(
            capture_utils.ifindex_to_name(p.sll.ifindex) in tun_interface_names
            for p in cap.packets
        ), (
            f"Traffic to {other_lan_ip} must go through a tunnel interface {tun_interface_names}, "
            f"but packets were only seen on: "
            f"{set(capture_utils.ifindex_to_name(p.sll.ifindex) for p in cap.packets)}"
        )


@pytest.mark.skipif(daemon.is_under_snap(), reason="No peer in Snap env") # TODO: LVPN-11026
@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS_BASIC2)
def test_lan_discovery_off_after_set_defaults_with_lan_discovery_enabled(vpn_protocol):
    tester_ip = socket.gethostbyname(socket.gethostname())
    ssh_client = ssh.Ssh("qa-peer", "root", "root")
    work_dir = os.environ.get("WORKDIR")

    lib.set_vpn_protocol(vpn_protocol)

    sh_no_tty.nordvpn.set("lan-discovery", CliToggle.ON)
    assert is_host_alive(firewall.IP), "LAN peer should be reachable, while disconnected"

    with lib.Defer(lambda: TestUtils.deallowlist_and_disconnect_ssh(ssh_client)):
        ssh_client.connect()
        TestUtils.allowlist_ssh(ssh_client, network.FWMARK)

        assert "True" in ssh_client.exec_command(f"python3 {work_dir}/test/qa/scripts/is_host_alive.py {tester_ip} 1 1"),\
            "LAN peer should be able to reach tester, while tester is not connected to VPN"
        lib.set_defaults_wrapped()

        lib.set_vpn_protocol(vpn_protocol)

        with lib.Defer(sh_no_tty.nordvpn.disconnect):
            sh_no_tty.nordvpn.connect()
            assert not is_host_alive(firewall.IP), "LAN peer should not be reachable, with LAN Discovery disabled and VPN on"

            # Usage: python3 is_host_alive.py <host> [retries] [delay]
            assert "False" in ssh_client.exec_command(f"python3 {work_dir}/test/qa/scripts/is_host_alive.py {tester_ip} 1 1"),\
                "LAN peer should not be able to reach tester, when tester has LAN Discovery disabled and VPN on"
