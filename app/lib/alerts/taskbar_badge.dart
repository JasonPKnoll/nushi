import 'dart:typed_data';
import 'dart:ui' as ui;

import 'package:nushi/theme/theme.dart';

/// The taskbar's badge on Windows (ADR 0178): the count on a disc of the
/// needs-you colour, which the runner puts over the app's taskbar button
/// as its overlay icon. Windows draws an overlay at the small icon's size,
/// 16 points, so a count past 99 shows as "99+" there (the description
/// beside it, which a screen reader says, has the whole count).

/// The overlay icon's side in pixels at [scale] (the window's device
/// pixel ratio): 16 points.
int badgeSize(double scale) => (16 * scale).round().clamp(16, 64);

/// What the badge for [label] (a count) shows: the count, or "99+".
String badgeText(String label) =>
    (int.tryParse(label) ?? 0) > 99 ? '99+' : label;

/// What a screen reader says of the badge for [label].
String badgeDescription(String label) =>
    label == '1' ? '1 chat needs you' : '$label chats need you';

/// The badge for [label] drawn [size] pixels square, as RGBA bytes row by
/// row, alpha not premultiplied (as an icon's are): the light palette's
/// needs-you colour as a disc filling it, the count centred in its accent
/// ink, in the app's own font.
Future<Uint8List> badgePixels(String label, int size) async {
  final s = size.toDouble();
  final shown = badgeText(label);
  final recorder = ui.PictureRecorder();
  final canvas = ui.Canvas(recorder)
    ..drawCircle(
      ui.Offset(s / 2, s / 2),
      s / 2,
      ui.Paint()..color = Tokens.light.needs,
    );
  final scale = switch (shown.length) {
    1 => 0.72,
    2 => 0.58,
    _ => 0.42,
  };
  final paragraph =
      (ui.ParagraphBuilder(
              ui.ParagraphStyle(
                textAlign: ui.TextAlign.center,
                fontFamily: NushiTheme.uiFont,
                fontSize: s * scale,
                fontWeight: ui.FontWeight.w700,
                height: 1,
              ),
            )
            ..pushStyle(ui.TextStyle(color: Tokens.light.onAccent))
            ..addText(shown))
          .build()
        ..layout(ui.ParagraphConstraints(width: s));
  canvas.drawParagraph(paragraph, ui.Offset(0, (s - paragraph.height) / 2));
  final picture = recorder.endRecording();
  final image = await picture.toImage(size, size);
  picture.dispose();
  try {
    final bytes = await image.toByteData(
      format: ui.ImageByteFormat.rawStraightRgba,
    );
    return bytes!.buffer.asUint8List();
  } finally {
    image.dispose();
  }
}
