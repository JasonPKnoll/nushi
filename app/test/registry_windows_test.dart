import 'dart:ffi';
import 'dart:io';
import 'dart:typed_data';

import 'package:flutter_test/flutter_test.dart';
import 'package:nushi/daemon/registry_windows.dart';

import 'harness.dart';

// The registry's calls (ADR 0180), on Windows only, against an app hive:
// a hive file in a temporary folder loaded as a key of this process's own
// (`RegLoadAppKeyW`), outside the registry every other program sees, so
// no test reads or writes the user's keys.

final DynamicLibrary _advapi32 = DynamicLibrary.open('advapi32.dll');

@Native<
  Int32 Function(Pointer<Uint16>, Pointer<Int64>, Uint32, Uint32, Uint32)
>(symbol: 'RegLoadAppKeyW', isLeaf: true)
external int _loadAppKey(
  Pointer<Uint16> file,
  Pointer<Int64> key,
  int access,
  int options,
  int reserved,
);

@Native<Int32 Function(IntPtr)>(symbol: 'RegCloseKey', isLeaf: true)
external int _closeKey(int key);

@Native<
  Int32 Function(
    IntPtr,
    Pointer<Uint16>,
    Pointer<Uint16>,
    Uint32,
    Pointer<Uint8>,
    Uint32,
  )
>(symbol: 'RegSetKeyValueW', isLeaf: true)
external int _setKeyValue(
  int root,
  Pointer<Uint16> subkey,
  Pointer<Uint16> value,
  int type,
  Pointer<Uint8> data,
  int size,
);

Uint16List _wide(String text) => Uint16List.fromList([...text.codeUnits, 0]);

/// A registry rooted in a new app hive, unloaded when the test ends.
WindowsRegistry _hive() {
  expect(_advapi32.providesSymbol('RegLoadAppKeyW'), isTrue);
  final file = '${tempDir('nushi-hive-').path}\\hive.dat';
  final key = Int64List(1);
  // KEY_ALL_ACCESS, REG_PROCESS_APPKEY: no other process may load it.
  final status = _loadAppKey(_wide(file).address, key.address, 0xf003f, 1, 0);
  expect(status, 0);
  addTearDown(() => _closeKey(key[0]));
  return WindowsRegistry(root: key[0]);
}

/// [text] as a REG_SZ holds it: UTF-16LE, NUL-ended.
Uint8List _stored(String text) => _wide(text).buffer.asUint8List();

const _run = r'Software\Microsoft\Windows\CurrentVersion\Run';

void main() {
  test('a string written makes its key, reads back as stored, and is '
      'replaced by the next', () {
    final registry = _hive();
    expect(registry.read(_run, 'Sample app'), isNull);
    registry.writeString(_run, 'Sample app', r'"C:\Apps\Sample\app.exe" -a');
    var value = registry.read(_run, 'Sample app')!;
    expect(value.type, 1);
    expect(value.data, _stored(r'"C:\Apps\Sample\app.exe" -a'));
    registry.writeString(_run, 'Sample app', 'b');
    value = registry.read(_run, 'Sample app')!;
    expect(value.data, _stored('b'));
    expect(registry.read(_run, 'Other app'), isNull);
    expect(registry.read(r'Software\Nowhere', 'Sample app'), isNull);
  }, skip: !Platform.isWindows);

  test('a value larger than the first buffer is read whole', () {
    final registry = _hive();
    final long = r'C:\Apps\' * 300;
    registry.writeString(_run, 'Long', long);
    expect(registry.read(_run, 'Long')!.data, _stored(long));
  }, skip: !Platform.isWindows);

  test('a binary value reads as its type and bytes', () {
    final registry = _hive();
    final bytes = Uint8List.fromList([3, 0, 0, 0, 9, 8, 7, 6, 5, 4, 3, 2]);
    final status = _setKeyValue(
      registry.root,
      _wide(_run).address,
      _wide('Sample app').address,
      3,
      bytes.address,
      bytes.length,
    );
    expect(status, 0);
    final value = registry.read(_run, 'Sample app')!;
    expect(value.type, 3);
    expect(value.data, bytes);
  }, skip: !Platform.isWindows);

  test('delete takes the value alone, and a value or key that is not '
      'there is nothing to delete', () {
    final registry = _hive()
      ..writeString(_run, 'Sample app', 'a')
      ..writeString(_run, 'Other app', 'b')
      ..delete(_run, 'Sample app');
    expect(registry.read(_run, 'Sample app'), isNull);
    expect(registry.read(_run, 'Other app')!.data, _stored('b'));
    registry
      ..delete(_run, 'Sample app')
      ..delete(r'Software\Nowhere', 'Sample app');
  }, skip: !Platform.isWindows);

  test('a failed call says which, and its code', () {
    expect(
      const RegistryException('RegSetKeyValueW', 5).toString(),
      "Windows's registry refused RegSetKeyValueW (error 5)",
    );
  });
}
