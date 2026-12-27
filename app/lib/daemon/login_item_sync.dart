import 'dart:async';

import 'package:flutter/foundation.dart';
import 'package:flutter/services.dart' show MissingPluginException;
import 'package:nushi/daemon/login_item.dart';
import 'package:nushi/native/native.dart';
import 'package:nushi/run_state.dart';
import 'package:nushi/settings/settings.dart' show loginItemSeen, startAtLogin;

/// Start at login as a setting of the settings file (ADR 0166's amendment
/// of 2026-12-16): [startAtLogin], `startup.startAtLogin` in the file,
/// is the setting, and the system's login item (ADR 0036, 0104) what
/// applies it, which the system keeps. The app gives the system the
/// setting as it changes (a row, a hand edit of the file) and at launch;
/// a change made in the system's own settings since the app last looked
/// ([loginItemSeen]) goes into the setting instead, when the app starts
/// or Settings › General shows. The first look, before any was kept,
/// takes on from either side: a login item turned on before the file
/// had it is moved in, and a file that says on turns it on.
final class LoginItemSync {
  /// The system's login item as it last answered; null until it has (no
  /// answer: macOS 12, tests), when Start at login has no row.
  final ValueNotifier<LoginItemState?> status = runValue(null);

  bool _started = false;
  bool _taking = false;
  // The last step asked of the system, which the next waits for; null
  // for none yet.
  final ValueNotifier<Future<void>?> _last = runValue(null);

  /// Follows the setting, and looks at the system once: the app's, on a
  /// machine that offers Start at login.
  void start() {
    if (_started) return;
    _started = true;
    startAtLogin.addListener(_changed);
    unawaited(look());
  }

  /// Stops following the setting: a test's end.
  @visibleForTesting
  void stop() {
    if (!_started) return;
    _started = false;
    startAtLogin.removeListener(_changed);
  }

  /// Reads the system's login item, and makes it and the setting agree.
  Future<void> look() => _next(_look);

  /// Sets Start at login to [on], as Settings › General's switch does, and
  /// ends once the system has it.
  Future<void> set({required bool on}) {
    _take(on);
    return _next(() => _give(fromSwitch: true));
  }

  /// Updates the setting without the listener giving it back to the system.
  void _take(bool on) {
    _taking = true;
    try {
      startAtLogin.value = on;
    } finally {
      _taking = false;
    }
  }

  /// Opens the system's settings where the user allows it, and takes
  /// what it says after.
  Future<void> openSettings() => _next(() async {
    _took(await native.loginItem.openSettings());
  });

  void _changed() {
    if (!_taking) unawaited(_next(_give));
  }

  /// Runs [step] after the steps asked before it: one call to the system
  /// at a time.
  Future<void> _next(Future<void> Function() step) {
    final done = _last.value?.then((_) => step()) ?? step();
    _last.value = done.then((_) {}, onError: (_) {});
    return done;
  }

  Future<void> _look() async {
    LoginItemState? s;
    try {
      s = await native.loginItem.status();
    } on MissingPluginException {
      s = null; // no channel (a build without it): no answer
    }
    status.value = s; // no answer: no row
    if (s == null) return;
    final on = s != LoginItemState.off;
    final seen = loginItemSeen.value;
    if (seen == null && on && !startAtLogin.value ||
        seen != null && on != seen) {
      // Turned on before the file had it, or changed in the system's
      // settings since: the setting takes it.
      loginItemSeen.value = on;
      _take(on);
      return;
    }
    loginItemSeen.value = on;
    if (startAtLogin.value != on) await _give();
  }

  /// Gives the system the setting, when it says otherwise.
  Future<void> _give({bool fromSwitch = false}) async {
    final want = startAtLogin.value;
    if (status.value case final s? when (s != LoginItemState.off) == want) {
      loginItemSeen.value = want;
      return;
    }
    try {
      final answer = await native.loginItem.set(on: want);
      _took(answer);
      if (answer != null && (answer != LoginItemState.off) != want) {
        throw const LoginItemRefused('Couldn’t change Start at login.');
      }
    } on Object catch (error) {
      // Undo a failed switch or an impossible setting, unless another
      // edit came in during the call. A transient error at launch leaves
      // the file alone so a later look can try again.
      final s = status.value;
      if ((fromSwitch || error is LoginItemRefused) &&
          startAtLogin.value == want &&
          s != null) {
        _take(s != LoginItemState.off);
      }
      rethrow;
    }
  }

  void _took(LoginItemState? s) {
    if (s == null) return;
    status.value = s;
    loginItemSeen.value = s != LoginItemState.off;
  }
}

/// The app's one [LoginItemSync]: started by `main` where Start at login
/// is offered ([startAtLoginOffered]); Settings › General's row uses it
/// either way.
final loginItemSync = LoginItemSync();
