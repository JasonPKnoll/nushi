import 'dart:async';

import 'package:flutter/rendering.dart';
import 'package:flutter/widgets.dart' show WidgetsBinding;

import 'package:nushi/chats/chat.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/motion/bottom_follower.dart';
import 'package:nushi/transcript/scroll_anchor.dart';
import 'package:nushi/transcript/transcript_entries.dart' show entryItems;

// A transcript put back where it was read as the app last quit, or on the
// phone as it was last left (ADR 0154): all it holds of the anchor, so the
// transcript only says when it opens, when it's left, when it has laid
// out, and asks whether it's still being placed.

/// What a transcript has laid out, as an anchor reads it: `column`'s
/// children from `skip` on are `entries`, the column `padTop` below the
/// list's top.
typedef AnchorLayout = ({
  RenderFlex column,
  List<Object> entries,
  double padTop,
  int skip,
});

/// A transcript's anchor: the one kept, from the last launch or on the
/// phone from when the chat was last left, put back once its entry is laid
/// out and unseen until then ([placing]), and where the list is read as it
/// shows ([liveAnchor]) and as it's left ([keptAnchor]).
final class TranscriptAnchor {
  new(
    this.chat,
    this._daemon,
    this._follower, {
    required this.layout,
    required this.changed,
  });

  /// The chat the transcript shows, for its whole life.
  final ChatState chat;
  final Daemon _daemon;
  final BottomFollower _follower;

  /// What the transcript has laid out; null while there's none to read
  /// (not laid out, or being put back in this run by its distance from
  /// the bottom, [ChatState.kept]).
  final AnchorLayout? Function() layout;

  /// Builds the transcript again, if it's still there.
  final void Function() changed;

  /// Where the list is to be put back, while it fills in and pages to
  /// there; and which of the chat's snapshots older items were asked of for
  /// it ([ChatState.snapshots]), once they were.
  ScrollAnchor? _anchor;
  int? _asked;

  /// The anchor the phone's list was put back at on the items the chat
  /// still had, its snapshot on its way, until the snapshot is in or the
  /// reader moves on ([touched]).
  ScrollAnchor? _early;

  /// Whether the phone's list, put back at an anchor, asks for no page
  /// before on its own: near its top as it's placed, or as its height
  /// changes there, isn't the reader going up. Until they do ([pagesOn]),
  /// the one page the anchor may take is all an opening asks for.
  bool get holdsPages => _holdsPages;
  bool _holdsPages = false;

  /// The reader goes up in the list, or somewhere else in it: it pages as
  /// ever.
  void pagesOn() => _holdsPages = false;

  /// Whether the list is being put back at an anchor, unseen till then.
  bool get placing => _anchor != null;

  /// The item the list is being put back at, while it is ([placing]).
  String? get item => _anchor?.item;

  /// Opens on the anchor kept, unless the chat goes back by its distance
  /// from the bottom ([inRun], the Mac's in one run) or needs you; from
  /// then on [anchorOf] asks this one. Whether it holds the list for it.
  bool open({required bool inRun}) {
    final kept = keptAnchor[chat];
    keptAnchor[chat] = null;
    liveAnchor[chat] = now;
    if (inRun || kept == null || chat.waiting) return false;
    _follower.hold();
    _anchor = kept;
    _holdsPages = _daemon.remote;
    return true;
  }

  /// Keeps where the list is as it's left, for the next launch
  /// ([keptAnchor], saved as the app goes to the back or quits), and for
  /// the phone's next opening of the chat, in memory only.
  void leave() {
    keptAnchor[chat] = now();
    if (liveAnchor[chat] == now) liveAnchor[chat] = null;
  }

  /// Where the list is read now ([ScrollAnchor]): null at its bottom,
  /// following it.
  ScrollAnchor? now() {
    if (_anchor case final a?) return a;
    final s = _follower.scroll;
    final l = layout();
    if (_follower.following ||
        _follower.gliding ||
        !s.hasClients ||
        l == null) {
      return null;
    }
    return anchorIn(
      l.column,
      l.entries,
      top: s.position.pixels,
      padTop: l.padTop,
      skip: l.skip,
      items: chat.items.length,
    );
  }

  /// The reader pressed or scrolled the list, or a find's match took it
  /// elsewhere: wherever that leaves it, no snapshot takes it back.
  void touched() => _early = null;

  /// The reader picked a pin: the list goes there, not back to the anchor,
  /// if it was still on its way to it.
  void picked() {
    touched();
    pagesOn();
    if (placing && _follower.scroll.hasClients) _latest();
  }

  /// The chat is built with [entries] laid out: a snapshot that came since
  /// the list was put back on what the chat still had may hold the anchor
  /// no longer (it went on meanwhile), or not laid out yet; then the list
  /// is put back anew, unseen. With its entry there nothing moves.
  void reconcile(List<Object> entries) {
    final early = _early;
    if (early == null || !chat.loaded) return;
    _early = null;
    if (_follower.following || _follower.gliding) return;
    final there = entries.any(
      (e) => entryItems(e).any((it) => it.id == early.item),
    );
    if (!there) _anchor = early;
  }

  /// Puts the list back at the anchor once its entry is laid out, unseen
  /// until then: paging to it if it's above what's loaded, once, and on
  /// the phone by one request at most, so a chat that went on for long
  /// meanwhile shows soon. Not reached by it, gone (the chat was rewound
  /// past it) or drawn no longer (its scheduled turn stayed quiet, a
  /// question took its call's place), the list opens at its bottom; so it
  /// does, ahead of all else, once the agent waits on the user; and so with
  /// the place not in what the chat still has, and no snapshot to be had.
  /// [whole] once all the chat's entries are laid out.
  void afterLayout({required bool whole}) {
    if (_anchor == null) return;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      final a = _anchor;
      final l = layout();
      if (a == null || !_follower.scroll.hasClients || l == null) return;
      if (chat.waiting) return _latest();
      final to = anchorTo(
        a,
        l.column,
        l.entries,
        padTop: l.padTop,
        skip: l.skip,
      );
      if (to != null) {
        final p = _follower.scroll.position;
        _anchor = null;
        if (_daemon.remote && !chat.loaded) _early = a;
        changed();
        _follower.hold(to.clamp(p.minScrollExtent, p.maxScrollExtent));
        return;
      }
      if (!chat.loaded) {
        final failed = !_daemon.connected || chat.loadError.isNotEmpty;
        if (failed && whole && chat.items.isNotEmpty) _latest();
        return; // else on its way
      }
      // So is a page, unless the chat was loaded again since it was asked
      // for (the link was lost): it brings nothing then, if it ever ends.
      final lost = _asked != null && _asked != chat.snapshots;
      if (chat.olderLoad != null && !lost) return;
      final has = chat.items.any((it) => it.id == a.item);
      // Above what's built while it fills in: the next frames build it.
      if (has && !whole) return;
      if (!has && _asked == null && chat.older > 0) {
        _asked = chat.snapshots;
        unawaited(
          _daemon
              .loadOlder(
                chat,
                through: [a.item],
                reach: true,
                once: _daemon.remote,
              )
              .whenComplete(changed),
        );
        return;
      }
      _latest();
    });
  }

  /// Gives the anchor up and shows the chat's latest, following it: there
  /// before it's seen, and before a scroll still going asks for the page
  /// before.
  void _latest() {
    _follower.hold(_follower.scroll.position.maxScrollExtent);
    _anchor = null;
    changed();
    _follower.follow();
  }
}
