import os

from lib import logging
from lib.shell import sh_no_tty

def collect():
    """Collect system information and return as multiline string."""
    link_layer_info = os.popen("sudo ip link").read() #sh.sudo.ip.link()
    network_interface_info = os.popen("sudo ip addr").read() #sh.sudo.ip.addr()
    routing_info = os.popen("sudo ip route").read() #sh.sudo.ip.route()
    firewall_info = os.popen("sudo nft list ruleset").read()
    nameserver_info = os.popen("sudo cat /etc/resolv.conf").read() #sh.sudo.cat("/etc/resolv.conf")

    # without `ww` we cannot see full process lines, as it is cut off early
    processes = sh_no_tty.ps("-efww")

    # If there are too many connections reduce to max 100000, otherwise logger will fail
    # TODO: LVPN-11148
    conntrack = os.popen("sudo conntrack -L").read()
    logging.log(data=f"conntrack: \n{conntrack[:100000]}")

    return "\n".join(
        [
            "------------------start-of-system-information-------------------",
            "Link Layer:",
            str(link_layer_info),
            "Network Interfaces:",
            str(network_interface_info),
            "Routing:",
            str(routing_info),
            "Firewall:",
            str(firewall_info),
            "DNS:",
            str(nameserver_info),
            "Processes:",
            str(processes),
            "-------------------end of system-information--------------------",
        ]
    )
