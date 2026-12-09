import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/semantics.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:nordvpn/constants.dart';
import 'package:nordvpn/data/models/app_settings.dart';
import 'package:nordvpn/data/providers/popups_provider.dart';
import 'package:nordvpn/data/providers/vpn_settings_controller.dart';
import 'package:nordvpn/data/repository/daemon_status_codes.dart';
import 'package:nordvpn/i18n/strings.g.dart';
import 'package:nordvpn/internal/popup_codes.dart';
import 'package:nordvpn/internal/scaler_responsive_box.dart';
import 'package:nordvpn/settings/settings_wrapper_widget.dart';
import 'package:nordvpn/widgets/accessible_item.dart';
import 'package:nordvpn/theme/app_theme.dart';
import 'package:nordvpn/theme/custom_dns_theme.dart';
import 'package:nordvpn/widgets/advanced_list_tile.dart';
import 'package:nordvpn/widgets/bin_button.dart';
import 'package:nordvpn/widgets/custom_error_widget.dart';
import 'package:nordvpn/widgets/loading_button.dart';
import 'package:nordvpn/widgets/loading_indicator.dart';
import 'package:nordvpn/widgets/on_off_switch.dart';
import 'package:nordvpn/widgets/input.dart';

// Widget to manage the custom DNS servers list
final class CustomDns extends ConsumerStatefulWidget {
  const CustomDns({super.key});

  @override
  ConsumerState<CustomDns> createState() => _CustomDnsState();
}

// this are used for tests to easier identify the elements
final class CustomDnsKeys {
  CustomDnsKeys._();
  static const dnsSwitch = Key("dnsSwitch");
  static const dnsAddForm = Key("dnsAddForm");
  static const dnsAddButton = Key("dnsAddButton");
  static const dnsServersList = Key("dnsServersList");
  static ValueKey dnsRemoveButton(String server) => ValueKey("remove_$server");
  static final dnsWarningMessage = Key("dnsWarningMsg");
}

enum _CustomDnsSections { status, addForm, warningMessage, dnsList }

class _CustomDnsState extends ConsumerState<CustomDns> {
  final _controller = TextEditingController();
  // used to trigger a tap for onSubmitted from text field is called
  final _buttonController = LoadingButtonController();

  @override
  void initState() {
    super.initState();
    final settings = ref.read(vpnSettingsControllerProvider).value;
    if (settings == null || settings.customDnsServers.isNotEmpty) return;
    // Custom DNS servers are not set and user just opened this page - switch
    // Custom DNS setting to false so the OnOffSwitch is off.
    WidgetsBinding.instance.addPostFrameCallback((_) {
      ref.read(vpnSettingsControllerProvider.notifier).setCustomDns(false);
    });
  }

  @override
  Widget build(BuildContext context) {
    ref.listen(vpnSettingsControllerProvider, (previous, next) {
      final before = previous?.value;
      final after = next.value;
      if (before == null || after == null) return;
      if (!_isCustomDnsEnabled(before) && _isCustomDnsEnabled(after)) {
        WidgetsBinding.instance.addPostFrameCallback((_) => _announceWarning());
      }
    });

    return ref
        .watch(vpnSettingsControllerProvider)
        .when(
          loading: () => const LoadingIndicator(),
          error: (error, stackTrace) => CustomErrorWidget(message: "$error"),
          data: (settings) => _build(context, settings),
        );
  }

  Widget _build(BuildContext context, ApplicationSettings settings) {
    final customDnsTheme = context.customDnsTheme;
    final appTheme = context.appTheme;

    // NOTE: If the toggle was changed in UI, then it stays on even when user
    // clears Custom DNS by using daemon
    final isCustomDnsEnabled = _isCustomDnsEnabled(settings);

    return SettingsWrapperWidget(
      useSeparator: false,
      spaceSize: appTheme.horizontalSpaceSmall,
      itemsCount: _CustomDnsSections.values.length,
      itemBuilder: (context, index) {
        switch (_CustomDnsSections.values[index]) {
          case _CustomDnsSections.status:
            return AccessibleItem(
              toggled: isCustomDnsEnabled,
              label: '${t.ui.useCustomDns}. ${t.ui.useCustomDnsDescription}',
              onActivate: () =>
                  unawaited(_activateCustomDns(settings, isCustomDnsEnabled)),
              child: SettingsWrapperWidget.buildListItem(
                context,
                title: t.ui.useCustomDns,
                subtitle: t.ui.useCustomDnsDescription,
                trailingLocation: TrailingLocation.center,
                trailing: OnOffSwitch(
                  key: CustomDnsKeys.dnsSwitch,
                  value: isCustomDnsEnabled,
                  shouldChange: (toValue) => _canChange(settings, toValue),
                  onChanged: (value) => _toggleCustomDns(value),
                ),
              ),
            );
          case _CustomDnsSections.addForm:
            return SettingsWrapperWidget.buildListItem(
              key: CustomDnsKeys.dnsAddForm,
              context,
              color: customDnsTheme.formBackground,
              title: "${t.ui.enterDnsAddress}:",
              titleStyle: appTheme.caption,
              subtitleWidget: ScalerResponsiveBox(
                maxWidth: customDnsTheme.dnsInputWidth,
                child: Semantics(
                  container: true,
                  child: Input(
                    key: UniqueKey(),
                    semanticsLabel: t.ui.enterDnsAddress,
                    hintText: "0.0.0.0",
                    submitDisplay: SubmitDisplay.never,
                    controller: _controller,
                    validateInput: (value) => _isValid(settings),
                    onSubmitted: (value) async {
                      _buttonController.triggerTap();
                    },
                    submitText: t.ui.add,
                    onErrorMessage: (value) => _errorMessage(value, settings),
                  ),
                ),
              ),
              trailingLocation: TrailingLocation.center,
              trailing: TextButtonTheme(
                data: TextButtonThemeData(
                  style: Theme.of(context).textButtonTheme.style?.copyWith(
                    backgroundColor: WidgetStateProperty.resolveWith((states) {
                      if (states.contains(WidgetState.focused)) {
                        return Theme.of(context).hoverColor;
                      }
                      return null;
                    }),
                  ),
                ),
                child: LoadingTextButton(
                  key: CustomDnsKeys.dnsAddButton,
                  controller: _buttonController,
                  onPressed: () => _onAddPressed(settings),
                  child: Text(
                    t.ui.add,
                    semanticsLabel: "${t.ui.enterDnsAddress} - ${t.ui.add}",
                    style: appTheme.body,
                  ),
                ),
              ),
              enabled:
                  isCustomDnsEnabled &&
                  settings.customDnsServers.length < maxCustomDnsServers,
              mergeSemantics: false,
            );
          case _CustomDnsSections.warningMessage:
            return SettingsWrapperWidget.buildListItem(
              key: CustomDnsKeys.dnsWarningMessage,
              context,
              color: customDnsTheme.formBackground,
              iconName: "warning_sign.svg",
              titleStyle: appTheme.caption,
              title: t.ui.customDnsWarning,
            );
          case _CustomDnsSections.dnsList:
            if (settings.customDnsServers.isEmpty) {
              return SizedBox.shrink();
            } else {
              return AdvancedListTile(
                title: Expanded(child: _buildServersList(context, settings)),
              );
            }
        }
      },
    );
  }

  Widget _buildServersList(BuildContext context, ApplicationSettings settings) {
    final appTheme = context.appTheme;
    final customDnsTheme = context.customDnsTheme;

    return Column(
      mainAxisSize: MainAxisSize.min,
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(t.ui.customDns, style: appTheme.captionStrong),
        Divider(
          height: appTheme.verticalSpaceSmall,
          color: customDnsTheme.dividerColor,
        ),
        ListView.builder(
          key: CustomDnsKeys.dnsServersList,
          shrinkWrap: true,
          itemCount: settings.customDnsServers.length,
          itemBuilder: (context, index) {
            final server = settings.customDnsServers[index];
            return Row(
              children: [
                ExcludeSemantics(child: Text(server, style: appTheme.body)),
                Spacer(),
                BinButton(
                  key: CustomDnsKeys.dnsRemoveButton(server),
                  semanticLabel: '${t.ui.delete} $server',
                  onPressed: () =>
                      _deleteServer(settings.customDnsServers[index]),
                ),
              ],
            );
          },
        ),
      ],
    );
  }

  @override
  void dispose() {
    _controller.dispose();
    _buttonController.disable();
    super.dispose();
  }

  bool _isCustomDnsEnabled(ApplicationSettings settings) =>
      settings.customDns || settings.customDnsServers.isNotEmpty;

  void _announceWarning() =>
      _announce(t.a11y.warningMessage(message: t.ui.customDnsWarning));

  void _announce(String message) {
    if (!mounted || !MediaQuery.supportsAnnounceOf(context)) return;
    unawaited(
      SemanticsService.sendAnnouncement(
        View.of(context),
        message,
        Directionality.of(context),
      ),
    );
  }

  bool _isAddressValid(String value) {
    return ipv4Regex.hasMatch(value);
  }

  String _errorMessage(String value, ApplicationSettings settings) {
    if (settings.customDnsServers.contains(value)) {
      return t.ui.duplicatedDnsServer;
    }
    if (!_isAddressValid(value)) {
      return t.ui.invalidFormat;
    }
    return "";
  }

  bool _isValid(ApplicationSettings settings) {
    final value = _controller.text;
    return value.isNotEmpty &&
        _isAddressValid(value) &&
        !settings.customDnsServers.contains(value);
  }

  Future<void> _onAddPressed(ApplicationSettings settings) async {
    if (_controller.text.isEmpty) return;
    if (!_isValid(settings)) {
      _announce(t.ui.invalidFormat);
      return;
    }
    await _addServer(settings);
  }

  Future<void> _addServer(ApplicationSettings settings) async {
    if (!_isValid(settings)) return;

    final res = await ref
        .read(vpnSettingsControllerProvider.notifier)
        .addCustomDns(_controller.text);

    if (res == DaemonStatusCode.success) {
      _controller.clear();
    }
  }

  Future<void> _deleteServer(String server) async {
    FocusManager.instance.primaryFocus?.unfocus();

    final res = await ref
        .read(vpnSettingsControllerProvider.notifier)
        .removeCustomDns(server);

    if (res == DaemonStatusCode.success) {
      _controller.clear();
    }
  }

  Future<void> _activateCustomDns(
    ApplicationSettings settings,
    bool value,
  ) async {
    final toValue = !value;
    if (!(await _canChange(settings, toValue))) return;
    await _toggleCustomDns(toValue);
  }

  Future<bool> _canChange(ApplicationSettings settings, bool toValue) async {
    // when user tries to disable it and Custom DNS is not empty, show
    // popup with warning and don't allow to switch to off here (it will
    // be done in popup)
    if (!toValue && settings.customDnsServers.isNotEmpty) {
      ref.read(popupsProvider.notifier).show(PopupCodes.turnOffCustomDns);
      return false;
    }

    // when user tries to enable it, but real time protection is on, we need to
    // disable RTP first - ask the user and don't allow to switch custom DNS
    // here (it will be done in popup)
    if (toValue && settings.realTimeProtection) {
      ref
          .read(popupsProvider.notifier)
          .show(PopupCodes.turnOffRealTimeProtection);
      return false;
    }

    // allow to switch only when custom DNS is empty and no conflict with RTP
    return true;
  }

  Future<void> _toggleCustomDns(bool value) async {
    ref.read(vpnSettingsControllerProvider.notifier).setCustomDns(value);
    setState(() {
      if (!value) {
        _controller.clear();
      }
    });
  }
}
