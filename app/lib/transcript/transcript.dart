import 'dart:async';
import 'dart:math';

import 'package:flutter/foundation.dart' show kIsWeb;
import 'package:flutter/gestures.dart';
import 'package:flutter/rendering.dart';
import 'package:markdown_view/markdown_view.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/chat_find.dart';
import 'package:nushi/chats/fork_chat.dart';
import 'package:nushi/chats/move_here.dart';
import 'package:nushi/chats/rewind.dart';
import 'package:nushi/composer/area_spot.dart';
import 'package:nushi/composer/replies.dart';
import 'package:nushi/controls/transcript_find.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/editor/syntax.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/github/pulls/pull_link.dart';
import 'package:nushi/github/pulls/pull_live_card.dart';
import 'package:nushi/motion/bottom_follower.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/tasks/subagents.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/transcript/chat_column.dart';
import 'package:nushi/transcript/chat_tools.dart';
import 'package:nushi/transcript/concealed.dart';
import 'package:nushi/transcript/day_line.dart';
import 'package:nushi/transcript/folds.dart';
import 'package:nushi/transcript/items.dart';
import 'package:nushi/transcript/jump_chip.dart';
import 'package:nushi/transcript/message_pins.dart';
import 'package:nushi/transcript/plan_view.dart';
import 'package:nushi/transcript/pull_physics.dart';
import 'package:nushi/transcript/rail.dart';
import 'package:nushi/transcript/speaker_line.dart';
import 'package:nushi/transcript/step_menu.dart';
import 'package:nushi/transcript/tool_calls.dart';
import 'package:nushi/transcript/transcript_anchor.dart';
import 'package:nushi/transcript/transcript_entries.dart';
import 'package:nushi/transcript/transcript_loading.dart';
import 'package:nushi/transcript/transcript_pages.dart';
import 'package:nushi/transcript/transcript_selection.dart';
import 'package:nushi/transcript/turn_retry.dart';
import 'package:nushi/transcript/vim/transcript_vim.dart';
import 'package:nushi/transcript/vim/transcript_vim_edges.dart';
import 'package:nushi/transcript/vim/transcript_vim_view.dart';
import 'package:nushi/window/clear_of_panes.dart';

/// A chat's items, built as they scroll into view. It opens at the bottom
/// and follows it while the agent writes; scrolled up, it stays put and
/// offers a way back to the latest. Selected text gets a toolbar above it
/// to ask a side chat about it, or to reply to it; selected by touch, the
/// selection's own menu has those beside Copy. Given [items] (a
/// subagent's steps) it shows those instead, between [header] and
/// [footer], [live] while more come. A chat's transcript takes its older
/// pages as it scrolls near the top: on the Mac with [EarlierMessages] at
/// its top, on the phone ([Daemon.remote]) with its own [header], trying
/// again on every scroll there after a failed page. One State shows one
/// chat, and its [items] or none, for its whole life: a caller that shows
/// another chat keys it by the chat, so the other gets a new State.
class Transcript extends StatefulWidget {
  const new({
    required this.chat,
    required this.daemon,
    required this.onReply,
    super.key,
    this.onSide,
    this.items,
    this.live = false,
    this.header,
    this.footer,
    this.bottom,
    this.foot,
    this.loading,
    this.loadingAtOnce = false,
  });

  final ChatState chat;
  final Daemon daemon;

  /// Takes a reply to the selection (for the composer); null hides the
  /// action.
  final void Function(Reply reply)? onReply;

  /// Opens a side chat about the selection; null hides the action.
  final void Function(String selection)? onSide;

  final List<Item>? items;
  final bool live;
  final Widget? header;
  final Widget? footer;

  /// Under the list (the chat's turn status and composer), the list's
  /// scrollbar running down beside it to the pane's bottom (OverBottom).
  final Widget? bottom;

  /// Under the list on the phone (its turn's status), given Jump to latest
  /// while the agent waits on an answer, null otherwise: over the list the
  /// button would lie on the prompt's own as they scroll under it. Without
  /// one it floats whatever the agent does.
  final Widget Function(Widget? jump)? foot;

  /// What shows over the list while it can't be seen yet, in place of
  /// [TranscriptLoading], given how much of the fill is built: the phone's
  /// skeleton, so the look it had before the snapshot stays as it fills in.
  final Widget Function(int? percent)? loading;

  /// Whether the loading look shows at once rather than past
  /// [Waits.loading], until the list is first seen: the phone's skeleton
  /// showed just before, so the two follow with no blank between.
  final bool loadingAtOnce;

  /// The entries a transcript's first frame builds, and how many more
  /// each frame after it adds, while it fills in.
  static const firstEntries = 12;
  static const moreEntries = 24;

  @override
  State<Transcript> createState() => _TranscriptState();
}

/// What the find bar covers of the transcript's top right.
const double _findBarWidth = FindBar.width + NushiTheme.gutter;

/// How far under the transcript's top a message gone to from the pins'
/// menu lands.
const _pinGap = 16.0;

/// How long a message gone to from the pins' menu stays tinted.
// design: how long a state shows, not motion
const _flashFor = Duration(milliseconds: 1400);

class _TranscriptState extends State<Transcript> {
  final _follower = BottomFollower();
  bool _down = false; // a pointer is down on the transcript

  // The widget built for each entry, by key, and what it was built from.
  var _built = <String, (List<Object>, Widget)>{};

  // The entries laid out at the last build, each with whether a day and the
  // agent's name were above it, and whether a header was above them all:
  // when entries come in above them, the list moves down by their height in
  // the same layout, so what shows stays put.
  List<LaidEntry> _laid = const [];
  bool _hadHeader = false;

  // The plan pinned over the composer (pinnedPlan), as of the items'
  // revision: its card shows here once it's pinned no longer, a line in
  // its place till then.
  String? _pinnedPlan;
  int _planRevision = -1;

  // The first item of the first entry at the last build: a page that comes
  // in above it fills in a few frames, as the chat does when it opens. An
  // item, not an entry's key: a call that joins a run the page brings
  // changes the run's key.
  String? _firstItem;

  /// How many of the last entries are built, while the transcript fills
  /// in; null once all of it is. A chat opens at its bottom, so its first
  /// frame builds only what shows there and the rest comes in above it
  /// over the next frames: a click on a long chat shows at once
  /// (ADR 0026). One opening at the top (a finished subagent's) builds
  /// all of it.
  int? _tail;
  bool _growing = false;

  /// How many more entries the next build adds to [_tail].
  int _owed = 0;

  /// Builds [Transcript.moreEntries] more after this frame.
  void _grow() {
    if (_growing) return;
    _growing = true;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      _growing = false;
      // Not under a press: a selection's edges are kept by the scroll
      // offset, which each entry coming in above would move.
      if (mounted && _tail != null && !_down) {
        // Filling in to a kept place (unseen, see build), a message gone
        // to or a find, which wait for it: more a frame.
        final waits =
            _placing ||
            _goTo != null ||
            (widget.chat.find.query ?? '').isNotEmpty;
        final more = Transcript.moreEntries * (waits ? 4 : 1);
        setState(() => _owed = more);
      }
    });
  }

  /// The loading look's wait: it shows past [Waits.loading] while
  /// [_unseen], so a quick open goes straight to the chat. The frame it
  /// comes on builds no more entries, so it paints at once rather than
  /// after another frame's worth of them.
  late final _slow = SlowFlag(() {
    if (mounted) setState(() => _owed = 0);
  });
  bool _waited = false; // the slow look's wait was started
  late bool _atOnce = widget.loadingAtOnce; // till the list is first seen

  /// Whether the chat's transcript can't be seen yet: it is on its way
  /// ([awaitsTranscript]), or the list fills in, unseen, up to a kept
  /// place.
  bool get _unseen =>
      widget.items == null && (awaitsTranscript(widget.chat) || _placing);

  /// Whether the loading look shows: past the wait, or at once after the
  /// phone's skeleton ([Transcript.loadingAtOnce]).
  bool get _loadingShown => _unseen && (_slow.slow || _atOnce);

  /// A pointer went down on the transcript, or up: it doesn't fill in
  /// under a press, and goes on once it's up.
  void _pressed(bool down) {
    _down = down;
    if (down) _anchor.touched();
    if (!down && _tail != null) setState(() {}); // it goes on filling in
  }

  // The entries' keys at the last build, once the chat had loaded: what
  // comes in after them rises in. Not what a load or an older page brings.
  List<String>? _shown;

  /// The keys of [entries] that are new since the last build, after the
  /// last of what was there; none on the first build or a load.
  Set<String> _arrived(List<Object> entries) {
    final keys = [for (final e in entries) _key(e)];
    final was = _shown;
    final loaded = widget.items != null || widget.chat.loaded;
    _shown = loaded ? keys : null;
    if (was == null || was.isEmpty) return const {};
    final known = was.toSet();
    final last = keys.lastIndexWhere(known.contains);
    if (last < 0) return const {}; // all of it anew: a reload
    return {for (final k in keys.skip(last + 1)) k};
  }

  bool _onScroll(Notification n) {
    // Within a screen of the top, scrolling up, or as the list's height
    // changes there (a short recent part, a page that left it near).
    final near = switch (n) {
      ScrollUpdateNotification(depth: 0, :final metrics, :final scrollDelta)
          when (scrollDelta ?? 0) < 0 =>
        metrics,
      ScrollMetricsNotification(depth: 0, :final metrics)
          when !widget.chat.olderFailed =>
        metrics,
      _ => null,
    };
    // The user's own scroll: where a typed find left the list no longer
    // holds back the page before.
    if (n is ScrollUpdateNotification && n.depth == 0 && !_follower.jumping) {
      _typedTo = false;
      _anchor.touched();
      if ((n.scrollDelta ?? 0) < 0) _anchor.pagesOn();
    }
    // At the top the list can't move, so a drag up there is no scroll.
    if (n is OverscrollNotification && n.depth == 0 && n.overscroll < 0) {
      _pulledUp();
    }
    if (near != null &&
        !_typedTo &&
        !_anchor.holdsPages &&
        near.extentBefore < near.viewportDimension) {
      _nearTop();
    }
    // The list's height changed with no scroll and no build of all of it
    // (a call opened above a pin): the pins may have moved past the line.
    if (n is ScrollMetricsNotification && n.depth == 0) _findPinAt();
    return _follower.onNotification(n);
  }

  /// Keeps what shows where it is as [laidOut] comes in with entries
  /// above those laid out at the last build (a page, or the chat filling
  /// in): one of those still there ([heldEntry]) ends as far down the
  /// screen as it did (its bottom, which its gap above doesn't move), in
  /// the layout that adds them (BottomFollower.shift), not a frame after
  /// it.
  void _keepPlace(List<Object> laidOut, {required bool header}) {
    final was = _laid;
    final wasHeader = _hadHeader;
    final now = [
      for (final e in laidOut)
        (
          key: _key(e),
          day: _days?.containsKey(e) ?? false,
          name: _speakers?.containsKey(e) ?? false,
        ),
    ];
    _laid = now;
    _hadHeader = header;
    if (was.isEmpty || now.isEmpty) return;
    if (now.first.key == was.first.key && header == wasHeader) return;
    // A glide to the bottom keeps its own place, from the bottom.
    if (_follower.following ||
        _follower.gliding ||
        !_follower.scroll.hasClients) {
      return;
    }
    final column = _column.currentContext?.findRenderObject();
    if (column is! RenderFlex) return;
    final above = wasHeader ? 1 : 0;
    final position = _follower.scroll.position;
    final end = position.pixels - _padTop + position.viewportDimension;
    final held = heldEntry(
      was,
      now,
      shows: (i) => (topOfChild(column, i + above) ?? end) < end,
    );
    if (held == null) return;
    // Its bottom: the top of what's after it, the last one's being the
    // column's end.
    final top = topOfChild(column, held.was + above + 1);
    if (top == null) return;
    final to = held.now + (header ? 1 : 0) + 1;
    _follower.shift = () {
      final by = switch (topOfChild(column, to)) {
        final now? => now - top,
        null => 0.0,
      };
      _pickedAt += by; // a pick's place moves with what it shows
      return by;
    };
  }

  /// As the pinned plan changes, its card in the list becomes a line or the
  /// line a card (PlanView): what the reader looks at stays where it is,
  /// unless the list follows its bottom, which it then keeps.
  void _planMoves() {
    final chat = widget.chat;
    if (widget.items != null || chat.revision == _planRevision) return;
    final first = _planRevision < 0;
    _planRevision = chat.revision;
    final pinned = pinnedPlan(chat.items)?.id;
    if (pinned == _pinnedPlan) return;
    _pinnedPlan = pinned;
    if (first ||
        _follower.following ||
        _follower.gliding ||
        _follower.shift != null ||
        !_follower.scroll.hasClients) {
      return;
    }
    final column = _column.currentContext?.findRenderObject();
    if (column is! RenderFlex) return;
    _follower.shift = holdFirstInView(
      column,
      _follower.scroll.position.pixels - _padTop,
    );
  }

  /// A page that came in above what's built builds over the next frames,
  /// as the chat fills in when it opens: the first frame only what it was
  /// and [Transcript.moreEntries] more. A find or a pin gone to waits for
  /// what it needs to be built, faster ([_grow]).
  void _pageFills(List<Object> entries) {
    final was = _firstItem;
    _firstItem = entries.isEmpty ? null : entryItems(entries.first).first.id;
    if (_tail != null || was == null || was == _firstItem) return;
    final at = entries.indexWhere(
      (e) => entryItems(e).any((it) => it.id == was),
    );
    if (at > Transcript.moreEntries) {
      _tail = entries.length - at + Transcript.moreEntries;
    }
  }

  /// The user scrolls up with the list at its top, where no scroll tells
  /// of it: where a typed find or a kept place left the list no longer
  /// holds back the page before.
  void _pulledUp() {
    if (!_typedTo && !_anchor.holdsPages) return;
    final scroll = _follower.scroll;
    if (!scroll.hasClients) return;
    final p = scroll.position;
    if (p.pixels > p.minScrollExtent) return;
    _typedTo = false;
    _anchor
      ..touched()
      ..pagesOn();
    _nearTop();
  }

  /// The user scrolled to within a screen of the top: the page before.
  /// Not while the list fills in (its top isn't built yet).
  /// What shows stays put as items come in above it.
  void _nearTop() {
    if (_tail != null || widget.items != null) return;
    if (widget.daemon.remote || !widget.chat.olderFailed) {
      unawaited(widget.daemon.loadOlder(widget.chat));
    }
  }

  /// Whether this is the Mac's transcript of a chat, with [EarlierMessages]
  /// at its top.
  bool get _pages => widget.items == null && !widget.daemon.remote;

  /// An entry's key; a message's echo keeps the key of the message shown
  /// as it was on its way (Outbox.echoes).
  String _key(Object e) =>
      e is Item ? widget.chat.outbox.echoes[e.id] ?? e.id : entryKey(e);

  /// Where a message this app sent is: 0 shown by the daemon (or not a
  /// message on its way), 1 on its way, 2 failed and going.
  int _sendState(Object e) {
    if (e is! Item || !widget.chat.outbox.sending.contains(e)) return 0;
    return widget.chat.outbox.unsent.contains(e.id) ? 2 : 1;
  }

  /// The id of the call offering Move chat here, as of this build.
  String? _offer;

  /// The entries a day line goes above, as of this build: the assistant's
  /// chat's only (ADR 0168); null in any other, which has none.
  Map<Object, DateTime>? _days;

  /// The entries the agent's name goes above, as of this build, each with
  /// when it began: a chat's on the phone only; null anywhere else.
  Map<Object, int>? _speakers;

  /// The names' own lines, by the key of the entry each is above.
  final _names = <String, SpeakerLine>{};

  /// An entry's widget, the one built before if its items are the same:
  /// only its place (its insets, which follow the window's width, and the
  /// gap above it) is new, so a sidebar's slide moves the rows and
  /// rebuilds none of them. Every chat field a cached view reads goes in
  /// its inputs here (`from`), or the view keeps the value it was built
  /// with.
  Widget _entry(
    Map<String, (List<Object>, Widget)> before,
    Object e, {
    required bool live,
    required bool still,
    required double top,
    required EdgeInsets sides,
    bool rise = false,
  }) {
    final key = _key(e);
    final items = entryItems(e);
    // The assistant's one chat is never rewound or forked (ADR 0168):
    // its messages offer neither, whatever the daemon says of an item.
    final own = !widget.daemon.isAssistantChat(widget.chat.id);
    final rewindable = own && e is Item && canRewindTo(widget.chat, e);
    final forkable =
        own &&
        widget.items == null &&
        e is Item &&
        e.kind == ItemKind.ITEM_KIND_AGENT_MESSAGE &&
        canForkAt(widget.daemon, widget.chat, e, live: live);
    // A chat that goes back to a step offers it on its calls too, and on a
    // question for the call it stands for.
    final asks = e is Item && e.questionCall.isNotEmpty
        ? widget.chat.items.where((it) => it.id == e.questionCall).firstOrNull
        : null;
    final calls = switch (e) {
      _ when asks != null => [asks],
      final List<Item> run => run,
      Item(kind: ItemKind.ITEM_KIND_TOOL_CALL) => [e],
      _ => const <Item>[],
    };
    final steps = own && widget.items == null && calls.any((c) => c.rewindable);
    final back = steps
        ? calls.where((c) => canRewindTo(widget.chat, c)).length
        : 0;
    final split = steps && canForkChat(widget.daemon, widget.chat);
    // A failed turn's button goes by the items before its notice, not by
    // the notice: Continue, Try again, or none ('').
    final again = e is Item ? failedTurnRetry(widget.chat, e)?.label ?? '' : '';
    final sending = _sendState(e);
    final pinned =
        widget.items == null &&
        e is Item &&
        widget.chat.pinnedMessages.contains(e.id);
    final pinnable =
        widget.items == null &&
        e is Item &&
        canPinMessage(widget.daemon, widget.chat, e, live: live);
    final flash = e is Item && e.id == _flash;
    final moveHere = e is Item && e.id == _offer;
    // A notice's fix button (Try again, Agents…) and the sign-in card
    // under it are off while the chat is busy.
    final busy =
        e is Item && e.kind == ItemKind.ITEM_KIND_NOTICE && widget.chat.busy;
    final from = [
      sending,
      live,
      still,
      busy,
      rewindable,
      forkable,
      back,
      split,
      again,
      pinned,
      pinnable,
      flash,
      moveHere,
      ...items,
    ];
    final was = before[key];
    final same =
        was != null &&
        was.$1.length == from.length &&
        Iterable<int>.generate(from.length)
            .every((i) => identical(was.$1[i], from[i]));
    Widget item() => _view(
      e,
      live: live,
      still: still,
      rewindable: rewindable,
      forkable: forkable,
      steps: back > 0 || split,
      asks: asks,
      pinned: pinned,
      pinnable: pinnable,
      moveHere: moveHere,
    );
    // The live cards of what its tool calls did to pull requests (ADR 0117
    // section 4), after it and beside its rise and marks: the Mac's own
    // transcript only. They follow the chat's pull requests themselves, so
    // the entry stays cached; the column keeps a child an entry.
    Widget withCards(Widget entry) {
      final calls = widget.items != null || widget.daemon.remote
          ? const <String>[]
          : [
              for (final it in items)
                if (it.kind == ItemKind.ITEM_KIND_TOOL_CALL) it.id,
            ];
      return calls.isEmpty
          ? entry
          : Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                entry,
                LivePullCards(ChatPull.of(widget.daemon, widget.chat), calls),
              ],
            );
    }

    final view = same
        ? was.$2
        // New while the chat is open, it rises in, once.
        : withCards(
            Enter.rise(
              play: rise,
              child: RepaintBoundary(
                // Always there, as Marks is: a pick in the pins'
                // list tints the message for a moment.
                child: PinFlash(
                  on: flash,
                  // Always there, so that a find coming and going
                  // leaves the entry's state alone.
                  child: Marks(
                    entry: key,
                    // A call's title types out as it comes, or as it
                    // joins a run; not what the chat opened with.
                    child: Arriving(
                      play: rise || was != null,
                      child: isUserMessage(e)
                          ? SendingEntry(state: sending, child: item())
                          : item(),
                    ),
                  ),
                ),
              ),
            ),
          );
    _built[key] = (from, view);
    // Keyed, the item's state follows it as items arrive.
    return Padding(
      key: ValueKey(key),
      padding: EdgeInsets.fromLTRB(sides.left, top, sides.right, 0),
      child: _days == null && _speakers == null
          ? view
          // The same column with a line above the entry or without, so the
          // entry keeps its state as one comes (an older page read in).
          : Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                if (_days?[e] case final day?)
                  Padding(
                    padding: const EdgeInsets.only(bottom: 20),
                    child: DayLine(day),
                  ),
                if (_speakers?[e] case final at?)
                  _names[key] = SpeakerLine.of(
                    _names[key],
                    agent: widget.chat.agent,
                    assistant: _days != null,
                    at: at,
                  ),
                KeyedSubtree(key: const ValueKey('entry'), child: view),
              ],
            ),
    );
  }

  /// An entry's view: an item, a run of tool calls or a subagent.
  Widget _view(
    Object e, {
    required bool live,
    required bool still,
    bool rewindable = false,
    bool forkable = false,
    bool steps = false,
    Item? asks,
    bool pinned = false,
    bool pinnable = false,
    bool moveHere = false,
  }) => switch (e) {
    final List<Item> run => RunView(
      run,
      still: still,
      refs: (images: widget.daemon.images, chatId: widget.chat.id),
      links: ChatToolLinks(
        widget.daemon,
        chatId: widget.chat.id,
        home: widget.chat.home,
      ),
      steps: steps ? _steps : null,
    ),
    final SubagentRun s => SubagentLine(
      s,
      widget.chat,
      still: still,
      daemon: widget.daemon,
    ),
    _ => ItemView(
      e as Item,
      widget.chat,
      widget.daemon,
      live: live,
      still: still,
      onRewind: rewindable
          ? () => rewind(context, widget.daemon, widget.chat, e)
          : null,
      steps: steps ? _steps : null,
      asks: asks,
      onFork: forkable
          ? () => forkChat(context, widget.daemon, widget.chat, at: e)
          : null,
      pinned: pinned,
      moveHere: moveHere,
      onPin: pinnable
          ? () => toggleMessagePin(widget.daemon, widget.chat, e)
          : null,
    ),
  };

  /// What a call's context menu offers on its step.
  StepActions get _steps => (
    rewind: (call) => canRewindTo(widget.chat, call)
        ? () => rewind(context, widget.daemon, widget.chat, call)
        : null,
    fork: (call) => canForkAt(widget.daemon, widget.chat, call, live: false)
        ? () => forkChat(context, widget.daemon, widget.chat, at: call)
        : null,
  );

  /// How far from the bottom the list is to be put back, while it fills in
  /// to there (the place the chat was left at, [ChatState.kept]).
  double? _restore;

  /// Where the list was read as the app last quit, put back as the chat
  /// opens (ADR 0154).
  late final _anchor = TranscriptAnchor(
    widget.chat,
    widget.daemon,
    _follower,
    layout: () => switch (_column.currentContext?.findRenderObject()) {
      final RenderFlex column when _restore == null => (
        column: column,
        entries: _laidOut,
        padTop: _padTop,
        skip: _hadHeader ? 1 : 0,
      ),
      _ => null,
    },
    changed: () {
      if (mounted) setState(() {});
    },
  );

  /// Whether it fills in, unseen, up to a place kept in this run or the
  /// last.
  bool get _placing => _restore != null || _anchor.placing;

  /// The Vim keys (the `vimKeys` setting): a chat's transcript on the
  /// desktop only, not a subagent's steps.
  late final TranscriptVim? _vim = widget.items != null || kIsWeb
      ? null
      : TranscriptVim(
          widget.chat,
          follower: _follower,
          layout: () => switch (_column.currentContext?.findRenderObject()) {
            final RenderFlex column when !_placing => (
              column: column,
              keys: [for (final e in _laid) e.key],
              skip: _hadHeader ? 1 : 0,
            ),
            _ => null,
          },
        );

  /// The list's physics: a selection's edge off screen scrolls it, but
  /// not while the Vim keys select. One object always, so the mode coming
  /// and going never swaps the scroll position. The phone's can be pulled
  /// for the page before while it asks for none itself.
  late final ScrollPhysics? _physics = switch (_vim) {
    final vim? => TranscriptScrollPhysics(vim.on, parent: _pull),
    null => _pull,
  };
  late final ScrollPhysics? _pull = widget.items == null && widget.daemon.remote
      ? PullPhysics(() => _anchor.holdsPages)
      : null;

  /// Opens the chat where it was left, scrolled up, unless it needs you:
  /// in this run by its distance from the bottom, else at the anchor kept
  /// from the last launch. On the phone at the anchor in this run too: the
  /// chat goes on while the phone shows its list, and the keyboard it was
  /// left over is gone, so the bottom is somewhere else by then.
  void _openAtKept() {
    final chat = widget.chat;
    if (widget.items != null) return;
    final byBottom = chat.kept != null && !widget.daemon.remote;
    if (_anchor.open(inRun: byBottom)) return;
    if (chat.kept case final kept? when !chat.waiting) {
      _follower.hold();
      _restore = kept;
    } else {
      chat.kept = null;
    }
  }

  /// Keeps where the chat is left (see [ChatState.kept]); left at its
  /// bottom, a long one goes back to its recent part.
  void _keep(ChatState chat) {
    if (widget.items != null) return;
    _anchor.leave();
    if (_placing) return; // not there yet
    final s = _follower.scroll;
    chat.kept = _follower.following || _follower.gliding || !s.hasClients
        ? null
        : s.position.extentAfter;
    if (chat.kept == null) widget.daemon.leftAtBottom(chat);
  }

  /// Puts the list back [_restore] from its bottom once that much is
  /// built; until then as far up as it goes.
  void _restoreAfterLayout() {
    if (_restore == null) return;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      final kept = _restore;
      if (!mounted || kept == null || !_follower.scroll.hasClients) return;
      final p = _follower.scroll.position;
      final at = p.maxScrollExtent - kept;
      final done = _tail == null && widget.chat.loaded;
      if (at < 0 && !done) return;
      setState(() => _restore = null);
      _follower.hold(at.clamp(0, p.maxScrollExtent));
    });
  }

  @override
  void initState() {
    super.initState();
    // A finished subagent's steps open at the top, at its prompt.
    if (widget.items != null && !widget.live) _follower.following = false;
    _openAtKept();
    if (_follower.following || _placing) {
      _tail = Transcript.firstEntries;
    }
    if (widget.items == null) _attachFind(widget.chat);
    widget.chat.streamed.addListener(_streamed);
    _follower.scroll.addListener(_findPinAt);
    _marks.onFound = (marks) {
      final find = widget.chat.find;
      // Found only once more came in above (Load all): brought into view.
      if (find.hits.isEmpty &&
          marks.isNotEmpty &&
          widget.chat.older < _findOlder) {
        _shownAsk = -1;
      }
      find.found([for (final m in marks) m.key], laid: _entryOf);
      _showCurrent();
    };
  }

  void _findChanged() {
    final q = (widget.chat.find.query ?? '').toLowerCase();
    if (q == _marks.query) {
      _showCurrent();
    } else {
      _findOlder = widget.chat.older;
      setState(() {}); // the build looks for it
    }
  }

  /// Text streamed into an item: the chat doesn't notify for that, so the
  /// list follows it itself (ChatState.streamed).
  void _streamed() => setState(() {});

  /// Follows [chat]'s find, and gives it the daemon's search of what isn't
  /// loaded (ChatFind); the entries laid out go with what it found.
  void _attachFind(ChatState chat) {
    final daemon = widget.daemon;
    chat.find
      ..addListener(_findChanged)
      ..ask = (r, signal) => daemon.client.findInChat(r, signal: signal);
  }

  // The key of each item's entry laid out, while a find is open.
  var _entryOf = const <String, String>{};

  // Not in dispose: by then the list has let go of its scroll.
  @override
  void deactivate() {
    _keep(widget.chat);
    super.deactivate();
  }

  @override
  void dispose() {
    _flashTimer?.cancel();
    _slow.dispose();
    _follower.scroll.removeListener(_findPinAt);
    _pinAt.dispose();
    widget.chat.find.removeListener(_findChanged);
    widget.chat.streamed.removeListener(_streamed);
    _marks.dispose();
    _vim?.dispose();
    _follower.dispose();
    super.dispose();
  }

  // A find's matches in the text as it's laid out (ChatState.find has their
  // keys), and the last time the find asked for its current one to show.
  final _marks = TextMarks(ink: codeOnMark);
  int _shownAsk = -1;
  // The list is where typing in the find took it, not scrolled since.
  bool _typedTo = false;
  // What was above what's loaded as the find's query was asked.
  late int _findOlder = widget.chat.older;
  bool _roomAbove = false; // the list starts below the find bar

  /// What the find bar covers of the transcript's top: more with its line
  /// saying it looks in what's loaded (FindBar.loadAll) or loads.
  double get _findBarHeight =>
      widget.chat.older > 0 && !widget.chat.find.whole ||
          widget.chat.loadingOlder
      ? FindBar.withNote
      : FindBar.height;

  /// Draws the find's current match as such and, if it was asked for,
  /// brings it into view, where the Vim keys' cursor may go to it.
  void _showCurrent() {
    final find = widget.chat.find;
    final key = find.current;
    final mark = _marks.marks.where((m) => m.key == key).firstOrNull;
    _marks.pick(mark);
    if (find.asked == _shownAsk) return;
    _shownAsk = find.asked;
    if (mark != null) {
      _anchor
        ..touched()
        ..pagesOn();
      // Typing loads nothing (ADR 0144): a match it goes to near the top
      // of what's loaded isn't the user scrolling there for more.
      _typedTo = !find.stepped;
      _reveal(mark);
      _vim?.hitShown(mark, _marks.marks);
    } else if (ChatFind.farItem(key) case final id? when find.stepped) {
      // A match above what's loaded: its part comes, and the find lands
      // on it once it's laid out (ChatFind).
      unawaited(
        widget.daemon.loadOlder(widget.chat, through: [id], reach: true),
      );
    }
  }

  /// Takes the list to [mark], a third of the way down, unless it shows
  /// already; either way the list stays there, whatever comes in, until the
  /// user goes back to the bottom. A jump, not a glide: whatever is in
  /// between isn't worth showing, and a glide is cut short by what moves
  /// the list as it fills in.
  void _reveal(TextMark mark) {
    final scroll = _follower.scroll;
    if (!scroll.hasClients) return;
    final p = scroll.position;
    final (box, rect) = mark.place;
    if (!box.attached) return;
    final list = RenderAbstractViewport.of(mark.entry);
    final top = list.getOffsetToReveal(box, 0, rect: rect).offset;
    final transcript = context.findRenderObject()! as RenderBox;
    final right = MatrixUtils.transformRect(
      box.getTransformTo(transcript),
      rect,
    ).right;
    final covered = right > transcript.size.width - _findBarWidth
        ? _findBarHeight
        : 0;
    // At the very top no scroll takes it out from under the bar (a chat's
    // first message sits right there): room above it, while the bar's open.
    if (top - p.minScrollExtent < covered && !_roomAbove) {
      setState(() => _roomAbove = true);
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) _reveal(mark);
      });
      return;
    }
    if (p.maxScrollExtent <= 0) return; // all of it shows
    final shows =
        top >= p.pixels + covered &&
        top + rect.height <= p.pixels + p.viewportDimension;
    _follower.hold(
      shows
          ? null
          : list
                .getOffsetToReveal(box, 0.3, rect: rect)
                .offset
                .clamp(p.minScrollExtent, p.maxScrollExtent),
    );
    // In a code block, its own sideways scroll too.
    if (!identical(RenderAbstractViewport.of(box), list)) {
      box.showOnScreen(rect: rect);
    }
  }

  // A pick in the pins' menu: the message to go to ('' for the chat's
  // start) once all of it is laid out, and the one tinted for a moment.
  String? _goTo;
  int _goTries = 0;
  String? _flash;
  Timer? _flashTimer;
  final GlobalKey _column = GlobalKey();
  List<Object> _laidOut = const [];

  // The pins' rail: its entries' ids after the start's, and which entry is
  // current (0, the start): the last whose message's top is above a line a
  // third down the transcript, so it changes as one scrolls up near a pin.
  // One picked from the menu is current until the list scrolls from where
  // the pick took it ('' for the start).
  List<String> _railIds = const [];
  String? _picked;
  double _pickedAt = 0;
  // Where each pinned message's entry is among the column's children, as
  // last laid out: found once a build, not on each scroll.
  Map<String, int> _railAt = const {};
  List<RenderBox> _railBoxes = const [];
  final _pinAt = ValueNotifier<int>(0);
  double _padTop = 0;

  /// Finds the current entry from where the pinned messages are laid out:
  /// a few offsets read, on each scroll, after each build and when the
  /// list's height changes, nothing
  /// rebuilt but the rail, and only when it changes. A pin not laid out
  /// (above what's built while the transcript fills in, or on a page the
  /// phone hasn't taken) is above all that is.
  void _findPinAt() {
    final ids = _railIds;
    final column = _column.currentContext?.findRenderObject();
    if (ids.isEmpty ||
        !_follower.scroll.hasClients ||
        column is! RenderFlex ||
        !column.hasSize) {
      _pinAt.value = 0;
      return;
    }
    final p = _follower.scroll.position;
    if (_picked case final id?) {
      final at = id.isEmpty ? 0 : _railIds.indexOf(id) + 1;
      if ((id.isEmpty || at > 0) && (p.pixels - _pickedAt).abs() < 1) {
        _pinAt.value = at;
        return;
      }
      _picked = null; // scrolled since, or unpinned
    }
    final line = p.pixels + _pinLine(p);
    final boxes = _railBoxes;
    var current = 0;
    for (final (n, id) in ids.indexed) {
      final i = _railAt[id];
      final box = i == null || i >= boxes.length ? null : boxes[i];
      // One not laid out, or gone since (the frame that rebuilt the column
      // hasn't found its children yet), counts as above.
      final top = box != null && box.parent == column
          ? _padTop + (box.parentData! as FlexParentData).offset.dy
          : double.negativeInfinity;
      if (top > line) break;
      current = n + 1;
    }
    _pinAt.value = current;
  }

  /// Where the rail's line stands in the transcript at [p], from its top:
  /// a third down, but sliding up to the top over the first third of a
  /// screen's scroll and down to the bottom over the last two thirds, so
  /// the start is current at the top, and every pin in the first and last
  /// screens (a short last answer, two) is current somewhere.
  double _pinLine(ScrollPosition p) {
    final shows = p.viewportDimension;
    final third = shows / 3;
    final low = shows - 24; // at the bottom, what shows counts
    final top = (p.pixels - p.minScrollExtent).clamp(0, third).toDouble();
    final toBottom = max(0, p.maxScrollExtent - p.pixels);
    final bottom = low - toBottom * (low - third) / (2 * third);
    return max(top, bottom);
  }

  /// Goes to the message of [id] from the pins' menu, or to the chat's
  /// start for '': first the pages up to it, if it isn't loaded.
  Future<void> _pick(String id) async {
    _anchor.picked();
    if (widget.items == null) {
      await widget.daemon.loadOlder(
        widget.chat,
        through: [if (id.isNotEmpty) id],
        all: id.isEmpty,
      );
    }
    if (!mounted) return;
    // What's above what's built builds over a few frames up to it ([_go]
    // waits), not at once: a pin near a long chat's start is most of it.
    setState(() {
      _goTo = id;
      _goTries = 0;
    });
  }

  /// Takes the list to [_goTo], its top just under the transcript's, as a
  /// find's jump does ([_reveal]), and tints it for a moment.
  void _go() {
    final id = _goTo;
    if (id == null || !mounted || !_follower.scroll.hasClients) return;
    final p = _follower.scroll.position;
    if (id.isEmpty) {
      if (_tail != null) return; // the start isn't built yet
      _goTo = null;
      _pickedAt = p.minScrollExtent;
      _picked = id;
      _follower.hold(p.minScrollExtent);
      _findPinAt();
      return;
    }
    final i = _laidOut.indexWhere((e) => e is Item && e.id == id);
    final column = _column.currentContext?.findRenderObject();
    final boxes = column is RenderFlex ? column.getChildrenAsList() : null;
    final at = i + (_hadHeader ? 1 : 0);
    if (i < 0 || boxes == null || at >= boxes.length) {
      // Above what's built while it fills in: the next frames build it.
      if (_tail != null && widget.chat.items.any((it) => it.id == id)) return;
      // Not laid out yet (an older page coming in): a frame or two more.
      if (++_goTries < 4) {
        setState(() {});
      } else {
        _goTo = null;
      }
      return;
    }
    _goTo = null;
    final box = boxes[at];
    final to = RenderAbstractViewport.of(box).getOffsetToReveal(box, 0).offset;
    _pickedAt = (to - _pinGap).clamp(p.minScrollExtent, p.maxScrollExtent);
    _picked = id;
    _follower.hold(_pickedAt);
    _findPinAt();
    _flashTimer?.cancel();
    setState(() => _flash = id);
    _flashTimer = Timer(_flashFor, () {
      if (mounted) setState(() => _flash = null);
    });
  }

  @override
  Widget build(BuildContext context) {
    final chat = widget.chat;
    // What the last frame asked for, as it fills in ([_grow]).
    if (_tail case final t? when _owed > 0) _tail = t + _owed;
    _owed = 0;
    // A prompt waiting from before the recent part shows at the foot; what
    // this app sent shows at once, after the items, until its echo.
    // The Mac's call offering Move chat here keeps a row of its own; the
    // phone shows nothing new (ADR 0150).
    _offer = widget.daemon.remote
        ? null
        : moveOffer(chat, side: widget.daemon.sideOf(chat.id) != null)?.id;
    final assistant =
        widget.items == null && widget.daemon.isAssistantChat(chat.id);
    final entries = transcriptEntries(
      widget.items ??
          [...chat.items, ...chat.asksBefore, ...chat.outbox.sending],
      alone: _offer,
      assistant: assistant,
    );
    _days = assistant ? dayLines(entries) : null;
    _speakers = widget.items == null && TouchTargets.of(context)
        ? speakerLines(entries, whole: chat.older == 0)
        : null;
    final query = widget.items == null ? chat.find.query ?? '' : '';
    final header =
        widget.header ??
        (_pages && chat.older > 0
            ? EarlierMessages(
                chat,
                onRetry: () => unawaited(widget.daemon.loadOlder(chat)),
              )
            : null);
    _pageFills(entries);
    if (chat.find.query == null) {
      _roomAbove = false;
      _typedTo = false;
    }
    // While it fills in, the entries above what's built wait.
    final tail = _tail;
    final from = tail == null ? 0 : max(0, entries.length - tail);
    if (from > 0) {
      _grow();
    } else if (widget.items != null || chat.loaded) {
      _tail = null;
    }
    _laidOut = entries.sublist(from);
    _anchor.reconcile(_laidOut);
    if (_unseen != _waited) {
      _waited = !_waited;
      _waited ? _slow.start() : _slow.stop();
      if (!_waited) _atOnce = false;
    }
    // As the find's marks (below): while it fills in, an entry built has
    // no marks yet, and a step to a match in it would land nowhere.
    if (query.isEmpty) {
      _entryOf = const {};
    } else if (_tail == null) {
      _entryOf = {
        for (final e in _laidOut)
          for (final it in entryItems(e)) it.id: _key(e),
      };
    }
    _keepPlace(_laidOut, header: header != null);
    _planMoves();
    if (_goTo != null) {
      WidgetsBinding.instance.addPostFrameCallback((_) => _go());
    }
    final rail = widget.items == null ? pinEntries(chat) : const <RailEntry>[];
    _railIds = [for (final e in rail) e.id];
    final pinned = _railIds.toSet();
    _railAt = {
      if (pinned.isNotEmpty)
        for (final (i, e) in _laidOut.indexed)
          if (e is Item && pinned.contains(e.id))
            e.id: i + (header == null ? 0 : 1),
    };
    WidgetsBinding.instance.addPostFrameCallback((_) {
      if (!mounted) return;
      final column = _column.currentContext?.findRenderObject();
      _railBoxes = _railIds.isNotEmpty && column is RenderFlex
          ? column.getChildrenAsList()
          : const [];
      _findPinAt();
    });
    final arrived = _arrived(entries);
    final live = widget.items == null ? chat.busy : widget.live;
    // What streams is the last of the items, not a prompt from above or a
    // message on its way shown after them.
    final liveAt = widget.items == null
        ? liveEntry(entries, chat.items)
        : entries.length - 1;
    _follower.stick();
    _restoreAfterLayout();
    _anchor.afterLayout(whole: from == 0);
    final tokens = NushiTheme.of(context).t;
    final colors = findColors(tokens);
    // A find looks in all of it, once it's built: while it fills in, what
    // it found stays as it was.
    if (_tail == null || query.isEmpty) {
      _marks.look(
        query,
        query.isEmpty ? const [] : [for (final e in entries) _key(e)],
        hit: colors.hit,
        now: colors.now,
        edge: colors.edge,
      );
    }
    final before = _built;
    _built = {};
    final behavior = ScrollConfiguration.of(context);
    final needs = widget.items == null && chat.waiting;
    final apart = needs && widget.foot != null;
    final jump = ListenableBuilder(
      listenable: _follower,
      builder: (context, _) => ChipFade(
        // It goes as Jump to latest glides down; none while the list
        // can't be seen, where it would hold back at the kept place.
        show: !_follower.following && !_follower.gliding && !_unseen,
        builder: (context) => JumpChip(
          // A prompt waits below: the chip says so.
          needs: needs,
          // The agent works below: Nushi's mark turns on it.
          working: live,
          onTap: () {
            _vim?.leave(); // Jump to latest goes back to the stream
            _follower.follow(glide: !reduceMotion(context));
          },
        ),
      ),
    );
    final view = LayoutBuilder(
      builder: (context, box) {
        final sides = chatSides(context, box.maxWidth);
        // The selection gets the transcript's own box, as tall as the window
        // on a short chat, to place its toolbar and reply box in.
        return Stack(
          fit: StackFit.passthrough,
          children: [
            // Unseen while it fills in up to a kept place, rather than
            // showing each frame what came in above; the selection with
            // it, so nothing in it is pressed or picked till it shows.
            Concealed(
              on: _placing,
              child: TranscriptSelection(
                width: box.maxWidth,
                onReply: widget.onReply,
                onSide: chat.canFork ? widget.onSide : null,
                onPress: _pressed,
                vim: _vim,
                // Clear of Jump to latest, at the foot.
                clear: EdgeInsets.only(bottom: 12 + JumpChip.face),
                // Every item is laid out, so the list knows its exact height:
                // the scrollbar keeps its size and nothing shifts as items come
                // into view. Unchanged items keep their widget, so a streamed
                // chunk rebuilds only its message.
                child: NotificationListener(
                  onNotification: _onScroll,
                  // A wheel up at the top moves nothing and notifies nothing.
                  child: Listener(
                    onPointerSignal: (e) {
                      if (e is PointerScrollEvent && e.scrollDelta.dy < 0) {
                        _pulledUp();
                      }
                    },
                    child: _ownBar(
                      context,
                      SingleChildScrollView(
                        controller: _follower.scroll,
                        physics: _physics,
                        padding: EdgeInsets.only(
                          top: _padTop = _roomAbove ? _findBarHeight + 8 : 2,
                          bottom: 14,
                        ),
                        child: _codeBars(
                          behavior,
                          _withCursor(
                            tokens,
                            // Says where a selection is, for its toolbar.
                            SpotArea(
                              child: Column(
                                key: _column,
                                crossAxisAlignment: CrossAxisAlignment.stretch,
                                children: [
                                  if (header case final h?)
                                    Padding(padding: sides, child: h),
                                  for (final (i, e) in entries.indexed.skip(
                                    from,
                                  ))
                                    _entry(
                                      before,
                                      e,
                                      live: live && i == liveAt,
                                      still: chat.waiting,
                                      top: entryGap(
                                        entries,
                                        i,
                                        header: header != null,
                                        phone: TouchTargets.of(context),
                                      ),
                                      sides: sides,
                                      rise: arrived.contains(_key(e)),
                                    ),
                                  if (widget.footer case final f?)
                                    Padding(padding: sides, child: f),
                                  // Where the last one ends ([_keepPlace]).
                                  const SizedBox.shrink(),
                                ],
                              ),
                            ),
                          ),
                        ),
                      ),
                    ),
                  ),
                ),
              ),
            ),
            // In the margin at the top left, where it stays as the text
            // scrolls.
            if (rail.isNotEmpty)
              Positioned(
                left: 0,
                top: 6,
                child: Rail(
                  label: 'Pinned messages',
                  entries: [sessionStart, ...rail],
                  current: _pinAt,
                  fit: RailFit.of(sides.left),
                  // design: a glide to the message, motion, not work
                  onPick: (id) => unawaited(_pick(id)),
                ),
              ),
            // The Vim keys' ring and pill, under the Jump chip.
            if (_vim case final vim?)
              Positioned.fill(
                child: VimCue(vim, width: box.maxWidth, needs: needs),
              ),
            // On the phone at the right, where a thumb reaches; on the Mac
            // in the middle of the column (#51), and of what the side
            // panes leave of it while they lie over the view.
            if (apart)
              const SizedBox.shrink()
            else if (TouchTargets.of(context))
              Positioned(right: 20, bottom: 12, child: jump)
            else
              Positioned(
                left: sides.left,
                right: sides.right,
                bottom: 12,
                child: ClearOfPanes(child: jump),
              ),
            // Last, so what's above keeps its place as it comes and goes.
            if (_loadingLook(entries, from, sides) case final look?)
              Positioned.fill(child: IgnorePointer(child: look)),
          ],
        );
      },
    );
    final under = widget.bottom;
    final list = TextMarksScope(
      marks: _marks,
      // What's opened by hand in it is kept as the chat's (folds.dart).
      child: FoldScope(chatId: widget.chat.id, child: view),
    );
    if (widget.foot case final foot?) {
      return Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Expanded(child: list),
          foot(apart ? jump : null),
        ],
      );
    }
    return under == null
        ? list
        : OverBottom(scroll: _follower.scroll, list: list, bottom: under);
  }

  /// What shows over the list while it can't be seen yet ([_unseen]): the
  /// loading look, past its wait, with how far the fill to a kept place
  /// has come; a failed load's reason at once. Null when the list shows.
  Widget? _loadingLook(List<Object> entries, int from, EdgeInsets sides) {
    final chat = widget.chat;
    Widget centered(Widget look) => Padding(
      padding: sides,
      child: Center(child: look),
    );
    // Until a load comes in, as it tries again; the phone's skeleton says
    // it before the snapshot (ChatScreen).
    if (widget.items == null &&
        !chat.loaded &&
        chat.items.isEmpty &&
        chat.loadError.isNotEmpty &&
        !widget.daemon.remote) {
      return centered(TranscriptLoading(error: chat.loadError));
    }
    if (!_loadingShown) return null;
    final s = _follower.scroll;
    final percent = chat.loaded
        ? fillPercent(
            entries: entries,
            built: entries.length - from,
            anchorItem: _anchor.item,
            kept: _restore,
            extent: s.hasClients && s.position.hasContentDimensions
                ? s.position.maxScrollExtent
                : null,
          )
        : null;
    return switch (widget.loading) {
      final loading? => loading(percent),
      null => centered(TranscriptLoading(percent: percent)),
    };
  }

  /// The list, without its own scrollbar under a [Transcript.bottom]:
  /// OverBottom draws it.
  Widget _ownBar(BuildContext context, Widget list) =>
      widget.bottom == null ? list : withoutOwnScrollbar(context, list);

  /// The transcript's [column] with the Vim keys' cursor painted over it
  /// (VimCursorPainter): a block at 40% of the text's colour, a chip's
  /// ring in the focus ring's. Where it has no Vim keys, the column.
  Widget _withCursor(Tokens t, Widget column) => switch (_vim) {
    final vim? => CustomPaint(
      foregroundPainter: VimCursorPainter(
        vim,
        block: t.text.withValues(alpha: .4),
        ring: t.focus,
      ),
      child: column,
    ),
    null => column,
  };

  /// What's in the list (a code block's sideways scroll) with the app's
  /// scrollbars, as [behavior] had them above the list.
  Widget _codeBars(ScrollBehavior behavior, Widget child) =>
      widget.bottom == null ? child : ownScrollbars(behavior, child);
}
