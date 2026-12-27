// The phone's box whole, on its chat: idle and at work, empty and written
// in, with cards on it and messages queued, over the keyboard, on small
// screens and in large text.
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/composer_plus.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/phone/phone.dart';
import 'package:nushi/phone/phone_app.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'phone_chat_fixture.dart';
import 'phone_composer_fixture.dart';

const Map<String, ({Size size, EdgeInsets insets})> _screens = {
  ...iPhones,
  '320': (size: Size(320, 568), insets: EdgeInsets.only(top: 20)),
};

const _draft = 'Keep the old behaviour when the clock goes back';

typedef _State = ({
  ChatStatus? status,
  bool keyboard,
  Future<void> Function(WidgetTester tester, Phone phone, FakeDaemon fake)?
  make,
});

Future<void> _written(WidgetTester tester, Phone _, FakeDaemon _) =>
    write(tester, _draft);

final Map<String, _State> _states = {
  'idle': (status: fernIdle(), keyboard: false, make: null),
  'idle_draft': (status: fernIdle(), keyboard: true, make: _written),
  'busy': (status: null, keyboard: false, make: null),
  'empty_keyboard': (status: null, keyboard: true, make: null),
  'busy_draft': (status: null, keyboard: false, make: _written),
  'busy_keyboard': (status: null, keyboard: true, make: _written),
  'menu': (status: null, keyboard: true, make: _written),
  'lines': (
    status: null,
    keyboard: true,
    make: (tester, _, _) =>
        write(tester, '$_draft.\n\nThen:\n- test it\n- say so'),
  ),
  'full': (
    status: null,
    keyboard: false,
    make: (tester, phone, fake) async {
      await says(tester, fake, queue: fernQueue());
      await attachAll(tester, phone);
      await write(tester, _draft);
    },
  ),
  'waiting': (status: fernWaits(), keyboard: false, make: _written),
};

Future<void> _draw(
  WidgetTester tester,
  String state,
  String screen, {
  Brightness brightness = Brightness.light,
  double scale = 1,
}) async {
  final (:size, :insets) = _screens[screen]!;
  final (:status, :keyboard, :make) = _states[state]!;
  final (phone, fake) = await openFern(
    tester,
    c: fernChat(status: status),
    items: state == 'waiting'
        ? [...fernItems().take(6), fernPermission()]
        : null,
    size: size,
    insets: insets,
    brightness: brightness,
    scale: scale,
  );
  await says(tester, fake, config: fernConfig());
  await make?.call(tester, phone, fake);
  if (keyboard) {
    await tester.tap(boxField);
    phone.platform.keyboard.value =
        (size.height * (size.width > size.height ? 0.52 : 0.4)).roundToDouble();
  }
  await tester.pumpAndSettle();
  if (state == 'menu') {
    await tester.tap(find.byType(PlusButton));
    await tester.pumpAndSettle();
    expect(find.text('Paste'), findsOne);
  }
  expectTextInside(tester, size.width);
  final at = [
    'chat_box_$state',
    screen,
    if (scale != 1) 'x$scale',
    if (brightness == Brightness.dark) 'dark',
  ].join('_');
  await render(tester, find.byType(PhoneApp), at);
  phone.platform.keyboard.value = 0;
  await tester.pumpAndSettle();
  await endPhone(tester, phone);
}

void main() {
  setUpAll(loadFonts);

  for (final state in _states.keys) {
    for (final b in renderThemes) {
      testWidgets(
        '$state at 390, ${b.name}',
        (tester) => _draw(tester, state, '390', brightness: b),
      );
    }
    for (final (screen, scale) in const [
      ('320', 1.0),
      ('320', 2.0),
      ('430', 1.0),
      ('landscape', 1.0),
      ('landscape', 1.6),
    ]) {
      testWidgets(
        '$state at $screen, text at $scale',
        (tester) => _draw(tester, state, screen, scale: scale),
      );
    }
  }
}
