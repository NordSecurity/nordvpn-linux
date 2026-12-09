import 'package:flutter_test/flutter_test.dart';
import 'package:nordvpn/constants.dart';
import 'package:nordvpn/i18n/strings.g.dart';
import 'package:nordvpn/data/models/vpn_protocol.dart';
import 'package:nordvpn/pb/daemon/set.pb.dart';

import '../../test/utils/test_helpers.dart';

void runConnectSettingsTests() async {
  group("test auto-connect screen", () {
    testWidgets("can be enabled and disabled", (tester) async {
      final app = await tester.setupIntegrationTests();

      // initially, auto-connect is off
      final connectionSettings = await app.goToConnectionSettingsScreen();
      expect(connectionSettings.isAutoConnectSwitchOn(), isFalse);
      expect(connectionSettings.isAutoConnectTileEnabled(), isFalse);

      // enable
      await connectionSettings.clickAutoConnectSwitch();

      expect(connectionSettings.isAutoConnectSwitchOn(), isTrue);
      expect(connectionSettings.isAutoConnectTileEnabled(), isTrue);

      // disable again
      await connectionSettings.clickAutoConnectSwitch();

      expect(connectionSettings.isAutoConnectSwitchOn(), isFalse);
      expect(connectionSettings.isAutoConnectTileEnabled(), isFalse);
    });
  });
  group("protocol changed", () {
    testWidgets("no reconnect popup is displayed when VPN not connected", (
      tester,
    ) async {
      final app = await tester.setupIntegrationTests();
      final connectionSettings = await app.goToConnectionSettingsScreen();

      expect(
        connectionSettings.isProtocolSelected(VpnProtocol.nordlynx),
        isTrue,
      );
      await connectionSettings.setProtocol(VpnProtocol.nordWhisper);
      expect(
        connectionSettings.isProtocolSelected(VpnProtocol.nordWhisper),
        isTrue,
      );
    });
  });

  testWidgets("reconnect popup is displayed if VPN is connected", (
    tester,
  ) async {
    final app = await tester.setupIntegrationTests();
    final vpnScreen = await app.goToVpnScreen();
    await vpnScreen.quickConnect();
    await vpnScreen.waitUntilFound(find.textContaining(t.ui.secured));

    final connectionSettings = await app.goToConnectionSettingsScreen();
    expect(connectionSettings.isProtocolSelected(VpnProtocol.nordlynx), isTrue);

    // press cancel on reconnect popup
    await connectionSettings.setProtocol(VpnProtocol.nordWhisper);
    expect(connectionSettings.isReconnectPopupVisible(), isTrue);
    await connectionSettings.reconnectPopupClose(reconnect: false);
    expect(connectionSettings.isProtocolSelected(VpnProtocol.nordlynx), isTrue);

    // press reconnect
    await connectionSettings.setProtocol(VpnProtocol.nordWhisper);
    expect(connectionSettings.isReconnectPopupVisible(), isTrue);
    await connectionSettings.reconnectPopupClose(reconnect: true);
    expect(
      connectionSettings.isProtocolSelected(VpnProtocol.nordWhisper),
      isTrue,
    );
  });

  testWidgets("incompatible auto-connect settings popup is displayed", (
    tester,
  ) async {
    final app = await tester.setupIntegrationTests();

    // set auto-connect data
    await app.appSettings.setAutoConnect(
      SetAutoconnectRequest(enabled: true, serverGroup: doubleVpn),
    );

    // connect to the VPN
    {
      final vpnScreen = await app.goToVpnScreen();
      await vpnScreen.quickConnect();
      await vpnScreen.waitUntilFound(find.textContaining(t.ui.secured));
    }

    final connectionSettings = await app.goToConnectionSettingsScreen();
    expect(connectionSettings.isProtocolSelected(VpnProtocol.nordlynx), isTrue);

    // press reconnect
    await connectionSettings.setProtocol(VpnProtocol.nordWhisper);
    expect(connectionSettings.isReconnectPopupVisible(), isTrue);
    await connectionSettings.reconnectPopupClose(reconnect: true);

    // show protocol incompatible with auto-connect
    expect(
      connectionSettings.isProtocolIncompatibleWithAutoConnectPopupVisible(
        VpnProtocol.nordWhisper,
      ),
      isTrue,
    );
    expect(connectionSettings.isProtocolSelected(VpnProtocol.nordlynx), isTrue);
    final vpnScreen = await app.goToVpnScreen();
    expect(vpnScreen.isConnectedToVPN(), isTrue);
  });
}
