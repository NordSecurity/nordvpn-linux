import re
import time
import os
from collections.abc import Callable
from enum import Enum
from functools import wraps
from lib.shell import sh_no_tty

import sh


IS_NIGHTLY = (os.getenv("CI_PIPELINE_SCHEDULE_DESCRIPTION") or "").strip().lower() == "nightly"
FILE_HASH_UTILITY = "sha256sum"

API_EXTERNAL_IP = "https://api.nordvpn.com/v1/helpers/ips/insights"

# Used for test parametrization, when the same test has to be run for every VPN protocol.
STANDARD_VPN_PROTOCOLS = [
    "openvpn_udp",
    "openvpn_tcp",
    "nordlynx",
    "nordwhisper",
]

# Used for test parametrization, when the tested functionality does not work with NordWhisper.
STANDARD_VPN_PROTOCOLS_NO_NORDWHISPER = [
    "openvpn_udp",
    "openvpn_tcp",
    "nordlynx",
]

STANDARD_VPN_PROTOCOLS_NO_MESHNET = [
    "openvpn_udp",
    "openvpn_tcp",
    "nordwhisper",
]

VPN_PROTOCOLS_NO_MESHNET = list(STANDARD_VPN_PROTOCOLS_NO_MESHNET)

# Used for test parametrization, when the tested functionality only works with OpenVPN.
OVPN_VPN_PROTOCOLS = [
    "openvpn_udp",
    "openvpn_tcp",
]

# Used for test parametrization, when the same test has to be run for all VPN protocols.
VPN_PROTOCOLS = list(STANDARD_VPN_PROTOCOLS)

VPN_PROTOCOLS_BASIC1 = [
    "nordlynx",
]
VPN_PROTOCOLS_BASIC2 = [
    "openvpn_udp",
]
NORDWHISPER_VPN_PROTOCOL = [
    "nordwhisper",
]

# Used for test parametrization, when the same test has to be run for different server groups.
ADDITIONAL_GROUPS = [
    "Double_VPN",
    "Onion_Over_VPN",
    "Standard_VPN_Servers",
]

# Used for test parametrization with NordWhisper, since other additional groups are not supported with this protocol.
ADDITIONAL_GROUPS_NORDWHISPER = [
    "Standard_VPN_Servers",
]

# Used for test parametrization of the Dedicated IP group.
DEDICATED_IP_GROUPS = [
    "Dedicated_IP"
]

# Used for test parametrization of the Obfuscated_Servers group, which NordWhisper aliases for its standard servers.
OBFUSCATED_GROUPS = [
    "Obfuscated"
]

ALL_GROUPS = ADDITIONAL_GROUPS + ADDITIONAL_GROUPS_NORDWHISPER + DEDICATED_IP_GROUPS + OBFUSCATED_GROUPS


# Used for test parametrization, when the same test has to be run for different countries.
COUNTRIES = [
    "Germany",
    "Netherlands",
    "United_States",
]

# Used for test parametrization, when the same test has to be run for different countries.
COUNTRY_CODES = [
    "de",
    "nl",
    "us",
]

# Used for test parametrization, when the same test has to be run for different cities.
CITIES = [
    "Frankfurt",
    "Amsterdam",
    "New_York",
]

CONSENT_MESSAGE_BODY = """
NordVPN can collect limited app performance data, such as app stability and feature usage information. This helps us find issues faster and improve the Linux app.

This does not include your browsing activity. Your VPN traffic remains private regardless of your choice.

Privacy Policy: https://my.nordaccount.com/legal/privacy-policy/?utm_medium=app&utm_source=nordvpn-linux-cli&utm_campaign=settings_account-privacy_policy&nm=app&ns=nordvpn-linux-cli&nc=settings-privacy_policy

Allow limited app performance data collection?
  y - Yes, share limited app performance data
  n - No, send only the essential data, required for the app to work
"""
EXPECTED_LOGIN_CONSENT_MESSAGE = "Before you log in, choose whether to help improve NordVPN.\n" + CONSENT_MESSAGE_BODY
EXPECTED_SET_ANALYTICS_CONSENT_MESSAGE = "Choose whether to help improve NordVPN.\n" + CONSENT_MESSAGE_BODY
BEFORE_YOU_LOG_IN_MSG = "Before you log in"
HELP_IMPROVE_NORDVPN_MSG = "help improve NordVPN"
USER_CONSENT_PROMPT = r"Your choice: \[y/n\]"


class CliToggle(str, Enum):
    ON = "on"
    OFF = "off"

    def __str__(self):
        return self.value


class UserConsentMode(str, Enum):
    ENABLED = "enabled"
    DISABLED = "disabled"
    UNDEFINED = "undefined"


class Protocol(Enum):
    UDP = "UDP"
    TCP = "TCP"
    ALL = "UDP|TCP"

    def __str__(self):
        return self.value

    @staticmethod
    def construct(value: str):
        normalized = value.upper().strip()
        if normalized == "UDP":
            return Protocol.UDP
        if normalized == "TCP":
            return Protocol.TCP
        if normalized in ("ALL", "UDP|TCP", "TCP|UDP"):
            return Protocol.ALL
        raise ValueError("Unknown protocol:" + value)


class Port:
    def __init__(self, value: str, protocol: Protocol):
        self.value = value
        self.protocol = protocol


PROTOCOLS = [
    Protocol.UDP,
    Protocol.TCP,
]

# Used for test parametrization, when the same test has to be run for different subnets.
SUBNETS = [
    "192.168.1.1/32",
]

# Used for test parametrization, when the same test has to be run for different ports.
PORTS = [
    Port("2500", Protocol.UDP),
    Port("2500", Protocol.TCP),
    Port("2500", Protocol.ALL),
]

# Used for test parametrization, when the same test has to be run for different ports.
PORTS_RANGE = [
    Port("3000:3100", Protocol.UDP),
    Port("3000:3100", Protocol.TCP),
    Port("3000:3100", Protocol.ALL),
]

QUICK_CONNECT_COUNTRIES = [
    "Austria",
    "Belgium",
    "Czech_Republic",
    "Denmark",
    "Finland",
    "France",
    "Germany",
    "Netherlands",
    "Poland",
    "Switzerland",
]

# Implements context manager a.k.a. with block and executes command on exit if exception was thrown.
class ErrorDefer:
    def __init__(self, command: sh.Command | Callable):
        self.command = command

    def __enter__(self):
        pass

    def __exit__(self, exc_type, exc_value, traceback):
        if exc_type and exc_value and traceback:
            print(self.command())


# Implements context manager a.k.a. with block and executes command on exit.
class Defer:
    def __init__(self, command: sh.Command | Callable):
        self.command = command

    def __enter__(self):
        pass

    def __exit__(self, exc_type, exc_value, traceback):
        print(self.command())


def vpn_protocol_display_name(vpn_protocol: str) -> str:
    """Returns the protocol name shown by `nordvpn status` and `nordvpn settings`, e.g. `OpenVPN (UDP)`."""
    return {
        "nordlynx": "NordLynx",
        "openvpn_udp": "OpenVPN (UDP)",
        "openvpn_tcp": "OpenVPN (TCP)",
        "nordwhisper": "NordWhisper",
    }[vpn_protocol]


def set_vpn_protocol(vpn_protocol):
    """
    Allows setting VPN protocol regardless of whether it is already set or not.

    Tests do not break on reordering when using this.
    """
    if vpn_protocol:
        try:
            print(sh_no_tty.nordvpn.set.protocol(vpn_protocol))
        except sh.ErrorReturnCode_1 as ex:
            print("WARNING:", ex)


# Allows setting real time protection regardless of whether it is already set or not.
#
# Tests do not break on reordering when using this.
def set_real_time_protection(dns):
    try:
        print(sh_no_tty.nordvpn.set.protection(dns))
    except sh.ErrorReturnCode_1 as ex:
        print("WARNING:", ex)


def set_dns(dns):
    try:
        print(sh_no_tty.nordvpn.set.dns(dns))
    except sh.ErrorReturnCode_1 as ex:
        print("WARNING:", ex)


def set_firewall(firewall):
    try:
        print(sh_no_tty.nordvpn.set.firewall(firewall))
    except sh.ErrorReturnCode_1 as ex:
        print("WARNING:", ex)


def set_routing(routing):
    try:
        print(sh_no_tty.nordvpn.set.routing(routing))
    except sh.ErrorReturnCode_1 as ex:
        print("WARNING:", ex)


def set_killswitch(killswitch):
    try:
        print(sh_no_tty.nordvpn.set.killswitch(killswitch))
    except sh.ErrorReturnCode_1 as ex:
        print("WARNING:", ex)


def set_notify(dns):
    try:
        print(sh_no_tty.nordvpn.set.notify(dns))
    except sh.ErrorReturnCode_1 as ex:
        print("WARNING:", ex)


def flush_allowlist():
    try:
        print(sh_no_tty.nordvpn.allowlist.remove.all())
    except sh.ErrorReturnCode_1 as ex:
        print("WARNING:", ex)


# returns True when successfully connected
def is_connect_successful(output: str, name: str = "", hostname: str = ""):
    if not name and not hostname:
        pattern = r'Connecting to (.*?) \((.*?)\)'
        match = re.search(pattern, str(output))

        if match:
            name = match.group(1)
            hostname = match.group(2)

    # TODO: Under snap, above regex does not work but it is not clear why,
    # so, need to simplify condition. Need to find out why regex is not working.
    if "snap" in sh_no_tty.which("nordvpn"):
        return (
            "Connecting to" in output
            and "You are connected to" in output
        )
    return (
        f"Connecting to {name} ({hostname})" in output
        and f"You are connected to {name} ({hostname})" in output
        )


# returns True when failed to connect
def is_connect_unsuccessful(exception):
    return (
            "The specified server does not exist." in str(exception.value)
            or "The specified server is not available at the moment or does not support your connection settings."
            in str(exception.value)
            or "You cannot connect to a group and set the group option at the same time."
            in str(exception.value)
            or "Something went wrong. Please try again. If the problem persists, contact our customer support."
            in str(exception.value)
            or "The specified group does not exist."
            in str(exception.value)
    )


# returns True when successfully disconnected
def is_disconnect_successful(output):
    return "You are disconnected from NordVPN" in output


def poll(func, attempts: int = 3, sleep: float = 1.0):
    for _ in range(attempts):
        yield func()
        time.sleep(sleep)


class CommandExecutor:
    def __init__(self, ssh_client = None):
        self.ssh_client = ssh_client
    def __call__(self, command: str):
        """
        Executes `command` locally, if `ssh_client` parameter was not provided to constructor.

        Otherwise, `command` is executed on a remote SSH client.
        """
        if not isinstance(command, str):
            msg = f"Expected a string, got {type(command).__name__}"
            raise TypeError(msg)
        if self.ssh_client is None:
            return sh.Command(command.split()[0])(*command.split()[1:], tty_out=False)
        return self.ssh_client.exec_command(command)

def squash_whitespace(text: str) -> str:
    """Normalize whitespace by collapsing all sequences of whitespace into single spaces."""
    return ' '.join(text.split())


def retry_on_exc(attempts=3, delay=2, raise_exc=True):
    """
    Decorator that retries a function on failure.

    Args:
        attempts: Number of attempts before giving up.
        delay: Seconds to wait between attempts.
        raise_exc: If True, re-raises the last exception after all attempts.
                   If False, returns False instead.
    """
    def decorator(func):
        @wraps(func)
        def wrapper(*args, **kwargs):
            for attempt in range(1, attempts + 1):
                try:
                    return func(*args, **kwargs)
                except Exception as err:
                    if attempt == attempts:
                        print(
                            f"{func.__name__} failed after {attempts} attempts. Error: {err}"
                        )
                        if raise_exc:
                            raise
                        return False
                    print(
                        f"{func.__name__} failed on attempt {attempt}/{attempts}: {err}. Retrying in {delay}s..."
                    )
                    time.sleep(delay)
            return None  # explicit return to satisfy RET503
        return wrapper
    return decorator


def verify_connection_target(group: str):
    """
    Verify that the connection status matches the specified target group.

    Args:
        group: Target group (country, city, server group, etc.)

    Returns:
        tuple: (success: bool, message: str)
    """
    from lib import daemon
    status_info = daemon.get_status_data()

    # Quick connect countries
    if group == "":
        result = status_info["country"] in QUICK_CONNECT_COUNTRIES
        if result:
            return True, f"Country '{status_info['country']}' is in quick connect countries"
        return False, f"Country '{status_info.get('country')}' not in {QUICK_CONNECT_COUNTRIES}"

    # Standard VPN servers
    if group == "Standard_VPN_Servers":
        result = 'group' not in status_info
        if result:
            return True, "Connected to standard VPN server (no group field)"
        return False, f"Expected no 'group' field, but found: {status_info.get('group')}"

    # Country code check
    if group in COUNTRY_CODES:
        country_code_index = COUNTRY_CODES.index(group)
        expected = COUNTRIES[country_code_index].replace("_", " ")
        if expected in status_info["country"]:
            return True, f"Country code '{group}' matches: '{expected}' in '{status_info['country']}'"
        return False, f"Expected '{expected}' in country, got '{status_info.get('country')}'"

    # Country name check
    if group in COUNTRIES:
        expected = group.replace("_", " ")
        if expected in status_info["country"]:
            return True, f"Country '{expected}' found in '{status_info['country']}'"
        return False, f"Expected '{expected}' in country, got '{status_info.get('country')}'"

    # City check
    if group in CITIES:
        expected = group.replace("_", " ")
        if expected in status_info["city"]:
            return True, f"City '{expected}' found in '{status_info['city']}'"
        return False, f"Expected '{expected}' in city, got '{status_info.get('city')}'"

    # Group check
    if group in ALL_GROUPS:
        expected = group.replace("_", " ")
        if expected in status_info["group"]:
            return True, f"Group '{expected}' found in '{status_info['group']}'"
        return False, f"Expected '{expected}' in group, got '{status_info.get('group')}'"

    # Hostname check (fallback)
    if group in status_info["hostname"]:
        return True, f"'{group}' found in hostname '{status_info['hostname']}'"
    return False, f"Expected '{group}' in hostname, got '{status_info.get('hostname')}'"

# set defaults and set pq to off
def set_defaults_wrapped(args=""):
    output = sh_no_tty.nordvpn.set.defaults(args)
    sh_no_tty.nordvpn.set.pq(CliToggle.OFF)
    return output
