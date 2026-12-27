import 'package:fixnum/fixnum.dart';
import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/alerts/alerts.dart';
import 'package:nushi/alerts/alerts_macos.dart';
import 'package:nushi/alerts/pairing_alerts.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.connect.client.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/settings/remote.dart';
import 'package:nushi/settings/remote_revoke.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/window/place.dart';

import 'fake_daemon.dart' show FakeDaemon, loadFonts;
import 'harness.dart';

Int64 _ago(Duration d) => Int64(fixtureNow.subtract(d).millisecondsSinceEpoch);

/// Two devices of the user's and one paired from somewhere else at 03:12
/// two days before the tests' clock; the names invented.
Remote _remote() => Remote(
  on: true,
  relay: 'wss://relay.example.com',
  state: 'connected',
  key: List.filled(32, 9),
  devices: [
    Device(
      id: 'c',
      name: 'Chrome on the Mac',
      kind: 'web',
      push: true,
      connected: true,
      paired: _ago(const Duration(days: 17)),
    ),
    Device(
      id: 'w',
      name: 'Work iPad',
      kind: 'web',
      paired: _ago(const Duration(hours: 2)),
    ),
    Device(
      id: 'x',
      name: 'iPad',
      kind: 'web',
      unconfirmed: true,
      paired: Int64(DateTime(2026, 10, 27, 3, 12).millisecondsSinceEpoch),
    ),
  ],
);

/// An alert center that keeps what it was asked to post.
class _Center implements AlertCenter {
  final posted = <(String, String, String)>[];

  @override
  Future<void> post({
    required String id,
    required String chat,
    required String title,
    required String body,
    required bool sound,
  }) async => posted.add((id, chat, title));

  @override
  Future<List<String>> delivered() async => const [];

  @override
  Future<void> withdraw(List<String> ids) async {}

  @override
  Future<void> clear(String chat) async {}

  @override
  Future<void> badge(String label) async {}

  @override
  Future<NotifyPermission?> allowed() async => NotifyPermission.allowed;

  @override
  Future<void> openSettings() async {}

  @override
  void onOpen(void Function(String chat)? open) {}
}

void main() {
  setUpAll(loadFonts);

  for (final (width, b) in [
    (1700.0, Brightness.dark),
    (720.0, Brightness.dark),
    (1700.0, Brightness.light),
    (720.0, Brightness.light),
  ]) {
    testWidgets('each row says when it was paired; one paired from '
        "somewhere else has the warning chip, It's mine and Revoke "
        '($width, ${b.name})', (tester) async {
      if (lightCopy(b)) return;
      final daemon = FakeDaemon([])
        ..on(
          (input) => input is MarkDeviceKnownRequest
              ? MarkDeviceKnownResponse()
              : null,
        );
      viewport(tester, Size(width, 600), brightness: b);
      remoteState.value = _remote();
      await tester.pumpWidget(
        themed(
          Padding(
            padding: const EdgeInsets.all(16),
            child: RemoteSection(NushiServiceClient(daemon)),
          ),
          tokens: b == Brightness.dark ? Tokens.dark : Tokens.light,
          banner: false,
        ),
      );
      await tester.pumpAndSettle();
      expect(find.text('Notifications on, connected, paired Oct 12'), findsOne);
      expect(find.text('Notifications off, paired today'), findsOne);
      expect(find.text('Notifications off, paired Oct 27, 03:12'), findsOne);
      expect(find.text('Not paired from this Mac'), findsOne);
      expect(buttonLabeled('It’s mine'), findsOne);
      // Its row has no test notification: It's mine and Revoke.
      expect(buttonLabeled('Send a test notification'), findsNWidgets(2));
      expectTextInside(tester, width);
      await render(
        tester,
        find.byType(MaterialApp),
        'remote_flagged_row_${width.toInt()}_${b.name}',
      );
      await tester.tap(buttonLabeled('It’s mine'));
      await tester.pumpAndSettle();
      expect(daemon.calls.whereType<MarkDeviceKnownRequest>().single.id, 'x');
      await tester.pump(const Duration(seconds: 5));
    }, variant: onMac);
  }

  testWidgets('Revoke and reset neither keeps nor names to pair again a '
      'device paired from somewhere else', (tester) async {
    viewport(tester, const Size(1000, 800));
    remoteState.value = _remote();
    final devices = [
      ..._remote().devices,
      Device(
        id: 'p',
        name: 'Pixel 9',
        kind: 'web',
        connected: true,
        paired: _ago(const Duration(hours: 1)),
      ),
    ];
    // The flagged iPad is connected and older than Pixel 9: kept, but for
    // its flag.
    devices[2].connected = true;
    await tester.pumpWidget(
      themed(
        RevokeDialog(
          NushiServiceClient(FakeDaemon([])),
          devices: devices,
          lost: devices.last,
          pair: () {},
        ),
        banner: false,
      ),
    );
    await tester.pumpAndSettle();
    // Kept, Chrome on the Mac isn't named to pair again; flagged, the
    // iPad is neither kept nor named. The done step the dialog makes room
    // for names the kept ones.
    expect(find.text('After a reset, pair again: Work iPad.'), findsOne);
    expect(
      find.text(
        'On Chrome on the Mac: reopen Nushi, then turn notifications on '
        'again.',
        skipOffstage: false,
      ),
      findsOne,
    );
  }, variant: onMac);

  for (final (width, b) in [
    (1700.0, Brightness.dark),
    (720.0, Brightness.dark),
    (1700.0, Brightness.light),
    (720.0, Brightness.light),
  ]) {
    testWidgets('a pairing dialog whose pairing ended with a device paired '
        'from somewhere else says so, with Open Remote access ($width, '
        '${b.name})', (tester) async {
      if (lightCopy(b)) return;
      final navigator = GlobalKey<NavigatorState>();
      viewport(tester, Size(width, 560), brightness: b);
      await tester.pumpWidget(
        MaterialApp(
          debugShowCheckedModeBanner: false,
          navigatorKey: navigator,
          theme: NushiTheme(b == Brightness.dark ? Tokens.dark : Tokens.light)
              .toThemeData(),
          home: const Scaffold(),
        ),
      );
      var opened = 0;
      addTearDown(
        watchPairings(
          navigator,
          NushiServiceClient(FakeDaemon([])),
          openRemote: () => opened++,
        ),
      );
      final mine = _remote().devices.first;
      remoteState.value = Remote(
        on: true,
        devices: [mine],
        pairing: Pairing(name: 'iPad', code: '123 456'),
      );
      await tester.pumpAndSettle();
      expect(find.text('Pair iPad?'), findsOne);
      // Something else holding the token answered: the pairing ends with a
      // flagged device the dialog didn't see before.
      remoteState.value = Remote(
        on: true,
        devices: [mine, _remote().devices.last],
      );
      await tester.pumpAndSettle();
      expect(
        find.text(
          'iPad was paired, but not from this Mac. If it isn’t yours, revoke '
          'it.',
        ),
        findsOne,
      );
      expect(find.text('This code is used up or has expired.'), findsNothing);
      await render(
        tester,
        find.byType(MaterialApp),
        'remote_pairing_elsewhere_${width.toInt()}_${b.name}',
      );
      await tester.tap(buttonLabeled('Open Remote access'));
      await tester.pumpAndSettle();
      expect(opened, 1);
      expect(find.textContaining('not from this Mac'), findsNothing);
    }, variant: onMac);
  }

  testWidgets('a pairing the dialog was open for, flagged from before, is '
      'not said to be from elsewhere', (tester) async {
    final navigator = GlobalKey<NavigatorState>();
    await tester.pumpWidget(
      MaterialApp(
        navigatorKey: navigator,
        theme: const NushiTheme(Tokens.dark).toThemeData(),
        home: const Scaffold(),
      ),
    );
    addTearDown(watchPairings(navigator, NushiServiceClient(FakeDaemon([]))));
    remoteState.value = Remote(
      on: true,
      devices: _remote().devices,
      pairing: Pairing(name: 'Phone', code: '123 456'),
    );
    await tester.pumpAndSettle();
    remoteState.value = Remote(on: true, devices: _remote().devices);
    await tester.pumpAndSettle();
    expect(find.text('This code is used up or has expired.'), findsOne);
  });

  test('a notification once per flagged device in a run, none for one '
      'the Mac allowed', () {
    final center = _Center();
    remoteState.value = _remote();
    final alerts = PairingAlerts(center: center);
    addTearDown(alerts.dispose);
    expect(center.posted, [
      ('paired:x', remoteAlertTarget, 'New device paired'),
    ]);
    remoteState.value = _remote()..state = 'connecting';
    expect(center.posted, hasLength(1));
    remoteState.value = _remote()
      ..devices.add(Device(id: 'y', name: 'Old tablet', unconfirmed: true));
    expect(center.posted.map((p) => p.$1), ['paired:x', 'paired:y']);
  });

  testWidgets("a click on a pairing's notification opens Settings › Remote "
      'access', (tester) async {
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(alertsChannel, (_) async => null);
    addTearDown(
      () => TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
          .setMockMethodCallHandler(alertsChannel, null),
    );
    final d = await FakeDaemon([]).connect(tester);
    final alerts = ChatAlerts(d);
    await TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .handlePlatformMessage(
          alertsChannel.name,
          alertsChannel.codec.encodeMethodCall(
            const MethodCall('open', remoteAlertTarget),
          ),
          (_) {},
        );
    expect(d.settingsOpen?.section, SettingsSection.remote);
    alerts.dispose();
    d.dispose();
  });
}
