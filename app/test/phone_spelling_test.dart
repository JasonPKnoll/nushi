import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/composer/composer_phone.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/theme/theme.dart';

import 'fake_daemon.dart';
import 'harness.dart';
import 'phone_chat_fixture.dart';
import 'phone_composer_fixture.dart';

void main() {
  setUpAll(loadFonts);

  for (final scale in [1.0, 2.0]) {
    testWidgets('the browser measures the same letters as the message box '
        'at scale $scale', (tester) async {
      final (phone, _) = await openFern(tester, scale: scale);
      await write(tester, 'The seeds have sprouted. Water the leaves.');
      final call = tester.testTextInput.log.lastWhere(
        (c) => c.method == 'TextInput.setStyle',
      );
      final style = call.arguments as Map;
      final field = tester.state<EditableTextState>(find.byType(EditableText));
      final text = field.renderEditable;
      final size = PhoneBox.textSize * scale.clamp(1.15, 2.0);
      expect(style['fontFamily'], NushiTheme.uiFont);
      expect(style['fontSize'], size);
      expect(style['lineHeight'], text.preferredLineHeight);
      expect(text.textScaler.scale(text.text!.style!.fontSize!), size);
      await endPhone(tester, phone);
    });
  }
}
