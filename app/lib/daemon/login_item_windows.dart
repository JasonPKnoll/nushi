import 'dart:typed_data';

import 'package:nushi/daemon/login_item.dart';

/// Windows starts no daemon at login yet (ADR 0125; a Run key or a
/// Startup folder shortcut later): no call has an answer, so Settings
/// doesn't show Start at login.
class WindowsLoginItem implements LoginItem {
  const new();

  @override
  Future<LoginItemState?> status() async => null;

  @override
  Future<LoginItemState?> set({required bool on}) async => null;

  @override
  Future<LoginItemState?> openSettings() async => null;
}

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
