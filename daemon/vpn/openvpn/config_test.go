package openvpn

import (
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/NordSecurity/nordvpn-linux/config"
	"github.com/NordSecurity/nordvpn-linux/internal"
	"github.com/NordSecurity/nordvpn-linux/test/category"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSetOpenVPNConfigRequiresServerVersion(t *testing.T) {
	category.Set(t, category.Unit)

	err := setOpenVPNConfig(config.VPNProtocol_VPN_PROTOCOL_OPENVPN_UDP, netip.MustParseAddr("192.0.2.1"), "")

	assert.ErrorIs(t, err, ErrServerVersion)
}

func TestGetConfigIdentifier(t *testing.T) {
	category.Set(t, category.Unit)

	tests := []struct {
		name     string
		protocol config.VPNProtocol
		expected openvpnID
		err      bool
	}{
		{
			name:     "udp",
			protocol: config.VPNProtocol_VPN_PROTOCOL_OPENVPN_UDP,
			expected: techUDP,
		},
		{
			name:     "tcp",
			protocol: config.VPNProtocol_VPN_PROTOCOL_OPENVPN_TCP,
			expected: techTCP,
		},
		{
			name:     "nordwhisper is not an OpenVPN protocol",
			protocol: config.VPNProtocol_VPN_PROTOCOL_NORDWHISPER,
			err:      true,
		},
		{
			name:     "unknown protocol",
			protocol: config.VPNProtocol_VPN_PROTOCOL_UNSPECIFIED,
			err:      true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := getConfigIdentifier(test.protocol)
			if test.err {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, test.expected, got)
		})
	}
}

func TestGenerateConfigXML(t *testing.T) {
	category.Set(t, category.Unit)

	tests := []struct {
		identifier openvpnID
		expected   string
	}{
		{
			identifier: techUDP,
			expected:   "<?xml version=\"1.0\"?>\n<?xml-stylesheet type=\"xml/xsl\"?>\n<config>\n  <ips>\n    <ip address=\"1.1.1.1\" />\n  </ips>\n  <technology identifier=\"openvpn_udp\"/>\n</config>\n",
		},
		{
			identifier: techTCP,
			expected:   "<?xml version=\"1.0\"?>\n<?xml-stylesheet type=\"xml/xsl\"?>\n<config>\n  <ips>\n    <ip address=\"1.1.1.1\" />\n  </ips>\n  <technology identifier=\"openvpn_tcp\"/>\n</config>\n",
		},
	}

	for _, test := range tests {
		t.Run(string(test.identifier), func(t *testing.T) {
			got, err := generateConfigXML(netip.MustParseAddr("1.1.1.1"), test.identifier)
			assert.NoError(t, err)
			assert.Equal(t, test.expected, string(got))
		})
	}
}

func TestApplyXSLTWithXsltproc_BlocksFileWrites(t *testing.T) {
	category.Set(t, category.Integration)
	_, err := exec.LookPath("xsltproc")
	require.NoError(t, err, "xsltproc is required by this test")

	dir := t.TempDir()
	target := filepath.Join(dir, "written")
	xsl := fmt.Appendf(nil, `<xsl:stylesheet version="1.0"
	xmlns:xsl="http://www.w3.org/1999/XSL/Transform"
	xmlns:exsl="http://exslt.org/common"
	extension-element-prefixes="exsl">
	<xsl:output method="text"/>
	<xsl:template match="/">
		<exsl:document href="%s" method="text">written</exsl:document>
		<xsl:text>output</xsl:text>
	</xsl:template>
</xsl:stylesheet>`,
		target,
	)
	xml := []byte(`<config/>`)

	xslPath := filepath.Join(dir, "sheet.xsl")
	xmlPath := filepath.Join(dir, "input.xml")
	require.NoError(t, os.WriteFile(xslPath, xsl, internal.PermUserRW))
	require.NoError(t, os.WriteFile(xmlPath, xml, internal.PermUserRW))
	out, err := exec.Command("xsltproc", "--nonet", xslPath, xmlPath).CombinedOutput()
	require.NoError(t, err, string(out))
	require.FileExists(t, target)
	require.NoError(t, os.Remove(target))

	// it's fine if it fails, it's important that this can't create files
	_, _ = applyXSLTWithXsltproc(xsl, xml)
	assert.NoFileExists(t, target)

	plainXSL := []byte(`<xsl:stylesheet version="1.0" xmlns:xsl="http://www.w3.org/1999/XSL/Transform">
	<xsl:output method="text"/>
	<xsl:template match="/">output</xsl:template>
</xsl:stylesheet>`)
	got, err := applyXSLTWithXsltproc(plainXSL, xml)
	assert.NoError(t, err)
	assert.Equal(t, "output", string(got))
}

func TestGenerateConfig(t *testing.T) {
	category.Set(t, category.Integration)
	_, err := exec.LookPath("xsltproc")
	require.NoError(t, err, "xsltproc is required by this test")
	tests := []struct {
		name       string
		ip         netip.Addr
		identifier openvpnID
		template   string
		config     string
		err        bool
	}{
		{
			name:       "1.0",
			ip:         netip.MustParseAddr("1.1.1.1"),
			identifier: techUDP,
			template:   configV1Template,
			config:     configV1,
		},
		{
			name:       "invalid template",
			ip:         netip.MustParseAddr("5.5.5.5"),
			identifier: techTCP,
			template:   "invalid",
			config:     "",
			err:        true,
		},
		{
			name:       "importingTemplate",
			ip:         netip.MustParseAddr("5.5.5.5"),
			identifier: techTCP,
			template: `<xsl:stylesheet xmlns:xsl="http://www.w3.org/1999/XSL/Transform" version="1.0">
	<xsl:include href="nonexistant.xsl"/>
	<xsl:apply-templates/>
</xsl:stylesheet>`,
			config: "",
			err:    true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out, err := generateConfig(tt.ip, tt.identifier, []byte(tt.template))
			assert.Equal(t, tt.err, err != nil)
			assert.Equal(t, tt.config, string(out))
		})
	}
}
