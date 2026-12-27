import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/controls/controls.dart' show Toggle;
import 'package:nushi/daemon/login_item.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/native/conventions.dart';
import 'package:nushi/native/native.dart';
import 'package:nushi/run_state.dart';

import 'harness.dart';

void main() {
  const channel = MethodChannel('nushi/login');
  late List<MethodCall> calls;
  late String status;

  setUp(() {
    calls = [];
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(channel, (call) async {
          calls.add(call);
          if (call.method == 'set') {
            status = call.arguments == true ? 'enabled' : 'notRegistered';
          }
          return status;
        });
  });
  tearDown(
    () => TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(channel, null),
  );

  Future<void> show(WidgetTester tester) =>
      tester.pumpWidget(themed(const StartAtLogin()));

  testWidgets('the switch registers and unregisters the login item', (
    tester,
  ) async {
    status = 'notRegistered';
    await show(tester);
    await tester.pump();
    expect(tester.widget<Toggle>(find.byType(Toggle)).value, isFalse);
    await tester.tap(find.byType(Toggle));
    await tester.pump();
    expect(calls.last.method, 'set');
    expect(calls.last.arguments, true);
    expect(tester.widget<Toggle>(find.byType(Toggle)).value, isTrue);
    await tester.tap(find.byType(Toggle));
    await tester.pump();
    expect(calls.last.arguments, false);
    expect(tester.widget<Toggle>(find.byType(Toggle)).value, isFalse);
  });

  testWidgets('waiting for approval says so and opens Login Items', (
    tester,
  ) async {
    status = 'requiresApproval';
    await show(tester);
    await tester.pump();
    expect(tester.widget<Toggle>(find.byType(Toggle)).value, isTrue);
    await tester.tap(find.text('Open Login Items…'));
    await tester.pump();
    expect(calls.last.method, 'openSettings');
  });

  testWidgets("on Windows, waiting names Windows's list: Startup apps", (
    tester,
  ) async {
    native.conventions = windowsConventions;
    status = 'requiresApproval';
    await show(tester);
    await tester.pump();
    expect(
      find.text('Allow Nushi in Startup apps to start it.'),
      findsOneWidget,
    );
    await tester.tap(find.text('Open Startup apps…'));
    await tester.pump();
    expect(calls.last.method, 'openSettings');
  });

  testWidgets('never registered reads as off; no channel, no row', (
    tester,
  ) async {
    status = 'notFound'; // what macOS says before the first register
    await show(tester);
    await tester.pump();
    expect(tester.widget<Toggle>(find.byType(Toggle)).value, isFalse);
    await tester.pumpWidget(const SizedBox());
    TestDefaultBinaryMessengerBinding.instance.defaultBinaryMessenger
        .setMockMethodCallHandler(channel, null);
    forgetRunState(); // an app launched where nothing answers
    await show(tester);
    await tester.pump();
    expect(find.byType(Toggle), findsNothing);
  });
}
