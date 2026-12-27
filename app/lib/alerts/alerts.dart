import 'dart:async';

import 'package:nushi/alerts/pairing_alerts.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/native/native.dart';
import 'package:nushi/settings/settings.dart';

/// What posts notifications and badges the app's icon (ADR 0097): on the
/// Mac, its Notification Center and Dock (`alerts_macos.dart`); on Linux,
/// the desktop's notification service and launcher (`alerts_linux.dart`,
/// ADR 0104); on Windows, toasts the runner shows and the taskbar
/// button's overlay (`alerts_windows.dart`, ADR 0178).
abstract interface class AlertCenter {
  /// Posts a notification named [id] (one posted with the same id takes
  /// the place of the one before) for chat [chat], with [title] over
  /// [body], and the notification sound when [sound].
  Future<void> post({
    required String id,
    required String chat,
    required String title,
    required String body,
    required bool sound,
  });

  /// The ids still shown from this or an earlier run, where the system
  /// can list them.
  Future<List<String>> delivered();

  /// Takes back the notifications named [ids].
  Future<void> withdraw(List<String> ids);

  /// Takes back every notification for chat [chat].
  Future<void> clear(String chat);

  /// Puts [label] on the app's icon ('' for none).
  Future<void> badge(String label);

  /// Whether the system lets the app notify.
  Future<NotifyPermission?> allowed();

  /// Opens the system's settings for the app's notifications.
  Future<void> openSettings();

  /// Has [open] called with a chat's id when one of its notifications is
  /// clicked; null stops.
  void onOpen(void Function(String chat)? open);
}

/// Whether the system lets the app notify: [notAsked] until it asks, on
/// the first notification.
enum NotifyPermission { allowed, denied, notAsked }

/// What a Mac notification says happened, in the phone's pushes' words.
enum AlertKind {
  permission(' needs you'),
  question(' has a question'),
  finished(' finished'),
  failed("'s turn failed"),

  /// A workflow's end, as the daemon saw it come (ADR 0141).
  workflowFinished("'s workflow finished"),
  workflowFailed("'s workflow failed"),
  workflowStopped("'s workflow stopped"),
  workflowEnded("'s workflow ended");

  new(this.words);

  final String words;

  /// The kind of a workflow's end in [state] ("done", "failed"…).
  static AlertKind ofWorkflow(String state) => switch (state) {
    'done' => workflowFinished,
    'failed' => workflowFailed,
    'stopped' => workflowStopped,
    _ => workflowEnded,
  };

  /// The notification this kind takes the place of: a turn's or a
  /// workflow's end, done or not, replaces the last one, so a Try again
  /// that worked leaves no stale failure beside it, and the turn of
  /// Claude's own after a finished workflow replaces that one; a prompt or
  /// question has its own.
  String get slot => switch (this) {
    permission || question => name,
    _ => 'ended',
  };

  /// Whether the user wants this kind (Settings › General): a workflow's
  /// end as a turn's, finished or not.
  bool get on => switch (this) {
    permission || question => alertNeedsYou.value,
    finished || workflowFinished => alertFinished.value,
    failed ||
    workflowFailed ||
    workflowStopped ||
    workflowEnded => alertFailed.value,
  };
}

/// The notifications and the app icon's badge ([AlertCenter], the Mac's
/// Notification Center and Dock), from the chats' events as the
/// daemon's pushes to the phone are (`features/remote`'s notifier): a
/// permission prompt or a question when it comes, and a turn's end
/// [finishedWait] later as the daemon judged it (ChatStatus.ended):
/// "finished", "failed" with what ended it, nothing for a stopped one or
/// a quiet scheduled run, and none if the agent went straight on; and a
/// workflow's end, done, failed or stopped, on the one event the daemon
/// marks (ADR 0141). A notification is posted unless Nushi is the app in
/// front *and* shows that chat: in the background every chat's; in front,
/// the other chats'. A click opens its chat, and a "needs you" goes once
/// its chat no longer does. Nothing leaves the Mac: macOS shows them. The
/// badge is the number of chats that need you. macOS asks for permission
/// on the first notification, not at launch.
class ChatAlerts {
  new(this.daemon) {
    daemon
      ..onEvent = follow
      ..addListener(_changed);
    center.onOpen(_open);
    dockBadge.addListener(_badge);
    _changed();
  }

  final Daemon daemon;

  /// What posts them: the platform's ([Native.alerts]).
  final AlertCenter center = native.alerts;

  /// The phone's pushes wait the same: a turn the agent goes straight on
  /// from isn't over.
  static const finishedWait = Duration(seconds: 2);

  bool _focused = true;

  /// Whether Nushi is the app in front (its window key).
  bool get focused => _focused;
  set focused(bool v) {
    _focused = v;
    _clearShown();
  }

  final _asked = <String, Set<String>>{}; // prompts already notified
  final _finishing = <String, Timer>{};
  final _posted = <String>{}; // chats with notifications posted
  // Chats with a "needs you" posted: whether the chat has been seen
  // waiting since, after which its end takes the notification back.
  final _needs = <String, bool>{};
  String? _badgeShown;
  bool _askedHistory = false;
  bool _disposed = false;

  /// The chat a click asked for before the daemon listed its chats (a
  /// notification left from before launched Nushi): it opens once listed.
  String? _opening;

  void dispose() {
    _disposed = true;
    daemon
      ..onEvent = null
      ..removeListener(_changed);
    dockBadge.removeListener(_badge);
    center.onOpen(null);
    for (final t in _finishing.values) {
      t.cancel();
    }
  }

  /// Sees an event before the daemon applies it.
  void follow(EventsResponse e) {
    final id = e.chatId;
    if (id.isEmpty || daemon.sideOf(id) != null) return;
    if (e.removed) {
      _asked.remove(id);
      _finishing.remove(id)?.cancel();
      return;
    }
    if (e.hasStatus()) {
      final s = e.status;
      if (s.started != 0) {
        _finishing.remove(id)?.cancel(); // the agent went on
      } else {
        if (s.ended != TurnEnd.TURN_END_UNSPECIFIED) {
          _asked.remove(id);
          _finishing.remove(id)?.cancel();
        }
        // A stopped turn, a status that isn't an end, or a quiet
        // scheduled run (ADR 0168), which found nothing to say: nothing.
        if (!s.quiet && s.ended == TurnEnd.TURN_END_DONE) {
          _finish(id, AlertKind.finished);
        } else if (!s.quiet && s.ended == TurnEnd.TURN_END_FAILED) {
          _finish(id, AlertKind.failed, s.failure);
        }
      }
      scheduleMicrotask(_badge); // once the daemon applied it
    } else if (e.hasItem() &&
        e.item.workflowEnded &&
        e.item.item.hasWorkflow()) {
      // Marked only on the one event that brings its end (API 134), never
      // on a replay: once, at once (no turn to go straight on from).
      final w = e.item.item.workflow;
      _post(
        id,
        AlertKind.ofWorkflow(w.state),
        w.name.isEmpty ? '' : 'Workflow: ${w.name}',
      );
    } else if (e.hasItem()) {
      final it = e.item.item;
      final prompt =
          it.kind == ItemKind.ITEM_KIND_PERMISSION ||
          it.kind == ItemKind.ITEM_KIND_QUESTION;
      if (prompt && it.status == 'pending' && (_asked[id] ??= {}).add(it.id)) {
        _post(
          id,
          it.kind == ItemKind.ITEM_KIND_PERMISSION
              ? AlertKind.permission
              : AlertKind.question,
        );
      }
    }
  }

  /// Posts a turn's end [finishedWait] from now, unless the agent goes on
  /// first; [detail] is what ended a failed one.
  void _finish(String id, AlertKind kind, [String detail = '']) {
    _finishing[id]?.cancel();
    _finishing[id] = Timer(finishedWait, () {
      _finishing.remove(id);
      _post(id, kind, detail);
    });
  }

  /// Posts [kind] for chat [id], the chat's title under it (none for the
  /// assistant's), then [detail] when there is one.
  void _post(String id, AlertKind kind, [String detail = '']) {
    final chat = daemon.chatOf(id);
    if (chat == null || chat.archived) return;
    if (!kind.on) {
      // A turn's end the user doesn't want still takes the place of the
      // one before: a Try again that worked leaves no failure behind.
      if (kind.slot == 'ended' && _posted.contains(id)) {
        center.withdraw(['$id/ended']).ignore();
      }
      return;
    }
    if (_focused && daemon.macView.showing == id) return;
    _posted.add(id);
    if (kind == AlertKind.permission || kind == AlertKind.question) {
      _needs[id] = chat.waiting;
    }
    // The assistant's one chat has no title of its own (its auto-title is
    // the first prompt it was ever sent): only the detail, as the
    // phone's push, which has no body.
    final about = chat.id == daemon.assistantChat?.id ? '' : chat.shownTitle;
    center
        .post(
          id: '$id/${kind.slot}',
          chat: id,
          title: '${_named(chat)}${kind.words}',
          body: [about, detail].where((s) => s.isNotEmpty).join('\n'),
          sound: alertSound.value,
        )
        .ignore();
  }

  /// Who a notification says acted in [chat]: "Assistant" in the
  /// assistant's chat (ADR 0168), as the phone's pushes say, else its
  /// agent.
  String _named(ChatState chat) =>
      chat.id == daemon.assistantChat?.id ? 'Assistant' : chat.agentName;

  /// The daemon changed (a chat picked, listed, gone): the badge, and the
  /// shown chat's notifications cleared, and a gone chat's.
  void _changed() {
    if (!_askedHistory && daemon.chatsListed) {
      _askedHistory = true;
      _restore().ignore();
    }
    if (_opening case final id? when daemon.chatsListed) {
      _opening = null;
      if (daemon.chatOf(id) != null) daemon.select(id);
    }
    _badge();
    _clearShown();
    _clearGone();
  }

  /// The system can keep notifications after Nushi quits. Once the first
  /// list says which chats exist and which still need you, track those
  /// notifications as if this run posted them. Leave pairing alerts alone.
  Future<void> _restore() async {
    final ids = await center.delivered();
    if (_disposed || ids.isEmpty) return;
    for (final id in ids) {
      switch (id.split('/')) {
        case [final chat, 'ended']:
          _posted.add(chat);
        case [final chat, 'permission' || 'question']:
          _posted.add(chat);
          // A fresh prompt can still be waiting for its first status.
          if (daemon.chatOf(chat) != null) _needs[chat] ??= true;
      }
    }
    _changed();
  }

  /// Takes a gone chat's notifications off the Notification Center (a
  /// click on one would open nothing): deleted here, or while the app was
  /// away, which the list after it says without an event.
  void _clearGone() {
    if (!daemon.chatsListed) return;
    for (final id in [..._posted]) {
      if (daemon.chatOf(id) != null) continue;
      _posted.remove(id);
      center.clear(id).ignore();
    }
  }

  /// Takes the notifications of the chat Nushi shows in front off the
  /// Notification Center: you're looking at it.
  void _clearShown() {
    final id = daemon.macView.showing;
    if (!_focused || !_posted.remove(id)) return;
    center.clear(id).ignore();
  }

  /// The Dock badge: the chats that need you, or none. A chat that no
  /// longer does (answered, cancelled, or its agent stopped: a daemon's
  /// restart) has its "needs you" notifications taken back.
  void _badge() {
    final n = daemon.everyChat
        .where((c) => c.phase == ChatPhase.waiting)
        .length;
    for (final MapEntry(key: id, value: seen) in _needs.entries.toList()) {
      final waiting = daemon.chatOf(id)?.waiting ?? false;
      if (waiting) {
        _needs[id] = true;
      } else if (seen || daemon.chatOf(id) == null) {
        _needs.remove(id);
        center.withdraw([
          '$id/${AlertKind.permission.name}',
          '$id/${AlertKind.question.name}',
        ]).ignore();
      }
    }
    final label = dockBadge.value && n > 0 ? '$n' : '';
    if (label == _badgeShown) return;
    _badgeShown = label;
    unawaited(
      center
          .badge(label)
          .then((_) {}, onError: (Object _) => _badgeShown = null),
    );
  }

  /// A notification clicked: its chat opens, or once the daemon has listed
  /// the chats, when it hasn't yet.
  void _open(String id) {
    if (id == remoteAlertTarget) {
      daemon.openSettings(section: SettingsSection.remote);
      return;
    }
    if (daemon.chatOf(id) != null) {
      daemon.select(id); // the assistant's opens its place
    } else if (!daemon.chatsListed) {
      _opening = id;
    }
  }
}

/// Whether the system lets Nushi notify ([AlertCenter.allowed]), or null
/// when it doesn't answer.
Future<NotifyPermission?> alertsAllowed() async {
  try {
    return await native.alerts.allowed();
  } on Object {
    return null;
  }
}
