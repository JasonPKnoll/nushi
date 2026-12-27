import 'package:flutter/services.dart';

import 'package:nushi/alerts/alerts.dart';
import 'package:nushi/alerts/taskbar_badge.dart';
import 'package:nushi/alerts/toast_xml.dart';
import 'package:nushi/native/shell_windows.dart';

/// The runner's side of notifications (`windows/runner/alerts.cpp`).
const _channel = MethodChannel('nushi/alerts');

/// The badges asked for so far: a badge drawn after a later one was asked
/// for is dropped, so the taskbar ends with the last.
var _badges = 0;

/// Windows's notifications: toasts the runner shows under Nushi's own
/// AppUserModelID (ADR 0178), each written here as the XML Windows reads
/// (`toast_xml.dart`). A toast is named by a tag (its id's) in a group
/// (its chat's), the pair Windows replaces one by, so one posted with the
/// same id takes the place of the one before, and a chat's are taken back
/// together; a click opens its chat (the toast's launch), and the count
/// of chats that need you is the taskbar button's badge. Windows asks no
/// permission: the user turns an app's toasts off in its settings, which
/// Settings › General then says.
class WindowsAlertCenter implements AlertCenter {
  /// Opening Windows's settings through [start] ([startOutside], which a
  /// test fakes).
  const new({this.start = startOutside});

  final Future<void> Function(String program, List<String> args) start;

  @override
  Future<void> post({
    required String id,
    required String chat,
    required String title,
    required String body,
    required bool sound,
  }) => _channel.invokeMethod<void>('post', {
    'tag': toastKey(id),
    'group': toastKey(chat),
    'xml': toastXml(chat: chat, title: title, body: body, sound: sound),
  });

  // A chat id and its slot together fit in a tag, unchanged by toastKey.
  @override
  Future<List<String>> delivered() async =>
      await _channel.invokeListMethod<String>('delivered') ?? const [];

  @override
  Future<void> withdraw(List<String> ids) async {
    if (ids.isEmpty) return;
    await _channel.invokeMethod<void>('withdraw', [
      for (final id in ids) toastKey(id),
    ]);
  }

  @override
  Future<void> clear(String chat) =>
      _channel.invokeMethod<void>('clear', toastKey(chat));

  /// The count drawn here (`taskbar_badge.dart`) at the window's scale,
  /// which the runner sets as the taskbar button's overlay; '' takes it
  /// away.
  @override
  Future<void> badge(String label) async {
    final mine = ++_badges;
    if (label.isEmpty) {
      await _channel.invokeMethod<void>('badge', {'description': ''});
      return;
    }
    final view = ServicesBinding.instance.platformDispatcher.views.firstOrNull;
    final size = badgeSize(view?.devicePixelRatio ?? 1);
    final pixels = await badgePixels(label, size);
    if (mine != _badges) return;
    await _channel.invokeMethod<void>('badge', {
      'description': badgeDescription(label),
      'size': size,
      'pixels': pixels,
    });
  }

  /// The runner answers "allowed", "denied", or nothing when Windows
  /// doesn't say.
  @override
  Future<NotifyPermission?> allowed() async =>
      switch (await _channel.invokeMethod<String>('status')) {
        'allowed' => NotifyPermission.allowed,
        'denied' => NotifyPermission.denied,
        _ => null,
      };

  /// Settings › System › Notifications, which lists Nushi among the apps.
  @override
  Future<void> openSettings() =>
      start(systemProgram('explorer.exe'), ['ms-settings:notifications']);

  /// A click on a toast comes from the runner as "open" with its chat,
  /// once the app says it listens; a click that started Nushi waited for
  /// that. The runner brings the window to the front itself, while
  /// Windows lets the clicked app take it.
  @override
  void onOpen(void Function(String chat)? open) {
    _channel.setMethodCallHandler(
      open == null
          ? null
          : (call) async {
              if (call.method == 'open' && call.arguments is String) {
                open(call.arguments as String);
              }
              return null;
            },
    );
    _channel.invokeMethod<void>('listen', open != null).ignore();
  }
}
