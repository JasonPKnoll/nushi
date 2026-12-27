import 'package:flutter/services.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/alerts/alerts_windows.dart';
import 'package:nushi/alerts/taskbar_badge.dart';
import 'package:nushi/theme/tokens.dart';

import 'fake_daemon.dart' show loadFonts;
import 'harness.dart';

// The taskbar's badge on Windows: the picture the app draws for the
// runner, and what it sends. Nothing reaches a real taskbar.

const _channel = MethodChannel('nushi/alerts');

/// Pixel ([x], [y]) of [size]-square RGBA [pixels], as a colour.
Color _at(Uint8List pixels, int size, int x, int y) {
  final i = (y * size + x) * 4;
  return Color.fromARGB(pixels[i + 3], pixels[i], pixels[i + 1], pixels[i + 2]);
}

void main() {
  setUpAll(loadFonts);

  test('its size is 16 points at the window’s scale', () {
    expect(badgeSize(1), 16);
    expect(badgeSize(1.5), 24);
    expect(badgeSize(2), 32);
    expect(badgeSize(0.5), 16);
  });

  test('a count past 99 shows as 99+, and says the whole count', () {
    expect(badgeText('7'), '7');
    expect(badgeText('99'), '99');
    expect(badgeText('140'), '99+');
    expect(badgeDescription('1'), '1 chat needs you');
    expect(badgeDescription('140'), '140 chats need you');
  });

  testWidgets('the picture is a needs-you disc with the count on it, its '
      'corners clear', (tester) async {
    final pixels = (await tester.runAsync(() => badgePixels('3', 32)))!;
    expect(pixels, hasLength(32 * 32 * 4));
    expect(_at(pixels, 32, 0, 0).a, 0, reason: 'a corner');
    expect(_at(pixels, 32, 31, 31).a, 0, reason: 'a corner');
    // The disc's edge, left of centre, is the needs-you colour, opaque
    // and not premultiplied.
    expect(_at(pixels, 32, 3, 16), Tokens.light.needs);
    // The digit's ink is somewhere in the middle.
    final inked = [
      for (var y = 8; y < 24; y++)
        for (var x = 8; x < 24; x++)
          if (_at(pixels, 32, x, y) == Tokens.light.onAccent) (x, y),
    ];
    expect(inked, isNotEmpty);
  });

  testWidgets('the center sends the picture at the window’s scale, and none '
      'for no count; a later badge wins', (tester) async {
    final calls = <Map<String, Object?>>[];
    tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(_channel, (
      c,
    ) async {
      if (c.method == 'badge') {
        calls.add((c.arguments as Map).cast<String, Object?>());
      }
      return null;
    });
    addTearDown(
      () => tester.binding.defaultBinaryMessenger.setMockMethodCallHandler(
        _channel,
        null,
      ),
    );
    viewport(tester, const Size(800, 600), ratio: 2);
    const center = WindowsAlertCenter();
    await tester.runAsync(() => center.badge('2'));
    expect(calls.single['description'], '2 chats need you');
    expect(calls.single['size'], 32);
    expect(calls.single['pixels'], hasLength(32 * 32 * 4));

    calls.clear();
    await tester.runAsync(
      () => Future.wait([center.badge('4'), center.badge('')]),
    );
    expect(calls, [
      {'description': ''},
    ]);
  });
}
