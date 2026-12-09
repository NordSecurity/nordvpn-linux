import contextlib
import os
import re
import zipfile

import pytest
import sh
import json

import lib
from lib import (
    daemon,
    network,
)
from lib.shell import sh_no_tty

pytestmark = pytest.mark.usefixtures("nordvpnd_scope_module", "unblock_network", "collect_logs")


def test_static_install_file_creation():
    static_config_dir = "/var/lib/nordvpn/data/"
    if daemon.is_under_snap():
        static_config_dir = "/var/snap/nordvpn/common/var/lib/nordvpn/data/"
    static_config_path = f"{static_config_dir}/install_static.dat"

    rollout_group_field_name = "rollout_group"

    rollout_group = 0
    # use popen because config file requires need sudo privileges
    static_config_json = os.popen(f"sudo cat {static_config_path}")
    static_config = json.load(static_config_json)
    rollout_group = static_config[rollout_group_field_name]

    assert rollout_group != 0, "Rollout group was not configured on startup."

    os.popen(f"rm {static_config_path}")
    daemon.restart()

    static_config_json = os.popen(f"sudo cat {static_config_path}")
    static_config = json.load(static_config_json)
    rollout_group_after_restart = static_config[rollout_group_field_name]

    assert rollout_group == rollout_group_after_restart, "Different rollout group was generated after restarting the deamon."


def test_api_call_after_vpn_connect():
    """Manual TC: LVPN-8775"""

    # call api
    output = sh_no_tty.nordvpn.account()
    print(output)
    assert "Account information" in output, "Account command should display account information"
    # connect vpn
    output = sh_no_tty.nordvpn.connect(_tty_out=False)
    print(output)
    assert lib.is_connect_successful(output), "VPN connection should be successful"
    assert network.is_connected(), "Network should be connected"
    # call api again
    output = sh_no_tty.nordvpn.account()
    print(output)
    assert "Account information" in output, "Account command should display account information"
    # disconnect vpn
    output = sh_no_tty.nordvpn.disconnect()
    print(output)
    assert lib.is_disconnect_successful(output), "VPN disconnection should be successful"
    assert network.is_disconnected(), "Network should be disconnected"


def test_daemon_socket_permissions():
    """Manual TC: LVPN-8774"""

    socket_dir = "/run/nordvpn"
    check_info = "nordvpn 750"
    if daemon.is_under_snap():
        socket_dir = "/var/snap/nordvpn/common/run/nordvpn"
        check_info = "root 755"
    cmd_str = f"sudo stat -c '%G %a' {socket_dir}"
    out = os.popen(cmd_str).read()
    assert check_info in out, f"Socket directory should have permissions {check_info}"


def test_cmd_not_found_error():
    """Manual TC: LVPN-8773"""

    invalid_cmd = "kinect"

    with pytest.raises(sh.ErrorReturnCode_1) as ex:
        sh_no_tty.nordvpn(invalid_cmd)

    print(ex.value)
    assert f"Command '{invalid_cmd}' doesn't exist." in ex.value.stdout.decode(), "Invalid command should show error message"
    assert network.is_disconnected(), "Network should be disconnected"


def test_account_output_contains_all_fields():
    """
    Verify that account command output contains all expected fields.

    This test ensures that the account command displays all required fields
    without checking their specific values.
    """
    output = sh_no_tty.nordvpn.account()

    # Header
    assert "Account information" in output, "Account command should display account information"

    # Required fields (always present)
    assert "Email address:" in output, "Account output should contain email address field"
    assert "Account created:" in output, "Account output should contain account created field"
    assert "Subscription:" in output, "Account output should contain subscription field"
    assert "Dedicated IP:" in output, "Account output should contain dedicated IP field"
    assert "Multi-factor authentication (MFA):" in output, "Account output should contain MFA field"
    assert "Terms of Service" in output, "Account output should contain Terms of Service"
    assert "Auto-renewal terms" in output, "Account output should contain auto-renewal terms"
    assert "Privacy Policy" in output, "Account output should contain Privacy Policy"


def test_account_not_logged_in():
    """Verify account command shows error when not logged in."""
    sh_no_tty.nordvpn.logout(_ok_code=[0, 1])

    with pytest.raises(sh.ErrorReturnCode_1) as ex:
        sh_no_tty.nordvpn.account()

    assert "You're not logged in." in ex.value.stdout.decode("utf-8"), "Account command should show error when not logged in"


# ---------------------------------------------------------------------------
# `nordvpn diagnostics`
# ---------------------------------------------------------------------------


def _has_any_file(path: str) -> bool:
    """True if path is a directory with at least one file under it (recursive)."""
    if not os.path.isdir(path):
        return False
    return any(files for _root, _dirs, files in os.walk(path))


# Zip entries the daemon always produces, independent of host state.
ALWAYS_IN_ZIP_FILES = {
    "daemon.log",
    "system-info.txt",
    "network-info.txt",
    "dns-info.txt",
    "firewall-info.txt",
    "log_extraction_report.log",
}

# Zip entries whose presence is conditional on a host source. Each row:
# (zip path, host source, predicate(host) -> bool).
# Folder zip paths end in "/" and match by prefix; everything else is an
# exact name. Test contract: host present ⇒ zip entry present;
# host absent ⇒ zip entry absent.
CONDITIONAL_ZIP_ENTRIES = (
    ("cli.log", os.path.expanduser("~/.config/nordvpn/cli.log"), os.path.isfile),
    ("cache/", os.path.expanduser("~/.cache/nordvpn"), _has_any_file),
    ("etc/NetworkManager/conf.d/", "/etc/NetworkManager/conf.d", _has_any_file),
)


def _run_diagnostics() -> str:
    """
    Run `nordvpn diagnostics`.

    Assert the success banner, and return the zip path the daemon reports.
    """

    output = str(sh_no_tty.nordvpn.diagnostics())
    assert "Diagnostics collected successfully." in output, output
    match = re.search(r"File saved to:\s*(\S+)", output)
    assert match, f"Could not find zip path in output:\n{output}"
    return match.group(1)


def _cleanup_zip(path: str | None) -> None:
    if not path:
        return
    contextlib.suppress(FileNotFoundError)
    os.remove(path)


def test_diagnostics():
    """
    Single end-to-end check for `nordvpn diagnostics`:

      - the file exists, ends in .zip, has the diagnostics naming scheme
      - the file is owned by the invoking user and readable
      - the zip is CRC-valid and contains every expected entry
      - log_extraction_report.log records the per-step start/finish lines
      - system-info.txt and dns-info.txt have their labelled blocks
      - a second invocation produces a different zip path (no overwrite)

    The success banner check is performed inside `_run_diagnostics`.
    """

    zip_path = _run_diagnostics()
    second_zip_path = None
    try:
        # File on disk
        assert os.path.isfile(zip_path), f"zip not found at {zip_path}"
        assert zip_path.endswith(".zip")
        assert "nordvpn-diagnostics-" in os.path.basename(zip_path)

        # File permissions: owned by the invoking user and readable by them.
        st = os.stat(zip_path)
        assert st.st_uid == os.getuid(), f"zip owner uid {st.st_uid} != caller uid {os.getuid()}"
        assert st.st_gid == os.getgid(), f"zip owner gid {st.st_gid} != caller gid {os.getgid()}"
        assert st.st_mode & 0o400, f"zip not readable by owner (mode={oct(st.st_mode)})"

        with zipfile.ZipFile(zip_path) as zf:
            assert zf.testzip() is None, "zip has CRC errors"
            names = set(zf.namelist())
            report = zf.read("log_extraction_report.log").decode("utf-8")
            sysinfo = zf.read("system-info.txt").decode("utf-8")
            dnsinfo = zf.read("dns-info.txt").decode("utf-8")

        # Always-present zip entries
        missing = ALWAYS_IN_ZIP_FILES - names
        assert not missing, f"missing always-present entries: {missing}"

        # Conditional entries: zip presence must mirror host presence in
        # both directions — captured iff the source exists, absent
        # otherwise.
        for zip_entry, host_path, host_present in CONDITIONAL_ZIP_ENTRIES:
            if zip_entry.endswith("/"):
                in_zip = any(n.startswith(zip_entry) for n in names)
            else:
                in_zip = zip_entry in names
            on_host = host_present(host_path)
            if on_host:
                assert in_zip, f"host {host_path!r} exists but zip entry {zip_entry!r} missing"
            else:
                assert not in_zip, f"host {host_path!r} absent but zip entry {zip_entry!r} present"

        # log_extraction_report.log
        assert "diagnostics collection started" in report
        assert "diagnostics collection finished" in report
        started = report.count("step started:")
        completed = report.count("step completed:")
        assert started >= 7, f"expected >=7 step-start entries, got {started}"
        # Some steps may be non-fatal failures on a minimal CI box, so
        # "completed" can be < started; just assert the logger wrote *something*.
        assert completed >= 1

        # system-info blocks
        for block in (
            "OS Release",
            "Kernel Version",
            "Kernel modules",
            "Desktop Environment",
            "nordvpn version",
            "nordvpn status",
            "nordvpn settings",
        ):
            assert f"=== {block} ===" in sysinfo, f"missing system-info block {block!r}"

        # dns-info blocks
        for block in (
            "/etc/resolv.conf",
            "NetworkManager DNS Mode (dbus)",
            "NetworkManager DNS Configuration (dbus)",
        ):
            assert f"=== {block} ===" in dnsinfo, f"missing dns-info block {block!r}"

        # Second invocation must not overwrite the first — names embed a
        # timestamp, so two consecutive runs should produce distinct paths.
        second_zip_path = _run_diagnostics()
        assert second_zip_path != zip_path, f"second invocation reused first path: {second_zip_path}"
        assert os.path.isfile(second_zip_path)
        assert os.path.isfile(zip_path), "first zip was overwritten/removed"
    finally:
        _cleanup_zip(zip_path)
        _cleanup_zip(second_zip_path)


def test_gui_no_desktop_session_without_daemon():
    env = os.environ.copy()
    env.pop("DISPLAY", None)
    env.pop("WAYLAND_DISPLAY", None)

    daemon.stop()
    try:
        with pytest.raises(sh.ErrorReturnCode_1) as ex:
            sh_no_tty.nordvpn.gui(_env=env)
    finally:
        daemon.start()

    output = ex.value.stdout.decode()
    assert "A desktop session was not detected" in output, "gui should report no desktop session, without needing the daemon"


def test_gui_as_root():
    with pytest.raises(sh.ErrorReturnCode_1) as ex:
        sh_no_tty.sudo.nordvpn.gui()

    output = ex.value.stdout.decode()
    assert "cannot be opened as root" in output, "gui should refuse to run as root"
