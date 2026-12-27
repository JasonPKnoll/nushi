import 'package:nushi/composer/pickers.dart';
import 'package:nushi/controls/menu.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';

/// What opens the menus of an agent's [Pickers] from elsewhere: the model's,
/// for a message sent before one is picked, and each, from a phone's + while
/// its pills are folded away.
class ConfigMenus {
  final mode = MenuController();
  final model = MenuController();
  final rest = MenuController();

  /// [options] as the pills have them: the mode, the model and its effort
  /// in one, and the rest behind the ⋯.
  static ({
    ConfigOption? mode,
    ConfigOption? model,
    ConfigOption? effort,
    List<ConfigOption> rest,
  })
  pills(List<ConfigOption> options) {
    ConfigOption? of(String category) =>
        options.where((o) => o.category == category).firstOrNull;
    final (mode, model, effort) = (
      of('mode'),
      of('model'),
      of('thought_level'),
    );
    return (
      mode: mode,
      model: model,
      effort: effort,
      rest: [
        for (final o in options)
          if (o != mode && o != model && o != effort) o,
      ],
    );
  }

  /// A row for each pill of [options], with what the pill says, that opens
  /// its menu.
  List<MenuEntry> rows(BuildContext context, List<ConfigOption> options) {
    final (:mode, :model, :effort, :rest) = pills(options);
    MenuEntry row(MenuController menu, String name, List<ConfigOption> of) =>
        MenuEntry(
          name,
          detail: [
            for (final o in of)
              if (o.unpicked) pickAModel else o.shownName,
          ].join('  '),
          pill: of.any((o) => o.waits) ? waitingPill : '',
          pillTone: NoteTone.accent,
          running: '',
          // Open after + closes. A scrolled menu can settle without
          // scheduling another frame.
          onPick: () {
            WidgetsBinding.instance
              ..addPostFrameCallback((_) {
                if (context.mounted) menu.open();
              })
              ..ensureVisualUpdate();
          },
        );
    return [
      if (mode != null) row(this.mode, mode.name, [mode]),
      if (model ?? effort case final first?)
        row(this.model, first.name, [?model, ?effort]),
      if (rest.isNotEmpty) row(this.rest, 'More options', const []),
    ];
  }
}
