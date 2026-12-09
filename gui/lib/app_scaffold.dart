import 'package:flutter/foundation.dart';
import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:nordvpn/constants.dart';
import 'package:nordvpn/data/providers/vpn_status_controller.dart';
import 'package:nordvpn/i18n/strings.g.dart';
import 'package:nordvpn/internal/scaler_responsive_box.dart';
import 'package:nordvpn/router/routes.dart';
import 'package:nordvpn/theme/app_navigation_bar_theme.dart';
import 'package:nordvpn/widgets/app_navigation_bar.dart';

enum NavDestination {
  home(
    route: AppRoute.vpn,
    iconOff: "home_off.svg",
    iconOn: "home_on.svg",
    iconOffConnected: "home_off_connected.svg",
    iconOnConnected: "home_on_connected.svg",
    key: Key("homeNavIcon"),
  ),
  settings(
    route: AppRoute.settings,
    iconOff: "settings_navigation_off.svg",
    iconOn: "settings_navigation_on.svg",
    key: Key("settingsNavIcon"),
  ),
  showcase(
    route: AppRoute.showcase,
    iconOff: "notifications_off.svg",
    iconOn: "notifications_on.svg",
    debugOnly: true,
  );

  final AppRoute route;
  final String iconOff;
  final String iconOn;
  final String iconOffConnected;
  final String iconOnConnected;
  final Key? key;
  final bool debugOnly;

  const NavDestination({
    required this.route,
    required this.iconOff,
    required this.iconOn,
    String? iconOffConnected,
    String? iconOnConnected,
    this.key,
    this.debugOnly = false,
  }) : iconOffConnected = iconOffConnected ?? iconOff,
       iconOnConnected = iconOnConnected ?? iconOn;

  String icon({required bool selected, required bool connected}) =>
      switch ((selected, connected)) {
        (true, true) => iconOnConnected,
        (true, false) => iconOn,
        (false, true) => iconOffConnected,
        (false, false) => iconOff,
      };

  static List<NavDestination> get visible =>
      values.where((d) => !d.debugOnly || kDebugMode).toList(growable: false);

  static NavDestination? fromRoute(String location) {
    final topLevel = location.indexOf("/", 1);
    final prefix = topLevel != -1 ? location.substring(0, topLevel) : location;
    for (final dest in visible) {
      if (dest.route.toString() == prefix) return dest;
    }
    return null;
  }

  String get semanticLabel => switch (this) {
    NavDestination.home => t.ui.nordVpn,
    NavDestination.settings => t.ui.settings,
    NavDestination.showcase => 'Showcase',
  };
}

// The widget will be created for each route and will contain a navigation bar,
// app bar and display the screen specific screen
final class AppScaffold extends StatelessWidget {
  final Widget child;

  const AppScaffold({super.key, required this.child});

  @override
  Widget build(BuildContext context) {
    final destinations = NavDestination.visible;
    final location = GoRouterState.of(context).uri.toString();
    final current = NavDestination.fromRoute(location);

    return Scaffold(
      body: FocusTraversalGroup(
        policy: OrderedTraversalPolicy(),
        child: Row(
          children: [
            FocusTraversalOrder(
              order: const NumericFocusOrder(0),
              child: FocusTraversalGroup(
                child: AppNavigationBar(
                  items: [
                    for (final dest in destinations)
                      _buildNavItem(context, dest, selected: dest == current),
                  ],
                ),
              ),
            ),
            Expanded(
              child: FocusTraversalOrder(
                order: const NumericFocusOrder(1),
                child: FocusTraversalGroup(
                  child: ScalerResponsiveBox(
                    maxWidth: windowMaxSize.width,
                    child: child,
                  ),
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _buildNavItem(
    BuildContext context,
    NavDestination dest, {
    required bool selected,
  }) {
    final theme = context.appNavigationBarTheme;
    final textScaler = MediaQuery.textScalerOf(context);
    final item = _NavItem(dest: dest, selected: selected);

    if (!dest.debugOnly) return item;

    return ClipRect(
      child: SizedBox(
        width: textScaler.scale(theme.containerWidth),
        height: textScaler.scale(theme.containerHeight),
        child: Banner(
          textStyle: const TextStyle(
            fontWeight: FontWeight.bold,
            fontSize: 8,
            color: Colors.white,
          ),
          message: "DEBUG",
          shadow: const BoxShadow(color: Colors.transparent),
          location: BannerLocation.bottomEnd,
          child: item,
        ),
      ),
    );
  }
}

final class _NavItem extends ConsumerWidget {
  final NavDestination dest;
  final bool selected;

  const _NavItem({required this.dest, required this.selected});

  @override
  Widget build(BuildContext context, WidgetRef ref) {
    final connected =
        dest == NavDestination.home &&
        ref.watch(
          vpnStatusControllerProvider.select(
            (status) => status.value?.isConnected() ?? false,
          ),
        );

    return AppNavigationBarItem(
      key: dest.key,
      icon: dest.icon(selected: selected, connected: connected),
      selected: selected,
      label: dest.semanticLabel,
      onClick: () => context.navigateToRoute(dest.route),
    );
  }
}
