import pytest
import sh
import dns.resolver as dnspy

import lib
from lib import dns, settings, CliToggle, IS_NIGHTLY
from lib.dynamic_parametrize import dynamic_parametrize
from lib.shell import sh_no_tty

pytestmark = pytest.mark.usefixtures("nordvpnd_scope_module", "collect_logs", "disable_dns_and_real_time_protection")


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_set_rtp_on_off_connected(vpn_protocol):
    """Manual TC: LVPN-8718"""

    lib.set_vpn_protocol(vpn_protocol)

    # Make sure, that DNS is unset before we connect to VPN server
    assert dns.is_unset(), "DNS should be unset before connecting to VPN server"

    with lib.Defer(sh_no_tty.nordvpn.disconnect):
        sh_no_tty.nordvpn.connect()

        rtp_alias = dns.get_rtp_alias()
        assert "Real-time protection has been successfully set to 'enabled'" in sh_no_tty.nordvpn.set(rtp_alias, CliToggle.ON), "RTP enable should show success message"

        assert settings.is_rtp_enabled(), "RTP should be enabled after setting it to on"
        assert settings.dns_visible_in_settings(["disabled"]), "DNS should show as disabled in settings when RTP is enabled"
        assert dns.is_set_for(dns.DNS_RTP), "DNS should be set for RTP when connected with RTP enabled"

        rtp_alias = dns.get_rtp_alias()
        assert "Real-time protection has been successfully set to 'disabled'." in sh_no_tty.nordvpn.set(rtp_alias, CliToggle.OFF), "RTP disable should show success message"

        assert not settings.is_rtp_enabled(), "RTP should be disabled after setting it to off"
        assert settings.dns_visible_in_settings(["disabled"]), "DNS should show as disabled in settings after RTP is disabled"
        assert dns.is_set_for(dns.DNS_NORD), "DNS should be set for Nord DNS when RTP is disabled"

    # Make sure, that DNS is unset, after we disconnect from VPN server
    assert dns.is_unset(), "DNS should be unset after disconnecting from VPN server"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_set_rtp_on_and_connect(vpn_protocol):
    """Manual TC: LVPN-1603"""

    lib.set_vpn_protocol(vpn_protocol)

    rtp_alias = dns.get_rtp_alias()
    assert "Real-time protection has been successfully set to 'enabled'." in sh_no_tty.nordvpn.set(rtp_alias, CliToggle.ON), "RTP enable should show success message"

    assert settings.is_rtp_enabled(), "RTP should be enabled after setting it to on"
    assert settings.dns_visible_in_settings(["disabled"]), "DNS should show as disabled in settings when RTP is enabled"
    assert dns.is_unset(), "DNS should be unset before connecting to VPN server"

    with lib.Defer(sh_no_tty.nordvpn.disconnect):
        sh_no_tty.nordvpn.connect()

        assert dns.is_set_for(dns.DNS_RTP), "DNS should be set for RTP when connected with RTP enabled"

    assert dns.is_unset(), "DNS should be unset after disconnecting from VPN server"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_set_rtp_off_and_connect(vpn_protocol):
    """Manual TC: LVPN-1606"""

    lib.set_vpn_protocol(vpn_protocol)

    rtp_alias = dns.get_rtp_alias()
    sh_no_tty.nordvpn.set(rtp_alias, CliToggle.ON)

    assert "Real-time protection has been successfully set to 'disabled'." in sh_no_tty.nordvpn.set(rtp_alias, CliToggle.OFF)

    assert not settings.is_rtp_enabled(), "RTP should be disabled after setting it to off"
    assert settings.dns_visible_in_settings(["disabled"]), "DNS should show as disabled in settings after RTP is disabled"
    assert dns.is_unset(), "DNS should be unset before connecting to VPN server"

    with lib.Defer(sh_no_tty.nordvpn.disconnect):
        sh_no_tty.nordvpn.connect()

        assert dns.is_set_for(dns.DNS_NORD), "DNS should be set for Nord DNS when connected with RTP disabled"

    assert dns.is_unset(), "DNS should be unset after disconnecting from VPN server"


@dynamic_parametrize(
    [
        "vpn_protocol", "nameserver",
    ],
    ordered_source=[lib.VPN_PROTOCOLS],
    randomized_source=[dns.DNS_CASES_CUSTOM],
    generate_all=IS_NIGHTLY,
    id_pattern="{vpn_protocol}-{nameserver}",
)
def test_rtp_on_set_custom_dns_disconnected(vpn_protocol, nameserver):
    """Manual TC: LVPN-6803"""

    nameserver = nameserver.split(" ")

    lib.set_vpn_protocol(vpn_protocol)

    rtp_alias = dns.get_rtp_alias()
    sh_no_tty.nordvpn.set(rtp_alias, CliToggle.ON)
    assert settings.is_rtp_enabled(), "RTP should be enabled after setting it to on"

    output = sh_no_tty.nordvpn.set.dns(nameserver)

    assert dns.RTP_MSG_WARNING_DISABLING in output, "RTP warning message should appear when setting custom DNS with RTP enabled"
    assert not settings.is_rtp_enabled(), "RTP should be disabled when custom DNS is set"
    assert settings.dns_visible_in_settings(nameserver), "Custom nameserver should be visible in settings"
    assert dns.is_unset(), "DNS should be unset before connecting to VPN server"


@dynamic_parametrize(
    [
        "vpn_protocol", "nameserver",
    ],
    ordered_source=[lib.VPN_PROTOCOLS],
    randomized_source=[dns.DNS_CASES_CUSTOM],
    generate_all=IS_NIGHTLY,
    id_pattern="{vpn_protocol}-{nameserver}",
)
def test_rtp_on_set_custom_dns_connected(vpn_protocol, nameserver):
    """Manual TC: LVPN-6802"""

    nameserver = nameserver.split(" ")

    lib.set_vpn_protocol(vpn_protocol)

    with lib.Defer(sh_no_tty.nordvpn.disconnect):
        sh_no_tty.nordvpn.connect()
        rtp_alias = dns.get_rtp_alias()
        sh_no_tty.nordvpn.set(rtp_alias, CliToggle.ON)
        assert settings.is_rtp_enabled(), "RTP should be enabled after setting it to on while connected"

        output = sh_no_tty.nordvpn.set.dns(nameserver)
        assert dns.RTP_MSG_WARNING_DISABLING in output, "RTP warning message should appear when setting custom DNS with RTP enabled while connected"
        assert not settings.is_rtp_enabled(), "RTP should be disabled when custom DNS is set while connected"
        assert settings.dns_visible_in_settings(nameserver), "Custom nameserver should be visible in settings while connected"
        assert dns.is_set_for(nameserver), "DNS should be set for custom nameserver when connected"

    assert dns.is_unset(), "DNS should be unset after disconnecting from VPN server"


@dynamic_parametrize(
    [
        "vpn_protocol", "nameserver",
    ],
    ordered_source=[lib.VPN_PROTOCOLS],
    randomized_source=[dns.DNS_CASES_CUSTOM],
    generate_all=IS_NIGHTLY,
    id_pattern="{vpn_protocol}-{nameserver}",
)
def test_custom_dns_connect(vpn_protocol, nameserver):
    """Manual TC: LVPN-6793"""

    nameserver = nameserver.split(" ")

    lib.set_vpn_protocol(vpn_protocol)
    sh_no_tty.nordvpn.set.dns(nameserver)

    assert dns.is_unset(), "DNS should be unset before connecting to VPN server"

    with lib.Defer(sh_no_tty.nordvpn.disconnect):
        sh_no_tty.nordvpn.connect()

        assert not settings.is_rtp_enabled(), "RTP should not be enabled after setting custom DNS"
        assert settings.dns_visible_in_settings(nameserver), "Custom nameserver should be visible in settings when connected"
        assert dns.is_set_for(nameserver), "DNS should be set for custom nameserver when connected"

    assert dns.is_unset(), "DNS should be unset after disconnecting from VPN server"


@dynamic_parametrize(
    [
        "vpn_protocol", "nameserver",
    ],
    ordered_source=[lib.VPN_PROTOCOLS],
    randomized_source=[dns.DNS_CASES_CUSTOM],
    generate_all=IS_NIGHTLY,
    id_pattern="{vpn_protocol}-{nameserver}",
)
def test_custom_dns_off_connect(vpn_protocol, nameserver):
    """Manual TC: LVPN-6796"""

    nameserver = nameserver.split(" ")

    lib.set_vpn_protocol(vpn_protocol)

    sh_no_tty.nordvpn.set.dns(nameserver)
    assert settings.dns_visible_in_settings(nameserver), "Custom nameserver should be visible in settings"
    assert dns.is_unset(), "DNS should be unset before connecting to VPN server"

    sh_no_tty.nordvpn.set.dns(CliToggle.OFF)
    assert settings.dns_visible_in_settings(["disabled"]), "DNS should show as disabled in settings after setting to off"
    assert dns.is_unset(), "DNS should still be unset after setting to off"

    with lib.Defer(sh_no_tty.nordvpn.disconnect):
        sh_no_tty.nordvpn.connect()
        assert dns.is_set_for(dns.DNS_NORD), "DNS should be set for Nord DNS when connected after disabling custom DNS"

    assert dns.is_unset(), "DNS should be unset after disconnecting from VPN server"


@dynamic_parametrize(
    [
        "vpn_protocol", "nameserver",
    ],
    ordered_source=[lib.VPN_PROTOCOLS],
    randomized_source=[dns.DNS_CASES_CUSTOM],
    generate_all=IS_NIGHTLY,
    id_pattern="{vpn_protocol}-{nameserver}",
)
def test_set_custom_dns_connected(vpn_protocol, nameserver):
    """Manual TC: LVPN-6790"""

    nameserver = nameserver.split(" ")

    lib.set_vpn_protocol(vpn_protocol)

    with lib.Defer(sh_no_tty.nordvpn.disconnect):
        sh_no_tty.nordvpn.connect()
        sh_no_tty.nordvpn.set.dns(nameserver)

        assert settings.dns_visible_in_settings(nameserver), "Custom nameserver should be visible in settings when connected"
        assert dns.is_set_for(nameserver), "DNS should be set for custom nameserver when connected"

    assert dns.is_unset(), "DNS should be unset after disconnecting from VPN server"


@dynamic_parametrize(
    [
        "vpn_protocol", "nameserver",
    ],
    ordered_source=[lib.VPN_PROTOCOLS],
    randomized_source=[dns.DNS_CASES_CUSTOM],
    generate_all=IS_NIGHTLY,
    id_pattern="{vpn_protocol}-{nameserver}",
)
def test_set_custom_dns_off_connected(vpn_protocol, nameserver):
    """Manual TC: LVPN-1637"""

    nameserver = nameserver.split(" ")

    lib.set_vpn_protocol(vpn_protocol)

    with lib.Defer(sh_no_tty.nordvpn.disconnect):
        sh_no_tty.nordvpn.connect()

        sh_no_tty.nordvpn.set.dns(nameserver)
        assert settings.dns_visible_in_settings(nameserver), "Custom nameserver should be visible in settings when connected"
        assert dns.is_set_for(nameserver), "DNS should be set for custom nameserver when connected"

        sh_no_tty.nordvpn.set.dns(CliToggle.OFF)
        assert settings.dns_visible_in_settings(["disabled"]), "DNS should show as disabled in settings after setting to off while connected"
        assert dns.is_set_for(dns.DNS_NORD), "DNS should be set for Nord DNS when set to off while connected"

    assert dns.is_unset(), "DNS should be unset after disconnecting from VPN server"


@pytest.mark.parametrize(("nameserver", "expected_error"), dns.DNS_CASES_ERROR)
@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_custom_dns_errors_disconnected(vpn_protocol, nameserver, expected_error):
    """Manual TC: LVPN-6798"""

    lib.set_vpn_protocol(vpn_protocol)

    with pytest.raises(sh.ErrorReturnCode_1) as ex:
        sh_no_tty.nordvpn.set.dns(nameserver)

    assert expected_error in ex.value.stdout.decode("utf-8"), "Expected DNS error message should be present"
    assert settings.dns_visible_in_settings(["disabled"]), "DNS should show as disabled in settings after error"
    assert dns.is_unset(), "DNS should be unset after DNS set error"


@pytest.mark.parametrize(("nameserver", "expected_error"), dns.DNS_CASES_ERROR)
@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_custom_dns_errors_connected(vpn_protocol, nameserver, expected_error):
    """Manual TC: LVPN-6798"""

    lib.set_vpn_protocol(vpn_protocol)

    with lib.Defer(sh_no_tty.nordvpn.disconnect):
        sh_no_tty.nordvpn.connect()

        with pytest.raises(sh.ErrorReturnCode_1) as ex:
            sh_no_tty.nordvpn.set.dns(nameserver)

        assert expected_error in ex.value.stdout.decode("utf-8"), "Expected DNS error message should be present when connected"
        assert settings.dns_visible_in_settings(["disabled"]), "DNS should show as disabled in settings after error while connected"
        assert dns.is_set_for(dns.DNS_NORD), "DNS should still be set for Nord DNS after DNS set error while connected"

    assert dns.is_unset(), "DNS should be unset after disconnecting from VPN server"


@dynamic_parametrize(
    [
        "vpn_protocol", "nameserver",
    ],
    ordered_source=[lib.VPN_PROTOCOLS],
    randomized_source=[dns.DNS_CASES_CUSTOM],
    generate_all=IS_NIGHTLY,
    id_pattern="{vpn_protocol}-{nameserver}",
)
def test_custom_dns_already_set_disconnected(vpn_protocol, nameserver):
    """Manual TC: LVPN-8754"""

    nameserver = nameserver.split(" ")
    lib.set_vpn_protocol(vpn_protocol)

    sh_no_tty.nordvpn.set.dns(nameserver)
    assert dns.is_unset(), "DNS should be unset before connecting to VPN server"

    with pytest.raises(sh.ErrorReturnCode_1) as ex:
        sh_no_tty.nordvpn.set.dns(nameserver)

    full_error_message = dns.DNS_MSG_ERROR_ALREADY_SET % ", ".join(nameserver)

    assert full_error_message in ex.value.stdout.decode("utf-8"), "Error message should indicate DNS is already set"
    assert settings.dns_visible_in_settings(nameserver), "Custom nameserver should remain visible in settings"
    assert dns.is_unset(), "DNS should still be unset after failed set attempt"


@dynamic_parametrize(
    [
        "vpn_protocol", "nameserver",
    ],
    ordered_source=[lib.VPN_PROTOCOLS],
    randomized_source=[dns.DNS_CASES_CUSTOM],
    generate_all=IS_NIGHTLY,
    id_pattern="{vpn_protocol}-{nameserver}",
)
def test_custom_dns_already_set_connected(vpn_protocol, nameserver):
    """Manual TC: LVPN-8754"""

    nameserver = nameserver.split(" ")

    lib.set_vpn_protocol(vpn_protocol)

    sh_no_tty.nordvpn.set.dns(nameserver)
    assert dns.is_unset(), "DNS should be unset before connecting to VPN server"

    with lib.Defer(sh_no_tty.nordvpn.disconnect):
        sh_no_tty.nordvpn.connect()

        with pytest.raises(sh.ErrorReturnCode_1) as ex:
            sh_no_tty.nordvpn.set.dns(nameserver)

        full_error_message = dns.DNS_MSG_ERROR_ALREADY_SET % ", ".join(nameserver)
        assert full_error_message in ex.value.stdout.decode("utf-8"), "Error message should indicate DNS is already set while connected"
        assert settings.dns_visible_in_settings(nameserver), "Custom nameserver should remain visible in settings while connected"
        assert dns.is_set_for(nameserver), "DNS should still be set for custom nameserver after failed set attempt"

    assert dns.is_unset(), "DNS should be unset after disconnecting from VPN server"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_custom_dns_already_disabled_disconnected(vpn_protocol):
    """Manual TC: LVPN-8756"""

    lib.set_vpn_protocol(vpn_protocol)

    with pytest.raises(sh.ErrorReturnCode_1) as ex:
        sh_no_tty.nordvpn.set.dns(CliToggle.OFF)

    assert dns.DNS_MSG_ERROR_ALREADY_DISABLED in ex.value.stdout.decode("utf-8"), "Error message should indicate DNS is already disabled"
    assert settings.dns_visible_in_settings(["disabled"]), "DNS should show as disabled in settings after error"
    assert dns.is_unset(), "DNS should be unset after DNS disable error"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_custom_dns_already_disabled_connected(vpn_protocol):
    """Manual TC: LVPN-8756"""

    lib.set_vpn_protocol(vpn_protocol)

    with lib.Defer(sh_no_tty.nordvpn.disconnect):
        sh_no_tty.nordvpn.connect()

        with pytest.raises(sh.ErrorReturnCode_1) as ex:
            sh_no_tty.nordvpn.set.dns(CliToggle.OFF)

        assert settings.dns_visible_in_settings(["disabled"]), "DNS should show as disabled in settings after error"
        assert dns.DNS_MSG_ERROR_ALREADY_DISABLED in ex.value.stdout.decode("utf-8"), "Error message should indicate DNS is already disabled while connected"
        assert dns.is_set_for(dns.DNS_NORD), "DNS should still be set for Nord DNS after DNS disable error while connected"

    assert dns.is_unset(), "DNS should be unset after disconnecting from VPN server"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS)
def test_custom_dns_order_is_kept(vpn_protocol):
    """Manual TC is unavailable because resolver settings and DNS order cannot be reliably verified without automation."""

    lib.set_vpn_protocol(vpn_protocol)
    nameserver_list = ["8.8.8.8", "1.1.1.1"]
    sh_no_tty.nordvpn.set.dns(nameserver_list)
    with lib.Defer(sh_no_tty.nordvpn.disconnect):
        sh_no_tty.nordvpn.connect()
        resolver = dnspy.Resolver()
        if "127.0.0.53" in resolver.nameservers:
            found = False
            if vpn_protocol == "nordlynx":
                output = sh_no_tty.resolvectl.status.nordlynx()
            if vpn_protocol.startswith("openvpn"):
                output = sh_no_tty.resolvectl.status.nordtun()
            for line in output:
                print(line)
                if 'DNS Servers' in line:
                    found = True
                    servers_str = line.split(": ")[1].rstrip("\n")
                    servers = servers_str.split(" ")
                    assert servers == nameserver_list, "DNS server order should be preserved as configured"
            assert found, "Nordlynx/Nordtun device or their DNS servers were not found"
        else:
            assert nameserver_list == resolver.nameservers, "Resolver nameservers should match configured DNS order"
    assert dns.is_unset(), "DNS should be unset after disconnecting from VPN server"


@dynamic_parametrize(
    [
        "vpn_protocol", "nameserver",
    ],
    ordered_source=[lib.VPN_PROTOCOLS],
    randomized_source=[dns.DNS_CASES_CUSTOM],
    generate_all=IS_NIGHTLY,
    id_pattern="{vpn_protocol}-{nameserver}",
)
def test_custom_dns_removed_when_rtp_enabled_disconnected(vpn_protocol, nameserver):
    """Manual TC: LVPN-8439"""

    lib.set_vpn_protocol(vpn_protocol)

    nameserver = nameserver.split(" ")

    sh_no_tty.nordvpn.set.dns(nameserver)

    assert settings.dns_visible_in_settings(nameserver), "Custom nameserver should be visible in settings"

    rtp_alias = dns.get_rtp_alias()
    output = sh_no_tty.nordvpn.set(rtp_alias, CliToggle.ON)

    assert dns.DNS_MSG_WARNING_DISABLING in output, "RTP warning message should appear when enabling RTP with custom DNS set"
    assert settings.is_rtp_enabled(), "RTP should be enabled after setting it to on"
    assert not settings.dns_visible_in_settings(nameserver), "Custom nameserver should be removed from settings when RTP is enabled"
    assert dns.is_unset(), "DNS should be unset after RTP is enabled with custom DNS"


@dynamic_parametrize(
    [
        "vpn_protocol", "nameserver",
    ],
    ordered_source=[lib.VPN_PROTOCOLS],
    randomized_source=[dns.DNS_CASES_CUSTOM],
    generate_all=IS_NIGHTLY,
    id_pattern="{vpn_protocol}-{nameserver}",
)
def test_custom_dns_removed_when_rtp_enabled_connected(vpn_protocol, nameserver):
    """Manual TC: LVPN-8444"""

    lib.set_vpn_protocol(vpn_protocol)

    nameserver = nameserver.split(" ")

    sh_no_tty.nordvpn.set.dns(nameserver)

    assert settings.dns_visible_in_settings(nameserver), "Custom nameserver should be visible in settings"
    assert dns.is_unset(), "DNS should be unset before connecting to VPN server"

    with lib.Defer(sh_no_tty.nordvpn.disconnect):
        sh_no_tty.nordvpn.connect()

        assert dns.is_set_for(nameserver), "DNS should be set for custom nameserver when connected"

        rtp_alias = dns.get_rtp_alias()
        output = sh_no_tty.nordvpn.set(rtp_alias, CliToggle.ON)

        assert dns.DNS_MSG_WARNING_DISABLING in output, "RTP warning message should appear when enabling RTP with custom DNS set while connected"
        assert settings.is_rtp_enabled(), "RTP should be enabled after setting it to on while connected"
        assert not settings.dns_visible_in_settings(nameserver), "Custom nameserver should be removed from settings when RTP is enabled while connected"
        assert dns.is_set_for(dns.DNS_RTP), "DNS should be set for RTP after enabling RTP while connected"

    assert dns.is_unset(), "DNS should be unset after disconnecting from VPN server"


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS_BASIC1)
def test_dns_after_set_defaults_with_custom_dns(vpn_protocol):
    lib.set_vpn_protocol(vpn_protocol)
    custom_dns = "1.1.1.1"

    sh_no_tty.nordvpn.set.dns(custom_dns)
    sh_no_tty.nordvpn.set.defaults()

    with lib.Defer(sh_no_tty.nordvpn.disconnect):
        sh_no_tty.nordvpn.connect()
        assert custom_dns not in dns.get_dns_servers(), "Custom DNS should not be set, after resetting to defaults"
        assert all(server in dns.get_dns_servers() for server in dns.DNS_NORD)


@pytest.mark.parametrize("vpn_protocol", lib.VPN_PROTOCOLS_BASIC2)
def test_dns_after_set_defaults_with_rtp(vpn_protocol):
    lib.set_vpn_protocol(vpn_protocol)

    sh_no_tty.nordvpn.set.protect(CliToggle.ON)
    lib.set_defaults_wrapped()

    lib.set_vpn_protocol(vpn_protocol)

    with lib.Defer(sh_no_tty.nordvpn.disconnect):
        sh_no_tty.nordvpn.connect()
        assert not any(item in dns.DNS_RTP for item in dns.get_dns_servers()), "RTP DNS should not be set after setting defaults"
