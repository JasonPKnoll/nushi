import 'dart:io';
import 'dart:typed_data';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/login_item.dart';
import 'package:nushi/daemon/login_item_sync.dart';
import 'package:nushi/daemon/login_item_windows.dart';
import 'package:nushi/daemon/registry_windows.dart';
import 'package:nushi/native/native.dart';
import 'package:nushi/settings/settings.dart' show startAtLogin;

// Start at login on Windows (ADR 0180): a value of the user's Run key,
// against a registry of the test's own (a map), on any machine.

/// A registry in memory: every value by its key and name, and whether
/// each call [fails] (access denied).
class _Registry implements Registry {
  final values = <(String, String), RegistryValue>{};
  bool fails = false;

  @override
  RegistryValue? read(String key, String name) {
    if (fails) throw const RegistryException('RegGetValueW', 5);
    return values[(key, name)];
  }

  @override
  void writeString(String key, String name, String text) {
    if (fails) throw const RegistryException('RegSetKeyValueW', 5);
    values[(key, name)] = (type: 1, data: _utf16(text));
  }

  @override
  void delete(String key, String name) {
    if (fails) throw const RegistryException('RegDeleteKeyValueW', 5);
    values.remove((key, name));
  }

  /// The Run key's entry as a string, null when there's none.
  String? get entry => switch (values[(runKey, entryName)]) {
    null => null,
    final v => String.fromCharCodes(
      v.data.buffer.asUint16List(
        v.data.offsetInBytes,
        v.data.lengthInBytes ~/ 2 - 1,
      ),
    ),
  };
}

/// [text] as a REG_SZ holds it: UTF-16LE, NUL-ended.
Uint8List _utf16(String text) =>
    Uint16List.fromList([...text.codeUnits, 0]).buffer.asUint8List();

const _app = r'D:\Tools\Nushi app\nushi.exe';

void main() {
  late _Registry registry;
  late int opened;
  late WindowsLoginItem item;

  setUp(() {
    registry = _Registry();
    opened = 0;
    item = WindowsLoginItem(
      app: _app,
      registry: registry,
      openStartupApps: () async => opened++,
    );
  });

  test("on writes the Run key's entry, the app quoted with -login; off "
      'deletes it', () async {
    expect(await item.status(), LoginItemState.off);
    expect(await item.set(on: true), LoginItemState.on);
    expect(registry.entry, r'"D:\Tools\Nushi app\nushi.exe" -login');
    expect(registry.values.keys, [
      (r'Software\Microsoft\Windows\CurrentVersion\Run', 'Nushi daemon'),
    ]);
    expect(await item.status(), LoginItemState.on);
    expect(await item.set(on: false), LoginItemState.off);
    expect(registry.values, isEmpty);
    expect(await item.set(on: false), LoginItemState.off);
  });

  test("an entry of that name that isn't Nushi's is off, and neither on "
      'nor off touches it', () async {
    for (final other in [
      r'"C:\Apps\Sample\sample.exe" -login',
      r'"D:\Tools\Nushi app\nushi.exe"',
      r'"D:\Tools\Nushi app\nushi.exe" -login -x',
      r'"D:\Tools\Nushi app\nushi.exe" -LOGIN',
      r'D:\Tools\nushi.exe.bak -login',
      '',
    ]) {
      registry.writeString(runKey, entryName, other);
      expect(await item.status(), LoginItemState.off, reason: other);
      expect(await item.set(on: true), LoginItemState.off, reason: other);
      expect(await item.set(on: false), LoginItemState.off, reason: other);
      expect(registry.entry, other);
    }
    final binary = (type: 3, data: Uint8List.fromList([1, 2, 3]));
    registry.values[(runKey, entryName)] = binary;
    expect(await item.set(on: true), LoginItemState.off);
    expect(await item.set(on: false), LoginItemState.off);
    expect(registry.values[(runKey, entryName)], same(binary));
  });

  test("Nushi's entry for another copy that's gone is off, and on writes "
      "this one's; one that differs only in case is on", () async {
    for (final copy in [
      r'"C:\Old place\nushi.exe" -login',
      r'C:\Old\NUSHI.EXE -login',
    ]) {
      registry.writeString(runKey, entryName, copy);
      expect(await item.status(), LoginItemState.off, reason: copy);
      expect(await item.set(on: true), LoginItemState.on, reason: copy);
      expect(registry.entry, r'"D:\Tools\Nushi app\nushi.exe" -login');
    }
    registry.writeString(
      runKey,
      entryName,
      r'"d:\tools\nushi app\NUSHI.exe" -login',
    );
    expect(await item.status(), LoginItemState.on);
    registry.writeString(runKey, entryName, r'"C:\Old place\nushi.exe" -login');
    expect(await item.set(on: false), LoginItemState.off);
    expect(registry.entry, isNull, reason: "it's Nushi's, so it goes");
  });

  test("Nushi's entry for another copy that's there is on, as Windows "
      "starts it; on writes this one's, off deletes it", () async {
    final dir = Directory.systemTemp.createTempSync('login_item_');
    addTearDown(() => dir.deleteSync(recursive: true));
    final other = File('${dir.path}${Platform.pathSeparator}nushi.exe')
      ..writeAsStringSync('');
    registry.writeString(runKey, entryName, runValue(other.path));
    expect(await item.status(), LoginItemState.on);
    registry.values[(approvedKey, entryName)] = (
      type: 3,
      data: Uint8List.fromList([3]),
    );
    expect(await item.status(), LoginItemState.needsApproval);
    registry.values.remove((approvedKey, entryName));
    expect(await item.set(on: false), LoginItemState.off);
    expect(registry.entry, isNull);
    registry.writeString(runKey, entryName, runValue(other.path));
    expect(await item.set(on: true), LoginItemState.on);
    expect(registry.entry, r'"D:\Tools\Nushi app\nushi.exe" -login');
  });

  test('turned off in Startup apps it needs approval, which Nushi never '
      'gives; Open Startup apps opens it and looks again', () async {
    await item.set(on: true);
    const approved = (approvedKey, entryName);
    registry.values[approved] = (
      type: 3,
      data: Uint8List.fromList([3, 0, 0, 0, 1, 2, 3, 4, 5, 6, 7, 8]),
    );
    expect(await item.status(), LoginItemState.needsApproval);
    expect(await item.set(on: true), LoginItemState.needsApproval);
    expect(registry.values[approved]!.data.first, 3);
    registry.values[approved] = (type: 3, data: Uint8List.fromList([2, 0]));
    expect(await item.openSettings(), LoginItemState.on);
    expect(opened, 1);
    registry.values[approved] = (type: 3, data: Uint8List.fromList([3]));
    expect(
      await item.set(on: false),
      LoginItemState.off,
      reason: 'turned off in both, so off',
    );
    expect(registry.values.keys, [approved]);
  });

  test('the setting on writes the entry; turned off in Startup apps since, '
      'the setting stays on and its row asks; deleted by hand, it goes '
      'off', () async {
    native.loginItem = item;
    addTearDown(loginItemSync.stop);
    startAtLogin.value = true;
    loginItemSync.start();
    await loginItemSync.look();
    expect(registry.entry, r'"D:\Tools\Nushi app\nushi.exe" -login');
    registry.values[(approvedKey, entryName)] = (
      type: 3,
      data: Uint8List.fromList([3]),
    );
    await loginItemSync.look();
    expect(startAtLogin.value, isTrue);
    expect(loginItemSync.status.value, LoginItemState.needsApproval);
    registry.delete(runKey, entryName);
    await loginItemSync.look();
    expect(startAtLogin.value, isFalse);
    expect(registry.entry, isNull);
  });

  test("the setting on keeps on for another copy's entry that's there, "
      'and leaves it as it is', () async {
    final dir = Directory.systemTemp.createTempSync('login_item_');
    addTearDown(() => dir.deleteSync(recursive: true));
    final other = File('${dir.path}${Platform.pathSeparator}nushi.exe')
      ..writeAsStringSync('');
    native.loginItem = item;
    addTearDown(loginItemSync.stop);
    startAtLogin.value = true;
    loginItemSync.start();
    await loginItemSync.look();
    registry.writeString(runKey, entryName, runValue(other.path));
    await loginItemSync.look();
    expect(startAtLogin.value, isTrue);
    expect(loginItemSync.status.value, LoginItemState.on);
    expect(registry.entry, runValue(other.path));
  });

  test("a registry that can't be read gives no answer; one that can't be "
      'written fails the switch', () async {
    registry.fails = true;
    expect(await item.status(), isNull);
    await expectLater(item.set(on: true), throwsA(isA<RegistryException>()));
  });

  test('isNushis reads the program quoted or bare, -login alone', () {
    expect(isNushis(r'"C:\A b\nushi.exe" -login'), isTrue);
    expect(isNushis(r'C:\A\nushi.exe -login'), isTrue);
    expect(isNushis(r'  "C:\A b\Nushi.EXE"   -login  '), isTrue);
    expect(isNushis(r'C:\A b\nushi.exe -login'), isFalse);
    expect(isNushis(r'"C:\A\nushi.exe" -Login'), isFalse);
    expect(nushiProgram(r'"C:\A b\Nushi.EXE" -login'), r'C:\A b\Nushi.EXE');
    expect(nushiProgram(r'C:\A\nushi.exe -login'), r'C:\A\nushi.exe');
    expect(isNushis(r'"C:\A\nushid.exe" -login'), isFalse);
    expect(isNushis(r'"C:\A\nushi.exe"-login'), isFalse);
  });
}
