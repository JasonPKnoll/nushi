import 'dart:io';

import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/login_item_sync.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/native/conventions.dart';
import 'package:nushi/native/native.dart';
import 'package:nushi/settings/settings.dart' show startAtLogin;
import 'package:nushi/settings/settings_rows.dart';
import 'package:nushi/theme/theme.dart';

/// What starts the daemon at login (ADR 0036, 0104, 0180): on the Mac,
/// the app's launch agent (`login_item_macos.dart`); on Linux, an XDG
/// autostart entry (`login_item_linux.dart`); on Windows, a value of the
/// user's Run key (`login_item_windows.dart`). Each call answers its state
/// after it.
abstract interface class LoginItem {
  /// Its state.
  Future<LoginItemState?> status();

  /// Turns it [on] or off.
  Future<LoginItemState?> set({required bool on});

  /// Opens the system's settings where the user allows it.
  Future<LoginItemState?> openSettings();
}

/// Whether the daemon starts at login: [needsApproval] is on, until the
/// user allows it in the system's settings.
enum LoginItemState { on, needsApproval, off }

/// A setting the system can't apply. The switch shows the reason and
/// goes back to what the system has, as does the setting in the file.
final class LoginItemRefused implements Exception {
  const new(this.reason);

  final String reason;

  @override
  String toString() => reason;
}

/// Whether Settings › General offers Start at login: it starts the
/// packaged daemon on the usual data folder, so an app run from a build
/// or on a folder of its own (`NUSHI_DATA`) has none.
bool get startAtLoginOffered =>
    native.install.daemon != null && Platform.environment['NUSHI_DATA'] == null;

/// Whether Start at login is offered and off, as the system says now:
/// what the assistant's Settings and its Turn on sheet warn of (its runs
/// happen only while Nushi runs). No answer (macOS 12, tests) is not off.
Future<bool> startAtLoginOff() async =>
    startAtLoginOffered &&
    await native.loginItem.status() == LoginItemState.off;

/// "Start at login" in Settings › General: the setting
/// `startup.startAtLogin` ([startAtLogin]), which [loginItemSync] gives
/// the [LoginItem] that starts the packaged daemon at login (ADR 0036,
/// 0104), its rows given to [group] (General's Startup and updates, so it
/// isn't a group of one row). The switch shows the setting, the line
/// under it the system's state; the rows show only once the [LoginItem]
/// answers, and showing looks at it again, so a change made in the
/// system's settings comes back.
class StartAtLogin extends StatefulWidget {
  const new({super.key, this.group = _alone});

  final Widget Function(List<Widget> rows) group;

  static Widget _alone(List<Widget> rows) =>
      rows.isEmpty ? const SizedBox.shrink() : SettingsGroup(children: rows);

  @override
  State<StartAtLogin> createState() => _StartAtLoginState();
}

class _StartAtLoginState extends State<StartAtLogin> {
  @override
  void initState() {
    super.initState();
    // No answer (macOS 12, tests): no row.
    loginItemSync.look().ignore();
  }

  @override
  Widget build(BuildContext context) => ListenableBuilder(
    listenable: Listenable.merge([loginItemSync.status, startAtLogin]),
    builder: (context, _) => _rows(context),
  );

  Widget _rows(BuildContext context) {
    final status = loginItemSync.status.value;
    if (status == null) return widget.group(const []);
    final t = NushiTheme.of(context).t;
    final waiting =
        startAtLogin.value && status == LoginItemState.needsApproval;
    final where = conventions.loginItems;
    return widget.group([
      SettingsRow(
        'Start at login',
        setting: 'startup.startAtLogin',
        description: waiting
            ? 'Allow Nushi in $where to start it.'
            : 'The daemon starts when you log in, without the app.',
        descriptionColor: waiting ? t.needs : null,
        control: SettingsSwitch(
          value: startAtLogin.value,
          run: loginItemSync.set,
        ),
      ),
      if (waiting)
        SettingsRow(
          where,
          control: Button(
            label: 'Open $where…',
            onPressed: loginItemSync.openSettings,
          ),
        ),
    ]);
  }
}
