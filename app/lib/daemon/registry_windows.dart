import 'dart:ffi';
import 'dart:typed_data';

import 'package:nushi/daemon/login_item_windows.dart';

/// The registry under a root key, through advapi32's calls that name a
/// subkey and a value in one (ADR 0180): `HKEY_CURRENT_USER` in the app,
/// so only the user's own keys; a test's private hive in its place. A
/// call that fails throws a [RegistryException], but for a value or key
/// that isn't there: none to read, or nothing to delete.
class WindowsRegistry implements Registry {
  /// [root] is the open key every path is under: the user's own unless a
  /// test gives its hive's.
  const new({this.root = currentUser});

  /// The root key's handle.
  final int root;

  /// `HKEY_CURRENT_USER`: `(HKEY)(LONG)0x80000001`, sign-extended to a
  /// pointer's width.
  static const currentUser = -0x7fffffff;

  @override
  RegistryValue? read(String key, String name) {
    _load('RegGetValueW');
    final subkey = _wide(key);
    final value = _wide(name);
    final type = Uint32List(1);
    final size = Uint32List(1);
    var data = Uint8List(256);
    for (;;) {
      size[0] = data.length;
      final status = _getValue(
        root,
        subkey.address,
        value.address,
        _anyType | _noExpand,
        type.address,
        data.address,
        size.address,
      );
      switch (status) {
        case _ok:
          return (type: type[0], data: Uint8List.sublistView(data, 0, size[0]));
        case _notFound:
          return null;
        case _moreData:
          data = Uint8List(size[0]);
        default:
          throw RegistryException('RegGetValueW', status);
      }
    }
  }

  @override
  void writeString(String key, String name, String text) {
    _load('RegSetKeyValueW');
    final data = _wide(text);
    final status = _setKeyValue(
      root,
      _wide(key).address,
      _wide(name).address,
      _regSz,
      data.address,
      data.lengthInBytes,
    );
    if (status != _ok) throw RegistryException('RegSetKeyValueW', status);
  }

  @override
  void delete(String key, String name) {
    _load('RegDeleteKeyValueW');
    final status = _deleteKeyValue(
      root,
      _wide(key).address,
      _wide(name).address,
    );
    if (status != _ok && status != _notFound) {
      throw RegistryException('RegDeleteKeyValueW', status);
    }
  }
}

/// A call to the registry that failed with Windows's [code].
final class RegistryException implements Exception {
  const new(this.call, this.code);

  /// The call that failed.
  final String call;

  /// Its error code (5: access denied).
  final int code;

  @override
  String toString() => "Windows's registry refused $call (error $code)";
}

/// [text] NUL-ended in UTF-16, for a leaf call.
Uint16List _wide(String text) => Uint16List.fromList([...text.codeUnits, 0]);

const _ok = 0;

/// ERROR_FILE_NOT_FOUND: no such key or value.
const _notFound = 2;

/// ERROR_MORE_DATA: the value is larger than the buffer, whose size the
/// call set.
const _moreData = 234;

/// RRF_RT_ANY: a value of any type.
const _anyType = 0xffff;

/// RRF_NOEXPAND: a REG_EXPAND_SZ as stored, its variables unexpanded.
const _noExpand = 0x10000000;

/// REG_SZ.
const _regSz = 1;

/// advapi32, loaded before the first call, so the process's lookup of the
/// calls below finds it.
final DynamicLibrary _advapi32 = DynamicLibrary.open('advapi32.dll');

/// Loads advapi32 for [call], throwing when it lacks it.
void _load(String call) {
  if (!_advapi32.providesSymbol(call)) throw RegistryException(call, _noCall);
}

/// ERROR_PROC_NOT_FOUND, for a call the library lacks.
const _noCall = 127;

@Native<
  Int32 Function(
    IntPtr,
    Pointer<Uint16>,
    Pointer<Uint16>,
    Uint32,
    Pointer<Uint32>,
    Pointer<Uint8>,
    Pointer<Uint32>,
  )
>(symbol: 'RegGetValueW', isLeaf: true)
external int _getValue(
  int root,
  Pointer<Uint16> subkey,
  Pointer<Uint16> value,
  int flags,
  Pointer<Uint32> type,
  Pointer<Uint8> data,
  Pointer<Uint32> size,
);

@Native<
  Int32 Function(
    IntPtr,
    Pointer<Uint16>,
    Pointer<Uint16>,
    Uint32,
    Pointer<Uint16>,
    Uint32,
  )
>(symbol: 'RegSetKeyValueW', isLeaf: true)
external int _setKeyValue(
  int root,
  Pointer<Uint16> subkey,
  Pointer<Uint16> value,
  int type,
  Pointer<Uint16> data,
  int size,
);

@Native<Int32 Function(IntPtr, Pointer<Uint16>, Pointer<Uint16>)>(
  symbol: 'RegDeleteKeyValueW',
  isLeaf: true,
)
external int _deleteKeyValue(
  int root,
  Pointer<Uint16> subkey,
  Pointer<Uint16> value,
);
