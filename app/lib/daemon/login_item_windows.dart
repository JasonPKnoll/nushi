import 'dart:io';
import 'dart:typed_data';

import 'package:nushi/daemon/login_item.dart';
import 'package:nushi/daemon/registry_windows.dart';
import 'package:nushi/native/shell_windows.dart';

/// What starts the daemon at login on Windows (ADR 0180): the value
/// [entryName] of the user's Run key ([runKey]), which Windows runs as
/// you log in: [runValue], the app's own `nushi.exe` with `-login`, which
/// starts the `nushid.exe` beside it and shows no window
/// (`windows/runner/login_start.cpp`). It's there while on, and deleted to
/// turn it off. Only Nushi's value ([nushiProgram]) is written over or
/// deleted: another of that name is left alone and is off. Nushi's naming
/// another copy's `nushi.exe` is on while that file is there, as Windows
/// still starts it (turning it on writes this one's), and off once it's
/// gone. Startup apps (Settings, Task Manager) turns an entry off without
/// deleting it, in [approvedKey], which Nushi never writes: while it says
/// off, Nushi's entry needs approval, as the Mac's Login Items do.
class WindowsLoginItem implements LoginItem {
  /// A test passes the [app] the entry starts (else the app's own
  /// program), the [registry] (else the user's), and what opens Startup
  /// apps in [openStartupApps].
  new({
    String? app,
    this.registry = const WindowsRegistry(),
    this.openStartupApps = _openStartupApps,
  }) : app = app ?? Platform.resolvedExecutable;

  /// The `nushi.exe` the entry starts.
  final String app;

  /// Where the entry is.
  final Registry registry;

  /// Opens Startup apps in Windows's Settings.
  final Future<void> Function() openStartupApps;

  @override
  Future<LoginItemState?> status() async => _answer();

  @override
  Future<LoginItemState?> set({required bool on}) async {
    final command = _command();
    final ours = command == null || nushiProgram(command, app: app) != null;
    if (on) {
      if (!ours) {
        throw const LoginItemRefused(
          'Another startup command already uses the name “Nushi daemon”.',
        );
      }
      final value = runValue(app);
      if (value.length > _runLimit) {
        throw const LoginItemRefused(
          'The path to Nushi is too long for Windows to start it at login. '
          'Move Nushi to a shorter path.',
        );
      }
      registry.writeString(runKey, entryName, value);
    } else if (command != null && ours) {
      registry.delete(runKey, entryName);
    }
    return _state();
  }

  /// Opens Startup apps, where an entry turned off there is turned on.
  @override
  Future<LoginItemState?> openSettings() async {
    await openStartupApps();
    return _answer();
  }

  /// The state, none when the registry can't be read.
  LoginItemState? _answer() {
    try {
      return _state();
    } on RegistryException {
      return null;
    }
  }

  LoginItemState _state() {
    final command = _command();
    if (command == null || command.length > _runLimit) {
      return LoginItemState.off;
    }
    final program = nushiProgram(command, app: app);
    // Windows's paths are the same in any case. Another copy's program
    // still there is what Windows starts at login.
    final starts =
        program != null &&
        (program.toLowerCase() == app.toLowerCase() ||
            File(program).isAbsolute && File(program).existsSync());
    if (!starts) return LoginItemState.off;
    final approved = registry.read(approvedKey, entryName);
    final turnedOff =
        approved != null &&
        approved.type == _regBinary &&
        approved.data.isNotEmpty &&
        approved.data.first.isOdd;
    return turnedOff ? LoginItemState.needsApproval : LoginItemState.on;
  }

  /// The entry's command line, null when there's none; "" for a value
  /// that isn't a string, so never Nushi's.
  String? _command() {
    final value = registry.read(runKey, entryName);
    if (value == null) return null;
    if (value.type != _regSz && value.type != _regExpandSz) return '';
    final bytes = ByteData.sublistView(value.data);
    final units = [
      for (var i = 0; i + 1 < bytes.lengthInBytes; i += 2)
        bytes.getUint16(i, Endian.little),
    ];
    final end = units.indexOf(0);
    return String.fromCharCodes(end < 0 ? units : units.sublist(0, end));
  }
}

/// The user's Run key, under HKEY_CURRENT_USER.
const runKey = r'Software\Microsoft\Windows\CurrentVersion\Run';

/// Where Startup apps keeps whether each of the Run key's entries is
/// turned on, by its name: a binary value whose first byte is odd while
/// off (03; 02 on).
const approvedKey =
    r'Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run';

/// The entry's name, as Linux's autostart entry is called.
const entryName = 'Nushi daemon';

/// The Run key takes at most 260 UTF-16 code units for the whole command.
const _runLimit = 260;

/// The command line that starts [app] at login: its path quoted whole,
/// as a program's with a space must be, and `-login`, its one argument.
String runValue(String app) => '"$app" -login';

/// The program of Nushi's Run entry. Recognize this [app] even if the
/// user renamed it, or another copy named `nushi.exe`. Both need exactly
/// the argument `-login`, as the runner reads it.
String? nushiProgram(String command, {required String app}) {
  final match = _nushis.firstMatch(command);
  final program = match?.group(1) ?? match?.group(2);
  if (program == null) return null;
  if (program.toLowerCase() == app.toLowerCase()) return program;
  final name = program.split(RegExp(r'[\\/]')).last.toLowerCase();
  return name == 'nushi.exe' ? program : null;
}

final _nushis = RegExp(r'^\s*(?:"([^"]+)"|([^\s"]+))\s+-login\s*$');

/// Settings' Startup apps, through Explorer, as the app opens mailto:.
Future<void> _openStartupApps() =>
    startOutside(systemProgram('explorer.exe'), ['ms-settings:startupapps']);

/// REG_SZ, REG_EXPAND_SZ and REG_BINARY.
const _regSz = 1;
const _regExpandSz = 2;
const _regBinary = 3;

/// A registry value as it's stored: its `type` (REG_SZ is 1, REG_BINARY
/// 3) and its bytes, `data`.
typedef RegistryValue = ({int type, Uint8List data});

/// The user's registry, as Start at login reads and writes it (ADR 0180):
/// `WindowsRegistry`'s calls in the app, a map in a test. A key is a path
/// under the root, its parts split by `\`; a name is a value's.
abstract interface class Registry {
  /// The value [name] of [key], null when the key or the value isn't
  /// there.
  RegistryValue? read(String key, String name);

  /// Sets [name] of [key] to [text], a REG_SZ, making the key if need be.
  void writeString(String key, String name, String text);

  /// Deletes the value [name] of [key], if it's there.
  void delete(String key, String name);
}
