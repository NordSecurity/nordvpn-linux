import 'package:flutter_test/flutter_test.dart';
import 'package:nordvpn/data/models/vpn_protocol.dart';
import 'package:nordvpn/data/repository/daemon_status_codes.dart';
import 'package:nordvpn/internal/popup_codes.dart';
import 'package:nordvpn/widgets/advanced_list_tile.dart';
import 'package:nordvpn/widgets/on_off_switch.dart';
import 'package:nordvpn/widgets/radio_button.dart';
import 'package:nordvpn/i18n/strings.g.dart';

import 'finders.dart';
import 'screen_handle.dart';
import 'test_helpers.dart';

final class ConnectionSettingsScreenHandle extends ScreenHandle {
  ConnectionSettingsScreenHandle(super.app);

  bool isAutoConnectSwitchOn() {
    final widget = app.tester.widget<OnOffSwitch>(autoConnectSwitch());
    return widget.value;
  }

  bool isKillSwitchOn() {
    final widget = app.tester.widget<OnOffSwitch>(killSwitchToggle());
    return widget.value;
  }

  Future<void> clickAutoConnectSwitch() async {
    await app.tester.tap(autoConnectSwitch());
    await app.refreshAppState();
  }

  bool isAutoConnectTileEnabled() {
    final widget = app.tester.widget<AdvancedListTile>(autoConnectTile());
    return widget.enabled;
  }

  bool isProtocolSelected(VpnProtocol protocol) {
    final widget = app.tester.widget<RadioButton<VpnProtocol>>(
      vpnProtocolRadio(protocol),
    );
    return widget.groupValue == protocol;
  }

  Future<void> setProtocol(VpnProtocol protocol) async {
    await app.tester.tap(vpnProtocolRadio(protocol));
    await app.refreshAppState();
  }

  bool isReconnectPopupVisible() {
    return app.tester.isPopupVisible(
      popupId: PopupCodes.reconnectToChangeProtocol,
      popupTitle: t.ui.reconnectToChangeProtocol,
    );
  }

  Future<void> reconnectPopupClose({required bool reconnect}) async {
    final popup = app.tester.findPopupWithId(
      PopupCodes.reconnectToChangeProtocol,
    );
    expect(popup, findsOne);

    if (reconnect) {
      await app.tester.tap(
        find.descendant(matching: find.text(t.ui.reconnectNow), of: popup),
      );
    } else {
      await app.tester.tap(
        find.descendant(matching: find.text(t.ui.cancel), of: popup),
      );
    }

    await app.refreshAppState();
  }

  bool isProtocolIncompatibleWithAutoConnectPopupVisible(VpnProtocol protocol) {
    return app.tester.isPopupVisible(
      popupId: DaemonStatusCode.protocolIsIncompatibleWithAutoconnect,
      popupTitle: t.ui.incompatibleProtocolWithAutoConnectTitle(
        technology: protocol.displayName(),
      ),
    );
  }
}
