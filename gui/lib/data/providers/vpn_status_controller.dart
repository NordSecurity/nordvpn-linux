import 'package:grpc/grpc.dart' hide ConnectionState;
import 'package:nordvpn/data/models/city.dart';
import 'package:nordvpn/data/models/connect_arguments.dart';
import 'package:nordvpn/data/models/country.dart';
import 'package:nordvpn/data/models/pause.dart';
import 'package:nordvpn/data/models/vpn_status.dart';
import 'package:nordvpn/data/providers/app_state_provider.dart';
import 'package:nordvpn/data/providers/popups_provider.dart';
import 'package:nordvpn/data/providers/toasts_provider.dart';
import 'package:nordvpn/data/providers/vpn_settings_controller.dart';
import 'package:nordvpn/data/repository/daemon_status_codes.dart';
import 'package:nordvpn/data/repository/vpn_repository.dart';
import 'package:nordvpn/logger.dart';
import 'package:nordvpn/pb/daemon/state.pbenum.dart';
import 'package:nordvpn/pb/daemon/status.pb.dart';
import 'package:nordvpn/pb/daemon/uievent.pbenum.dart';
import 'package:riverpod_annotation/riverpod_annotation.dart';
import 'package:nordvpn/data/models/vpn_protocol.dart';

part 'vpn_status_controller.g.dart';

typedef _VpnRepoFn = Future<int> Function(VpnRepository);

/// Handles the VPN connection functionality
@Riverpod(keepAlive: true)
class VpnStatusController extends _$VpnStatusController
    implements VpnStatusObserver, PauseEventsObserver {
  @override
  FutureOr<VpnStatus> build() async {
    final status = await ref.read(vpnRepositoryProvider).fetchStatus();
    _registerNotifications();

    if (status.state == ConnectionState.PAUSED) {
      // show the toast if the gui starts while already paused
      ref
          .read(toastsProvider.notifier)
          .show(Duration(seconds: status.pauseRemainingDurationSec));
    } else {
      // clear any stale toast left over from a previous paused session
      ref.read(toastsProvider.notifier).closeToast();
    }

    return VpnStatus.fromStatusResponse(status);
  }

  /// Connect to a VPN server.
  ///
  /// For regular connections from the server list, quick connect, etc.
  Future<void> connect(ConnectArguments? args) {
    return _doAndShowPopup(
      (vpn) => vpn.connect(
        args ?? ConnectArguments(),
        itemName: UIEvent_ItemName.CONNECT,
      ),
    );
  }

  /// Connect from the Recent Connections list.
  Future<void> connectFromRecents(ConnectArguments args) {
    return _doAndShowPopup(
      (vpn) => vpn.connect(args, itemName: UIEvent_ItemName.CONNECT_RECENTS),
    );
  }

  Future<int> reconnect(ConnectionParameters args) =>
      _doAndShowPopup((vpn) => vpn.reconnect(args));

  Future<int> reconnectWithNewProtocol(
    ConnectionParameters args, {
    required VpnProtocol protocol,
  }) async {
    final res = await ref
        .read(vpnSettingsControllerProvider.notifier)
        .setVpnProtocol(protocol);

    if ((res != DaemonStatusCode.success) &&
        (res != DaemonStatusCode.nothingToDo)) {
      logger.e("failed to set the new protocol: $res");
      return res;
    }

    return reconnect(args);
  }

  Future<void> disconnect() => _doAndShowPopup((vpn) => vpn.disconnect());

  Future<void> pauseConnection(PauseLength pauseValue) =>
      _doAndShowPopup((vpn) => vpn.pauseConnection(pauseValue));

  Future<int> cancelConnect() => _doAndShowPopup((vpn) => vpn.cancelConnect());

  Future<int> _doAndShowPopup(_VpnRepoFn fn) async {
    final vpnProvider = ref.read(vpnRepositoryProvider);
    int status = DaemonStatusCode.success;

    try {
      status = await fn(vpnProvider);
    } on GrpcError catch (e) {
      // Convert gRPC Error into DaemonStatusCode
      status = DaemonStatusCode.fromGrpcError(e);
    } catch (e) {
      // Unexpected error during the gRPC call
      status = DaemonStatusCode.failure;
      // Log the error
      logger.e("Unexpected error: $e");
    }

    if (status == DaemonStatusCode.failure) {
      status = DaemonStatusCode.failedToConnectToVpn;
    }

    if (!ref.mounted) return status;

    ref.read(popupsProvider.notifier).show(status);
    return status;
  }

  void _registerNotifications() {
    final notification = ref.read(appStateProvider);
    notification.addVpnStatusObserver(this);
    notification.addPauseEventsObserver(this);
    ref.onDispose(() {
      notification.removePauseEventsObserver(this);
      notification.removeVpnStatusObserver(this);
    });
  }

  @override
  void onVpnStatusChanged(StatusResponse status) {
    if (!state.hasValue) {
      // if there is no status already fetched it is not possible to construct the status
      logger.d("ignore VPN status changed because app doesn't have a status");
      return;
    }

    if (state.value!.isEqualToStatusResponse(status)) {
      // if the new value is the same ignore, otherwise widgets are recreated
      logger.d(
        "ignore VPN status changed ${status.state} because they are equal",
      );
      return;
    }

    if (status.state == ConnectionState.PAUSED) {
      ref
          .read(toastsProvider.notifier)
          .show(Duration(seconds: status.pauseRemainingDurationSec));
    } else {
      ref.read(toastsProvider.notifier).closeToast();
    }

    final vpnStatus = state.value!.copyWith(
      protocol: vpnProtocolFromPb(status.vpnProtocol),
      ip: status.ip.isNotEmpty ? status.ip : null,
      hostname: status.hostname.isNotEmpty ? status.hostname : null,
      country: status.hasCountry()
          ? Country.fromCodeOrName(status.country)
          : null,
      city: status.city.isNotEmpty ? City(status.city) : null,
      status: status.state,
      connectionParameters: status.parameters,
      isMeshnetRouting: status.isMeshPeer,
    );

    state = AsyncData(vpnStatus);
  }

  @override
  void onPauseEvent(PauseEventType type) {
    var status = DaemonStatusCode.success;

    if (type == PauseEventType.RECONNECT_FAILED) {
      status = DaemonStatusCode.failedToConnectToVpn;
    }

    ref.read(popupsProvider.notifier).show(status);
  }
}
