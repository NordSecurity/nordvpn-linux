FROM ubuntu:24.04

LABEL org.opencontainers.image.source=https://github.com/NordSecurity/nordvpn-linux

COPY requirements.txt /tmp/requirements.txt
COPY mock_ps.sh /etc/mock_ps.sh

# Install Debian packages
RUN apt-get update && \
    DEBIAN_FRONTEND=noninteractive apt-get -y --no-install-recommends install \
        # linux app
        apt-utils curl git iputils-ping sudo kmod systemd \
        # preinstall deps required by nordvpn
        xsltproc iproute2 iptables nftables \
        # systemd-resolved provides resolvectl
        systemd-resolved \
        # install wireguard tools for tests
        wireguard-tools \
        # install python for tests
        python3 python3-pip \
        # install tshark  \
        tshark \
        # changelog parsing
        dpkg-dev \
        # deb package tools
        devscripts \
        # conntrack used in tests
        conntrack \
        # ssh client used in CI
        openssh-client nmap && \
    # make sure, that Docker does not hang during installation, when we get TUI screen
    yes yes | DEBIAN_FRONTEND=teletype dpkg-reconfigure wireshark-common && \
    # cleanup
    apt-get clean && \
    rm -rf /var/lib/apt/lists/*

# Install Python packages for tests
RUN python3 -m pip install --break-system-packages --no-cache-dir -r /tmp/requirements.txt && rm -rf /tmp/*

ARG USER_ID=1000
ARG GROUP_ID=1000

# Ubuntu 24.04 base image ships with a default "ubuntu" user/group pre-occupying
# UID/GID 1000, which causes "groupadd: GID '1000' already exists" and
# "useradd: UID 1000 is not unique" errors. Remove the conflicting user/group
# first before creating qa with the desired UID/GID.
RUN groupadd --system nordvpn \
    && (getent passwd ${USER_ID} | cut -d: -f1 | xargs -r userdel -r || true) \
    && (getent group ${GROUP_ID} | cut -d: -f1 | xargs -r groupdel || true) \
    && groupadd -g ${GROUP_ID} qa \
    && useradd -l -m -u ${USER_ID} -g qa -G nordvpn qa \
    && echo "qa ALL=(ALL) NOPASSWD: ALL" > /etc/sudoers.d/99-qa \
    && chmod 0440 /etc/sudoers.d/99-qa \
    && visudo -cf /etc/sudoers.d/99-qa

RUN usermod -a -G wireshark qa

USER qa

CMD ["/bin/bash"]
