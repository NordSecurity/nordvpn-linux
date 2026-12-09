from contextlib import contextmanager
import socket
import struct
import time

import dns.resolver
import requests
import sh

from . import daemon, firewall, info, logging, retry_on_exc, API_EXTERNAL_IP
from lib.shell import sh_no_tty

# private variable for storing routes
_blackholes = []

FWMARK = 0xE1F1

class RouteInfo:
    def __init__(self, ip_route_line: str):
        self.destination = None
        self.gateway = None
        self.interface = None
        self.metric = None
        self.src = None
        self.scope = None
        self.proto = None
        self.type = None

        self._parse_line(ip_route_line)

    def _parse_line(self, line: str):
        tokens = line.strip().split()
        if not tokens:
            return

        # The first token is either a CIDR or "default"
        self.destination = tokens[0]

        self.gateway = self._extract_token(tokens, "via")
        self.interface = self._extract_token(tokens, "dev")
        self.metric = self._extract_token(tokens, "metric", convert=int)
        self.src = self._extract_token(tokens, "src")
        self.scope = self._extract_token(tokens, "scope")
        self.proto = self._extract_token(tokens, "proto")
        self.type = self._extract_token(tokens, "type")

    def _extract_token(self, tokens, key, convert=str):
        try:
            return convert(tokens[tokens.index(key) + 1])
        except (ValueError, IndexError):
            return None

    def __repr__(self):
        return f"<RouteInfo destination={self.destination}, gateway={self.gateway}, interface={self.interface}, metric={self.metric}, src={self.src}, scope={self.scope}, proto={self.proto}, type={self.type}>"

    def routes_ip(self, ip: str) -> bool:
        result = sh_no_tty.ip.route.get(ip).stdout.decode().strip()
        tokens = result.split()

        resolved_dev = self._extract_token(tokens, "dev")
        resolved_via = self._extract_token(tokens, "via")
        resolved_src = self._extract_token(tokens, "src")

        if self.interface and resolved_dev != self.interface:
            return False
        if self.gateway and resolved_via and resolved_via != self.gateway:
            return False
        return not (self.src and resolved_src and resolved_src != self.src)

    @staticmethod
    def default_route_info() -> "RouteInfo":
        output = sh_no_tty.ip.route.show("default").stdout.decode()
        return RouteInfo(output)


def is_internet_reachable(ip_address="1.1.1.1", port=443, retry=5) -> bool:
    def _check():
        try:
            sock = socket.create_connection((ip_address, port), timeout=2)
            sock.close()
            return True
        except Exception as e:  # noqa: BLE001
            logging.log(f"is_internet_reachable failed {ip_address}: {e}")
            res = sh_no_tty.sudo.nft.list.ruleset()
            logging.log(f"is_internet_reachable {res}")
            raise
    result = retry_on_exc(attempts=retry, delay=1, raise_exc=False)(_check)()
    return bool(result)


def is_internet_reachable_outside_vpn_fwmark(retry=5, ip_address="1.0.0.1") -> bool:
    """Returns True when remote host is reachable by its public IP outside VPN tunnel, using fwmark."""
    def _check():
        try:
            response = sh_no_tty.sudo.ping("-c", "1", "-m", f"{FWMARK}", "-w", "1", ip_address)
            return "icmp_seq=" in response
        except sh.ErrorReturnCode as ex:
            print(f"is_internet_reachable_outside_vpn_fwmark - failed {ex}")
            raise
    result = retry_on_exc(attempts=retry, delay=1, raise_exc=False)(_check)()
    return bool(result)


def is_internet_reachable_outside_vpn(retry=5, ip_address="1.0.0.1") -> bool:
    """Returns True when remote host is reachable by its public IP outside VPN tunnel."""
    def _check():
        try:
            response = sh_no_tty.sudo.ping("-I", "eth0", "-c", "1", "-w", "1", ip_address)
            return "icmp_seq=" in response
        except sh.ErrorReturnCode as ex:
            print(f"is_internet_reachable_outside_vpn - failed {ex}")
            raise
    result = retry_on_exc(attempts=retry, delay=1, raise_exc=False)(_check)()
    return bool(result)


def _is_dns_resolvable(domain="nordvpn.com", retry=5, nameserver="103.86.96.100") -> bool:
    """Returns True when domain resolution is working."""
    def _check():
        try:
            resolver = dns.resolver.Resolver()
            resolver.nameservers = [nameserver]  # specify server so it will not get the result from the docker host
            answer = resolver.resolve(domain, "A", lifetime=5)
            logging.log(f"_is_dns_resolvable: DNS {domain} - {answer}")
            return True
        except Exception as e:  # noqa: BLE001
            logging.log(f"_is_dns_resolvable: DNS {domain} FAILURE. Error: {e}")
            raise
    result = retry_on_exc(attempts=retry, delay=1, raise_exc=False)(_check)()
    return bool(result)


def is_not_available(retry=5) -> bool:
    """Returns True when network access is not available."""

    if daemon.is_init_systemd():
        sh_no_tty.sudo("resolvectl", "flush-caches")

    # If assert below fails, and you are running Kill Switch tests on your machine, inside of Docker,
    # set DNS in resolv.conf of your system to anything else but 127.0.0.53
    has_internet = is_internet_reachable(retry=retry, ip_address="8.8.8.8")
    dns_works = _is_dns_resolvable(retry=retry)
    logging.log(f"is_not_available internet {has_internet}, DNS: {dns_works}")
    if has_internet or dns_works:
        # add extra logging to understand more about the system
        _is_dns_resolvable(domain="example.com", retry=1, nameserver="1.0.0.1")
        _is_dns_resolvable(retry=1)
    return not has_internet and not dns_works


def is_available(retry=5) -> bool:
    """Returns True when network access is available or throws AssertionError otherwise."""
    assert is_internet_reachable_outside_vpn_fwmark(retry=retry), "Internet should be reachable outside VPN tunnel"
    assert is_internet_reachable(retry=retry), "Internet should be reachable"
    assert _is_dns_resolvable(retry=retry), "DNS should be resolvable"
    return True


def is_connected() -> bool:
    """Returns True when connected to VPN server or throws AssertionError otherwise."""
    assert daemon.is_connected(), "VPN should be connected"
    assert is_available(), "Network should be available"
    return True


def is_disconnected(retry=5) -> bool:
    """Returns True when not connected to VPN server or throws AssertionError otherwise."""
    assert not firewall.is_active(), "Firewall is not configured"
    assert daemon.is_disconnected()
    assert is_available(retry), "There is internet"
    return True


# start the networking and wait for completion
def start(default_gateway: dict):
    """Must pass default_gateway returned from stop()."""
    if daemon.is_init_systemd():
        for interface, gateway in default_gateway.items():
            sh_no_tty.sudo.ip.route.add.default.via(gateway, "dev", interface)
    else:
        sh_no_tty.sudo.ip.link.set.dev.eth0.up()
        cmd = sh_no_tty.sudo.ip.route.add.default.via.bake(default_gateway["eth0"])
        cmd.dev.eth0()

    logging.log("starting network")
    logging.log(f"State of default route after start: {sh_no_tty.sudo.ip.route.show.default()}")
    while is_not_available():
        time.sleep(1)

    logging.log(info.collect())


# stop the networking and wait for completion
def stop() -> dict:
    """Returns default_gateway to be used when starting network again."""
    default_gateway = {}
    for line in sh_no_tty.ip.route().split("\n"):
        if line.startswith("default"):
            default_gateway[line.split()[4]] = line.split()[2]
    assert default_gateway, f"Couldn't find default gateway. Ip route are next: {sh_no_tty.ip.route()}"

    logging.log(f"Default routing before stopping network {sh_no_tty.sudo.ip.route.show.default()}")
    if daemon.is_init_systemd():
        sh_no_tty.sudo.ip.route("del", "default")
        logging.log(f"State of default route after stop: {sh_no_tty.ip.route.show.default()}")
    else:
        sh_no_tty.sudo.ip.link.set.dev.eth0.down()

    logging.log(f"stopping network {default_gateway}")
    assert is_not_available(), "Network should not be available after stopping it"
    logging.log(info.collect())
    return default_gateway


@contextmanager
def remove_default_gateway():
    default_gateway = ""
    try:
        default_gateway = stop()
        yield
    finally:
        if default_gateway != "":
            start(default_gateway=default_gateway)


# block url by domain
def block(url):
    _, _, ips = socket.gethostbyname_ex(url)
    for ip in ips:
        destination = f"{ip}/32"
        if destination not in _blackholes:
            sh_no_tty.sudo.ip.route.add.blackhole(destination)
            _blackholes.append(destination)


# unblock all blocker domains
def unblock():
    for destination in reversed(_blackholes):
        sh_no_tty.sudo.ip.route.delete(destination)
        _blackholes.pop()


def get_external_device_ip(timeout=5) -> str:
    """Returns external device IP."""
    # Make sure new session is used for the HTTP request to avoid failures when jumping to and from
    # VPN connections
    with requests.Session() as session:
        return session.get(API_EXTERNAL_IP, timeout=timeout).json().get("ip")


def get_external_device_country(timeout=5) -> str:
    """Returns external device country."""
    with requests.Session() as session:
        return session.get(API_EXTERNAL_IP, timeout=timeout).json().get("country")


def generate_traffic(retry=1):
    # use an invalid server name to be sure that there will be DNS requests and that the result will not be from OS cache
    _is_dns_resolvable(domain="invalid-server-name.com", retry=retry)


def get_default_gateway(interface: str | None = None) -> str | None:
    """
    Return the default gateway IP. If `interface` is given (e.g. 'eth0'),

    return the default gateway for that interface only.
    """
    with open("/proc/net/route") as f:
        next(f)  # skip header
        for line in f:
            fields = line.strip().split()
            iface, dest, gateway, flags = fields[0], fields[1], fields[2], int(fields[3], 16)
            # Default route: destination 0.0.0.0 and RTF_GATEWAY flag (0x2)
            if dest != "00000000" or not (flags & 0x2):
                continue
            if interface and iface != interface:
                continue
            # Gateway is little-endian hex; convert to dotted-quad
            return socket.inet_ntoa(struct.pack("<L", int(gateway, 16)))
    return None
