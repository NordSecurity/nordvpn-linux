import 'package:flutter/material.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:flutter_svg/svg.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nordvpn/config.dart';
import 'package:nordvpn/constants.dart';
import 'package:nordvpn/data/mocks/daemon/grpc_server.dart';
import 'package:nordvpn/data/mocks/daemon/mock_daemon.dart';
import 'package:nordvpn/data/models/servers_list.dart';
import 'package:nordvpn/data/providers/servers_list_controller.dart';
import 'package:nordvpn/main.dart';
import 'package:nordvpn/pb/daemon/config/vpn_protocol.pbenum.dart';
// Protocol is also declared there, the config one is the settings value
import 'package:nordvpn/pb/daemon/servers.pb.dart' hide Technology;
import 'package:nordvpn/pb/daemon/settings.pb.dart';
import 'package:nordvpn/service_locator.dart';
import 'package:nordvpn/theme/theme.dart';
import 'package:riverpod/misc.dart' show Override;
import 'package:url_launcher_platform_interface/url_launcher_platform_interface.dart';

import 'app_ctl.dart';
import 'mock_url_launcher.dart';

extension Helper on WidgetTester {
  // duration is how much time to give for the app to run
  // timeout is how many times to run pump with duration
  // It stops when there are no more animations after <duration>
  Future<int> pumpAndSettleWithTimeout({
    Duration duration = const Duration(milliseconds: 100),
    Duration timeout = const Duration(seconds: 5),
  }) async {
    try {
      return await pumpAndSettle(
        duration,
        EnginePhase.sendSemanticsUpdate,
        timeout,
      );
    } catch (error) {
      return 1;
    }
  }

  Future<void> pumpUntilFound(
    Finder finder, {
    Duration timeout = const Duration(seconds: 5),
    Duration interval = const Duration(milliseconds: 100),
    Matcher matcher = findsOneWidget,
  }) async {
    final endTime = DateTime.now().add(timeout);
    while (DateTime.now().isBefore(endTime)) {
      await pump(interval);
      if (finder.evaluate().isNotEmpty) {
        expect(finder, matcher);
        await pumpAndSettleWithTimeout(timeout: Duration(milliseconds: 100));
        return;
      }
    }
    throw Exception('$finder within the timeout period.');
  }

  Future<void> pumpUntilTrue(
    bool Function() condition, {
    Duration timeout = const Duration(seconds: 5),
    Duration interval = const Duration(milliseconds: 100),
  }) async {
    final endTime = DateTime.now().add(timeout);
    while (DateTime.now().isBefore(endTime)) {
      await pump(interval);
      if (condition()) {
        return;
      }
    }
    throw Exception('timeout waiting for condition');
  }

  // Used in integration tests.
  // It will start the mocked GrpcServer, configure sl and create a NordVpnApp widget
  Future<AppCtl> setupIntegrationTests({
    Widget child = const NordVpnApp(),
    Config? config,
    bool skipLoadingScreen = true,
    Size? windowSize,
    Settings? appSettings,
    RecommendedServerLocation? recommendedLocation,
  }) async {
    if (config != null) {
      if (sl.isRegistered<Config>()) {
        sl.unregister<Config>();
      }
      sl.registerSingleton<Config>(config);
    }

    // ensure mock gRPC server is used
    expect(useMockDaemon, true);
    final urlLauncher = MockUrlLauncher();
    UrlLauncherPlatform.instance = urlLauncher;
    await GrpcServer.instance.start();
    GrpcServer.instance.daemon.recommendedServerLocation = recommendedLocation;
    // Set a default window size if not provided to ensure UI elements are visible
    await binding.setSurfaceSize(windowSize ?? const Size(1280, 720));
    GrpcServer.instance.account.delayDuration = skipLoadingScreen
        ? Duration.zero
        : Duration(seconds: 3);
    GrpcServer.instance.appSettings.delayDuration = Duration(milliseconds: 100);
    if (appSettings != null) {
      await GrpcServer.instance.appSettings.replaceSettings(appSettings);
    }

    await pumpWidget(
      ProviderScope(
        retry: (retryCount, error) => null,
        child: Builder(
          builder: (context) {
            final MediaQueryData data = MediaQuery.of(context);
            return MediaQuery(
              data: data.copyWith(textScaler: TextScaler.linear(1)),
              child: child,
            );
          },
        ),
      ),
    );

    await pumpAndSettleWithTimeout();
    addTearDown(() async {
      // unmount ProviderScope and
      // wait for async tasks to finish
      await pumpWidget(Container());
      await pumpAndSettle();

      await GrpcServer.instance.stop();
      await binding.setSurfaceSize(null);
    });

    return AppCtl(tester: this, urlLauncher: urlLauncher);
  }

  // The servers list the mocked daemon reports for [vpnProtocol], grouped the
  // same way the app groups it.
  Future<ServersList> mockedServersList({
    required VPNProtocol vpnProtocol,
  }) async {
    final daemon = MockDaemon();
    addTearDown(daemon.serversList.dispose);

    // the mock replies on the real event loop, not on the test's fake clock
    await runAsync(() async {
      await daemon.appSettings.updateSettings(vpnProtocol: vpnProtocol);
      await pumpEventQueue();
    });

    final container = ProviderContainer(
      overrides: [
        serversListControllerProvider.overrideWithBuild(
          (ref, notifier) => ServersList.empty(),
        ),
      ],
    );
    addTearDown(container.dispose);

    container
        .read(serversListControllerProvider.notifier)
        .onServersListChanged(daemon.serversList.serversList);

    return container.read(serversListControllerProvider).value!;
  }

  // Used in widget testing to create the MaterialApp and the theme
  // In this case the gRPC server is not started.
  Future<void> setupWidgetTest(
    Widget child, {
    List<Override> overrides = const [],
  }) async {
    await pumpWidget(
      ProviderScope(
        overrides: overrides,
        retry: (retryCount, error) => null,
        child: Builder(
          builder: (context) {
            final MediaQueryData data = MediaQuery.of(context);
            return MediaQuery(
              data: data.copyWith(textScaler: TextScaler.linear(1)),
              child: MaterialApp(
                debugShowCheckedModeBanner: true,
                title: "NordVPN",
                theme: lightTheme(),
                darkTheme: darkTheme(),
                home: Scaffold(body: child),
              ),
            );
          },
        ),
      ),
    );

    await pumpAndSettleWithTimeout();
  }

  Finder findSvgWithPath(String path) {
    return find.byWidgetPredicate(
      (widget) =>
          widget is SvgPicture &&
          widget.bytesLoader is SvgAssetLoader &&
          // check only the file name, because maybe the image is part of a subfolder from the assets
          (widget.bytesLoader as SvgAssetLoader).assetName.endsWith("/$path"),
    );
  }

  // id is a value from DaemonStatusCode
  Finder findPopupWithId(int id) {
    return find.byKey(ValueKey(id));
  }

  bool isPopupVisible({required int popupId, required String popupTitle}) {
    final popup = findPopupWithId(popupId);
    expect(popup, findsOne);

    final title = find.descendant(matching: find.text(popupTitle), of: popup);
    return title.evaluate().isNotEmpty;
  }
}
