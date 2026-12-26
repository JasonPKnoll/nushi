import 'package:flutter/services.dart';

import 'package:nushi/alerts/alerts.dart';
import 'package:nushi/alerts/toast_xml.dart';
import 'package:nushi/native/shell_windows.dart';

/// The runner's side of notifications (`windows/runner/alerts.cpp`).
const _channel = MethodChannel('nushi/alerts');

/// Windows's notifications: toasts the runner shows under Nushi's own
/// AppUserModelID (ADR 0178), each written here as the XML Windows reads
/// (`toast_xml.dart`). A toast is named by a tag (its id's) in a group
/// (its chat's), the pair Windows replaces one by, so one posted with the
/// same id takes the place of the one before, and a chat's are taken back
/// together. Windows asks no permission: the user turns an app's toasts
/// off in its settings, which Settings › General then says.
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

  @override
  Future<void> badge(String label) async {}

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

  @override
  void onOpen(void Function(String chat)? open) {}
}
