import 'dart:async';

import 'package:file_selector/file_selector.dart' show XFile;
import 'package:flutter/foundation.dart' show kIsWeb;
import 'package:flutter/services.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/context_cache.dart' show askSoonAfter;
import 'package:nushi/chats/rewind_picker.dart';
import 'package:nushi/composer/attached_files.dart';
import 'package:nushi/composer/code_box_guard.dart';
import 'package:nushi/composer/code_box_keys.dart';
import 'package:nushi/composer/command_mode.dart';
import 'package:nushi/composer/completions.dart';
import 'package:nushi/composer/composer_card.dart';
import 'package:nushi/composer/composer_field.dart';
import 'package:nushi/composer/composer_folded.dart';
import 'package:nushi/composer/composer_parts.dart';
import 'package:nushi/composer/composer_phone.dart';
import 'package:nushi/composer/composer_plus.dart';
import 'package:nushi/composer/composer_room.dart';
import 'package:nushi/composer/composer_ways.dart';
import 'package:nushi/composer/config_menus.dart';
import 'package:nushi/composer/config_picks.dart';
import 'package:nushi/composer/copy_command.dart';
import 'package:nushi/composer/draft.dart';
import 'package:nushi/composer/draft_cards.dart';
import 'package:nushi/composer/pasted_files.dart';
import 'package:nushi/composer/pickers.dart';
import 'package:nushi/composer/pinned_plan.dart';
import 'package:nushi/composer/queue.dart';
import 'package:nushi/composer/replies.dart';
import 'package:nushi/composer/run_text.dart';
import 'package:nushi/controls/settled.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/images/images.dart';
import 'package:nushi/keys/keys.dart';
import 'package:nushi/keys/vim_chat_keys.dart';
import 'package:nushi/motion/grow.dart';
import 'package:nushi/motion/motion.dart';
import 'package:nushi/settings/settings.dart';
import 'package:nushi/spelling/spell_check.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/transcript/chat_column.dart';
import 'package:nushi/transcript/plan_view.dart' show pinnedPlan;
import 'package:nushi/worktrees/worktree.dart';

/// What the assistant's box says while its chat is idle (ADR 0168).
const assistantHint =
    'Ask anything, or ask for a routine: every weekday morning, check my '
    'mail and calendar and offer to prep me.';

/// [assistantHint] on a phone, whose one-row box would cut it off at its
/// colon.
const assistantPhoneHint = 'Ask, or set up a routine';

/// The composer (ADR 0111): a card with a hairline and a soft shadow, the
/// text on top and one row of controls under it, inside the box. In the
/// row, "+" attaches files or photos (⌘U; ⌘V and dropping work too:
/// [attachFiles]), mentions a file or offers the commands ([PlusMenu]);
/// then the agent's pickers ([Pickers]); and at its end a round Send once
/// there is something to send, or while a turn runs Queue, Stop and send
/// and Stop ([SendButtons]). Reply cards and attached images
/// show above the text; the replies go first in the message. Under the
/// box, only a new chat's folder. A box too narrow for that row
/// ([Composer.pickersFrom]: a side chat's) is one row, the text between the
/// + and what sends it, with the pickers under the box; so is a phone's,
/// with what can be done with the text in words under it ([PhoneBox]).
/// On the phone Return starts a line and only the buttons send. On desktop
/// Enter sends (⌘⏎ stops and sends while a turn runs), ⇧⏎ starts a line,
/// or with "Enter starts a new line" on, Enter starts one and ⌘⏎ sends
/// (⇧⌘⏎ stops and sends; [isSendKey]); a `!` first runs the rest as a
/// command (command mode, `command_mode.dart`); `/` completes the
/// agent's commands and `@` the folder's files (sent as links); Up in an
/// empty box brings back the last prompt; a fence then ⇧⏎ makes a code
/// box (`code_box_keys.dart`, ADR 0169); Esc Esc lists your messages to
/// rewind to (on a Mac), or with the Vim keys on Esc moves into the
/// transcript (`vim_chat_keys.dart`). While a message is on its way back
/// to the box ([ChatState.rewinding]) the box is read-only and sends
/// nothing.
class Composer extends StatefulWidget {
  const new({
    required this.chat,
    required this.daemon,
    super.key,
    this.hint = 'Type / for commands',
    this.folder = false,
    this.commands = true,
    this.room,
    this.onPaste,
  });

  /// The chat; what's written is its draft, which outlives the box.
  final ChatState chat;
  final Daemon daemon;
  final String hint;

  /// Whether a chat without messages shows its folder under the box.
  final bool folder;

  /// Whether `!` first puts it in command mode, where [commandsHere]
  /// allows: not a side chat's, whose pane has no terminal panel to show a
  /// command's terminal in.
  final bool commands;

  /// On the phone, the height its screen has under its title and over its
  /// keyboard, which the composer shares with the chat ([PhoneRoom]).
  final double? room;

  /// Paste from the phone’s + menu, with the browser’s permission.
  final Future<void> Function(BuildContext, FocusNode)? onPaste;

  /// The narrowest box whose row holds the agent's pickers: the chat's at
  /// the narrowest window with the sidebar shown, not a side chat's or a
  /// phone's.
  static const pickersFrom = 400.0;

  @override
  State<Composer> createState() => _ComposerState();
}

class _ComposerState extends State<Composer> {
  /// Whether nothing can be sent before a model is picked: the agent built
  /// into Nushi (deshi) has none of its own. As the daemon has it, not as
  /// just picked, so that no message overtakes its model.
  bool get _needsModel =>
      (knownAgents[widget.chat.agent]?.builtIn ?? false) &&
      widget.chat.config.any((o) => o.category == 'model' && o.unpicked);

  /// The agent's menus: a send without a model opens the model's.
  final _menus = ConfigMenus();

  final _focus = FocusNode();
  final GlobalKey _box = GlobalKey(
    debugLabel: 'box',
  ); // the + menu opens over it
  // The text field moves into the row and out as the box crosses
  // [Composer.pickersFrom]: keyed, it's moved, not made again, so it keeps
  // its connection to the text input (a new one on a focused node opens
  // none, and typed keys went nowhere).
  final GlobalKey _field = GlobalKey(debugLabel: 'field');
  // What's over a phone's box keeps its state (a plan opened) as the
  // commands take its place.
  final GlobalKey _over = GlobalKey(debugLabel: 'over');
  late final Draft _draft = widget.chat.draft;
  late final ComposerText _text = _draft.text;
  late final _completions = Completions(widget.chat, widget.daemon);
  Set<String> get _mentions => _draft.mentions; // files picked with @
  late final Attachments _images = _draft.images;
  Timer? _esc; // a first Esc's time to be followed by a second
  bool _built = false; // the box has been built once
  bool _unfolded = false; // what a phone folds over the box shows, as asked

  @override
  void initState() {
    super.initState();
    _text
      ..drawsBoxes =
          !kIsWeb // the phone's box only sends prompts
      ..rowAbove = _rowAbove;
    _draft.addListener(_draftChanged);
    _replyCount = _draft.replies.value.length;
    _completions.addListener(_rebuild);
    widget.chat.rewinding.addListener(_rebuild);
    enterStartsLine.addListener(_rebuild); // the keys the hint names
    agentList.addListener(_rebuild); // and the agent
    widget.chat.takeBack.addListener(_takeBack);
    _takeBack(); // one taken back while the box wasn't there
    _pasted = pastedFiles.stream.listen(_paste);
    _draft
      ..typed = _typed
      ..focusBox = _takeFocus;
    // Text appended before the box was built (a side chat's quote).
    if (_draft.takeFocusAsked()) _focus.requestFocus();
  }

  void _takeFocus() {
    if (mounted) _focus.requestFocus();
  }

  /// A character typed elsewhere in the chat (ADR 0121): at the box's end,
  /// as if typed there, the focus with it. Not while it's locked.
  bool _typed(String c) {
    if (_locked) return false;
    // After a code box, on a line of its own: never glued to its fence.
    final t = _text.text;
    final after = _text.boxes.any((b) => b.end == t.length) ? '\n' : '';
    _setText('$t$after$c');
    return true;
  }

  /// Puts [text] in the box, the cursor at its end (on a line after a
  /// code box that ends it) and the focus there.
  void _setText(String text) {
    _text.value = lineAfterBox(
      TextEditingValue(
        text: text,
        selection: TextSelection.collapsed(offset: text.length),
      ),
      _text.boxesIn,
    );
    if (mounted) _focus.requestFocus();
  }

  late final StreamSubscription<List<XFile>> _pasted;

  /// Files pasted into the phone's page go to the box being typed in.
  void _paste(List<XFile> files) {
    if (!_focus.hasFocus || _locked) return;
    unawaited(attached(context, attachFiles(widget.chat, files)));
  }

  /// Builds again for what the box shows but doesn't hold: completions,
  /// the lock.
  void _rebuild() => setState(() {});

  bool get _locked => widget.chat.rewinding.value;

  /// How many cards are on the draft.
  int get _cards =>
      _images.value.length +
      _draft.files.value.length +
      _draft.replies.value.length +
      _draft.outputs.value.length +
      (_draft.toSubagent.value == null ? 0 : 1);

  int _replyCount = 0;

  /// The draft changed: a card added takes the focus to the box.
  void _draftChanged() {
    if (_draft.replies.value.length > _replyCount) _focus.requestFocus();
    setState(() => _replyCount = _draft.replies.value.length);
  }

  @override
  void dispose() {
    if (_draft.typed == _typed) _draft.typed = null;
    if (_draft.focusBox == _takeFocus) _draft.focusBox = null;
    if (_text.rowAbove == _rowAbove) _text.rowAbove = null;
    _draft.removeListener(_draftChanged);
    widget.chat.rewinding.removeListener(_rebuild);
    enterStartsLine.removeListener(_rebuild);
    agentList.removeListener(_rebuild);
    widget.chat.takeBack.removeListener(_takeBack);
    _esc?.cancel();
    unawaited(_pasted.cancel());
    _completions.dispose();
    _focus.dispose();
    super.dispose();
  }

  KeyEventResult _onKey(FocusNode _, KeyEvent e) {
    // Locked, ⏎ does nothing; the rest goes on to the read-only field and
    // the chat: moving, selecting, copying, Esc.
    if (_locked) {
      if (e is KeyUpEvent) return KeyEventResult.ignored;
      return isSendKey(e) || isLineKey(e)
          ? KeyEventResult.handled
          : KeyEventResult.ignored;
    }
    if (e is KeyUpEvent) return KeyEventResult.ignored;
    final key = e.logicalKey;
    final shift = HardwareKeyboard.instance.isShiftPressed;
    final esc = key == LogicalKeyboardKey.escape;
    if (esc && e is KeyRepeatEvent) return KeyEventResult.ignored;
    final second = esc && (_esc?.isActive ?? false);
    _esc?.cancel();
    _esc = null;
    // An Esc that closes the choices isn't the first of two.
    if (_completions.onKey(e, shift: shift)) return KeyEventResult.handled;
    if (vimBoxEsc(widget.chat, e) case final r?) return r; // ADR 0157
    final touch = TouchTargets.of(context);
    if (esc && !touch) {
      // Never in the assistant's chat (ADR 0168): no seam back to an
      // earlier session, as Rewind is offered nowhere else for it.
      if (second && !widget.daemon.isAssistantChat(widget.chat.id)) {
        unawaited(pickRewind(context, widget.daemon, widget.chat));
        return KeyEventResult.handled;
      }
      _esc = Timer(escEscWithin, () {});
      return KeyEventResult.ignored; // and goes on: it stops a turn
    }
    // The browser inserts a newline itself, as part of its undo history.
    final browser = kIsWeb && touch;
    if (!browser) {
      if (codeBoxKey(e, _text, field: _editable) case final r?) {
        return r;
      }
      final enter = enterKey(
        e,
        _text,
        touch ? null : () => unawaited(_send(now: sendNowHeld())),
      );
      if (enter == KeyEventResult.handled) return enter;
    }
    if (attachKey.accepts(e, HardwareKeyboard.instance)) {
      unawaited(_attach());
      return KeyEventResult.handled;
    }
    if (key == LogicalKeyboardKey.keyV && cmdPressed() && !kIsWeb) {
      // Text, if any, pastes as usual.
      unawaited(attached(context, pasteFiles(widget.chat)));
    }
    // Up alone: Up held with any modifier is another key's (⌥⌘↑ is
    // Previous chat's), and goes on.
    final keys = HardwareKeyboard.instance;
    if (key == LogicalKeyboardKey.arrowUp &&
        _text.text.isEmpty &&
        !keys.isShiftPressed &&
        !keys.isAltPressed &&
        !keys.isControlPressed &&
        !keys.isMetaPressed) {
      unawaited(_recall());
      return KeyEventResult.handled;
    }
    return browser
        ? KeyEventResult.skipRemainingHandlers
        : KeyEventResult.ignored;
  }

  EditableTextState? _editable() =>
      _focus.context?.findAncestorStateOfType<EditableTextState>();

  /// Whether [point], global, is above the middle of the field's row of
  /// the caret at [at]: where a click on a code box's fence row lands.
  bool? _rowAbove(int at, Offset point) {
    final e = _editable()?.renderEditable;
    if (e == null || !e.attached || !e.hasSize) return null;
    final row = e.getLocalRectForCaret(TextPosition(offset: at));
    return e.globalToLocal(point).dy < row.center.dy;
  }

  /// Up in an empty box: your last message back in it, with its files and
  /// the saved uploads, not another chat's (ADR 0170). A long last turn
  /// can start above a long chat's recent part: the pages back to its
  /// message first (ADR 0026).
  Future<void> _recall() async {
    final chat = widget.chat;
    bool mine(Item it) =>
        it.kind == ItemKind.ITEM_KIND_USER_MESSAGE && !it.hasFromChat();
    if (!chat.items.any(mine) && chat.older > 0) {
      await widget.daemon.loadOlder(chat, until: mine);
      if (!mounted || _text.text.isNotEmpty) return; // typed meanwhile
    }
    final last = chat.items.lastWhere(mine, orElse: Item.new);
    _restore(last.text, last.files, const []);
  }

  /// Add files or photos: the open panel (the phone's picker), then what
  /// was picked into the box.
  Future<void> _attach() async {
    if (_picking) return; // one panel at a time
    _picking = true;
    try {
      final picked = await pickFiles();
      if (picked.isEmpty || !mounted) return;
      await attached(context, attachFiles(widget.chat, picked));
      if (mounted) _focus.requestFocus();
    } on Object catch (e) {
      if (mounted) showError(context, e);
    } finally {
      _picking = false;
    }
  }

  /// The open panel is open ([_attach]).
  bool _picking = false;

  /// Puts a message back in the box, after what is there: its replies and
  /// its commands' outputs as cards, its text, its files (those its text
  /// mentions as @mentions, the others as file cards) and images.
  void _restore(String message, List<String> files, List<ImageData> images) {
    final (body, commands) = splitCommands(message);
    final (replies, text) = splitReplies(body);
    _draft.replies.value = [..._draft.replies.value, ...replies];
    _draft.outputs.value = [..._draft.outputs.value, ...sentOutputs(commands)];
    final folder = widget.chat.folder;
    for (final f in files) {
      if (mentionsPath(text, f)) {
        _mentions.add(f);
      } else {
        final card = AttachedFile.at(absoluteIn(folder, f));
        if (!_draft.files.value.contains(card)) {
          _draft.files.value = [..._draft.files.value, card];
        }
      }
    }
    _images.value = [..._images.value, ...images];
    final before = _text.text.trim();
    final all = [if (before.isNotEmpty) before, if (text.isNotEmpty) text];
    final back = all.join('\n\n');
    _setText(_text.commands ? asMessage(back) : back);
  }

  void _takeBack() {
    final m = widget.chat.takeBack.value;
    if (m == null) return;
    widget.chat.takeBack.value = null;
    final empty = _draft.isEmpty;
    _restoreMessage(m);
    widget.chat.broughtBack = empty && !_draft.isEmpty ? _draft.message : null;
  }

  /// Puts a message taken back in the box: one for a subagent stays for it,
  /// or, when Nushi can't tell which one (a replayed message), says so.
  void _restoreMessage(QueuedMessage m) {
    if (m.toSubagentStop) return; // a stop has nothing to edit
    _restore(m.text, m.files, m.images);
    if (m.toSubagent.isNotEmpty) {
      _draft.toSubagent.value = (m.toSubagent, m.toSubagentName);
    } else if (m.toSubagentName.isNotEmpty) {
      // After the frame: one taken back while the box was away comes from
      // initState, where the toasts can't be looked up yet.
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (!mounted) return;
        showError(
          context,
          'This message was for ${m.toSubagentName}: send it from its pane.',
        );
      });
    }
  }

  /// [act] on a queued message; nothing while the box is locked, nor once
  /// the message has gone, its pill still fading under the press.
  FutureOr<void> Function(QueuedMessage) _unlocked(
    Future<void> Function(QueuedMessage) act,
  ) =>
      (m) => _locked || !widget.chat.queue.any((q) => q.id == m.id)
      ? null
      : act(m);

  /// Takes a queued message back from the daemon, to edit unless [drop].
  Future<void> _unqueue(QueuedMessage m, {bool drop = false}) =>
      tryOrShow(context, () async {
        final r = await widget.daemon.client.unqueue(
          UnqueueRequest(chatId: widget.chat.id, id: m.id),
        );
        unawaited(widget.chat.outbox.release(r.message.images));
        widget.chat.outbox.forget(); // unsent: the offers above come back
        if (!drop) _restoreMessage(r.message);
      });

  /// Sends a queued message now, in place of the running turn (Stop and
  /// send), in one call: should the send fail, it stays in the queue.
  Future<void> _sendNow(QueuedMessage m) => tryOrShow(
    context,
    () => widget.daemon.client.unqueue(
      UnqueueRequest(chatId: widget.chat.id, id: m.id, sendNow: true),
    ),
  );

  /// Sends the box's message; while the agent works it waits in the
  /// chat's queue, or with [now] stops the turn and goes at once.
  Future<void> _send({bool now = false}) async {
    if (_locked) return;
    if (_text.commandMode) {
      await runBoxCommand(context, widget.chat, widget.daemon);
      return;
    }
    // Before any wait: a browser copies only straight from the tap.
    if (copyAsked(_text.text.trim()) case final n?) {
      _text.clear();
      await copyMessage(context, widget.chat, n);
      return;
    }
    if (_needsModel) return _menus.model.open();
    // What was pasted or dropped a moment ago goes with it.
    await _images.ready();
    final busy = widget.chat.busy;
    if (!_draft.hasMessage) return;
    final m = _draft.take();
    widget.chat.broughtBack = null;
    final text = m.text;
    final (paths, uploads) = sendable(m.files, widget.chat.folder);
    // The mentions still in the text, then the cards: one both is listed once.
    final mentioned = [
      for (final f in m.mentions)
        if (mentionsPath(text, f)) f,
    ];
    final files = [...mentioned, ...paths.where((p) => !mentioned.contains(p))];
    final chat = widget.chat;
    final message = withOutputs(withReplies(m.replies, text), m.outputs);
    // To an idle chat it shows in the transcript at once, faint until the
    // daemon's echo; not a queued one (a pill) nor one for a subagent.
    // Its images' echo, if it comes as references, shows these bytes;
    // those of one not shown are kept by their hash.
    chat.outbox.images = widget.daemon.images;
    // The assistant's offers above go at once, whether it shows or not;
    // one for a subagent goes to its session, not after the reply.
    final mark = m.toSubagent == null
        ? chat.outbox.answer(chat.items.lastOrNull?.id)
        : null;
    final shown = !busy && m.toSubagent == null && !chat.asleep
        ? chat.outbox.send(
            message,
            m.images,
            files: files, // uploads once saved
          )
        : null;
    if (shown == null) chat.outbox.hold(m.images);
    // The Context card asks again once it's done.
    if (m.toSubagent == null) askSoonAfter(chat.id, message);
    try {
      final r = await widget.daemon.sendPrompt(
        SendPromptRequest(
          chatId: widget.chat.id,
          text: message,
          files: files,
          images: m.images,
          uploads: uploads,
          queue: busy,
          now: now && widget.chat.started != null,
          toSubagent: m.toSubagent?.$1,
        ),
      );
      // A command the daemon ran (Claude's /plan) has no echo to wait for.
      if (shown != null) {
        r.ranCommand ? chat.outbox.ran(shown) : chat.outbox.sent(shown);
      }
      // No message in the chat: the offers above come back.
      if (r.ranCommand && mark != null) chat.outbox.unanswer(mark);
    } on Object catch (e) {
      // It fades out of the transcript as it goes back in the box.
      if (shown != null) {
        final still = mounted && reduceMotion(context);
        chat.outbox.unsend(shown, fade: still ? Duration.zero : Motion.exit);
      } else {
        unawaited(chat.outbox.release(m.images));
      }
      if (mark != null) chat.outbox.unanswer(mark);
      // Back in the draft (it outlives the box), before what was typed since.
      _draft.putBack(m);
      if (mounted) showError(context, e);
    }
  }

  @override
  Widget build(BuildContext context) {
    final chat = widget.chat;
    final touch = TouchTargets.of(context);
    // Buttons pop in once the box is there, not with it.
    final pop = _built;
    _built = true;
    final written = !_locked && _draft.hasMessage;
    _text.commands = widget.commands && commandsHere(context);
    final command = !_locked && _text.commandMode;
    return ChatColumn(
      child: Padding(
        padding: touch
            ? const EdgeInsets.fromLTRB(20, 4, 20, 4)
            : const EdgeInsets.fromLTRB(
                NushiTheme.gutter,
                4,
                NushiTheme.gutter,
                16,
              ),
        child: LayoutBuilder(
          builder: (context, room) {
            // The box's row holds the pickers where it's wide enough for
            // them beside its buttons; in a narrower box (a side chat's)
            // they stay under it, and on a phone at any width: its screen
            // is short on its side, under its keyboard.
            final roomy = !touch && room.maxWidth >= Composer.pickersFrom;
            final choosing = _completions.choices.isNotEmpty && !_locked;
            final cards = _cards > 0;
            final ways = touch
                ? PhoneWay.of(chat, written: written)
                : const <PhoneWay>[];
            final stopInMenu = ways.contains(PhoneWay.now) && !chat.stopping;
            final keyboardOpen =
                touch && MediaQuery.viewInsetsOf(context).bottom > 0;
            final phone = touch
                ? PhoneRoom.of(
                    context,
                    widget.room ?? MediaQuery.sizeOf(context).height,
                    width: room.maxWidth,
                    ways: ways,
                    options: chat.config.isNotEmpty,
                    keyboardOpen: keyboardOpen,
                    over:
                        choosing ||
                        chat.queue.isNotEmpty ||
                        pinnedPlan(chat.items) != null,
                    cards: cards,
                    choosing: choosing,
                    waits: chat.waiting,
                    unfolded: _unfolded,
                  )
                : null;
            final tight = phone?.tight ?? false;
            final foldOptions = phone?.foldOptions ?? false;
            if (!(phone?.folds ?? false)) _unfolded = false;
            final away = choosing || (phone?.folds ?? false) && !_unfolded;
            final pickers = Pickers(
              options: chat.config,
              picks: ConfigPicks.of(chat),
              onPick: (id, value) => widget.daemon.client.setConfigOption(
                SetConfigOptionRequest(
                  chatId: chat.id,
                  configId: id,
                  value: value,
                ),
              ),
              onClose: _focus.requestFocus,
              menus: _menus,
              onConnections:
                  !widget.daemon.remote &&
                      (knownAgents[chat.agent]?.builtIn ?? false)
                  ? () => widget.daemon.openSettings(section: .connections)
                  : null,
            );
            final plus = PlusMenu(
              box: _box,
              locked: _locked,
              onPaste: widget.onPaste == null
                  ? null
                  : () async {
                      if (_locked) return;
                      await widget.onPaste!(context, _focus);
                    },
              onStop: stopInMenu
                  ? () => stopTurn(context, chat, widget.daemon)
                  : null,
              options: foldOptions
                  ? _menus.rows(
                      context,
                      ConfigPicks.of(chat).shown(chat.config),
                    )
                  : const [],
              onAttach: () => unawaited(_attach()),
              onMention: () {
                _completions.mention();
                _focus.requestFocus();
              },
              // The focus first: taking it puts the cursor at the end, and
              // the commands want it after the slash.
              onSlash: () {
                _focus.requestFocus();
                _completions.slash();
              },
            );
            final send = SendButtons(
              chat,
              widget.daemon,
              written: written,
              pop: pop,
              // The words of Queue and Stop and send show where the row has
              // room for them.
              words: room.maxWidth >= SendButtons.wordsFrom,
              needsModel: _needsModel,
              onSend: _send,
              run: command ? runButton(_text.text, _send) : null,
            );
            final field = Focus(
              key: _field,
              onKeyEvent: _onKey,
              skipTraversal: true,
              child: ComposerField(
                chat,
                text: _text,
                focus: _focus,
                hint: boxHint(
                  chat,
                  idle: _needsModel
                      ? pickAModel
                      : widget.daemon.isAssistantChat(chat.id)
                      ? (touch ? assistantPhoneHint : assistantHint)
                      : touch
                      ? 'Message ${chat.agentName}'
                      : widget.hint,
                  locked: _locked,
                  touch: touch,
                ),
                locked: _locked,
                bleed: roomy ? 4 : 0, // into the card's padding
                pad: roomy ? 2 : 6,
                lines: phone?.lines,
              ),
            );
            final choices = GrowLine(
              child: choosing
                  ? ChoiceList(
                      _completions.choices,
                      _completions.picked,
                      onPick: _completions.accept,
                    )
                  : null,
            );
            // The lines over the box grow in and fold away (grow.dart).
            final over = [
              // Over the queue and the box, as Claude Code's to-dos.
              PinnedPlan(chat),
              GrowLine(
                child: chat.queue.isEmpty
                    ? null
                    : QueuePills(
                        chat,
                        daemon: widget.daemon,
                        came: pop,
                        onEdit: _unlocked(_unqueue),
                        onRemove: _unlocked((m) => _unqueue(m, drop: true)),
                        onSendNow: _unlocked(_sendNow),
                      ),
              ),
              // A problem's card, as wide as the box (docs/design.md's
              // Notice). The phone says it's trying again where the
              // transcript would be (phone/chat_screen.dart), and so
              // does the Mac while there's no transcript to show
              // (TranscriptLoading).
              GrowLine(
                child:
                    chat.loadError.isEmpty ||
                        widget.daemon.remote ||
                        !chat.loaded && chat.items.isEmpty
                    ? null
                    : Notice(
                        "Couldn't load the chat, trying again: "
                        '${chat.loadError}',
                        margin: const EdgeInsets.only(bottom: 6),
                      ),
              ),
            ];
            GrowLine drafted({required bool shown, bool inBox = true}) =>
                GrowLine(
                  child: shown
                      ? DraftCards(
                          _draft,
                          chat: chat,
                          daemon: widget.daemon,
                          onDone: _focus.requestFocus,
                          inBox: inBox,
                          came: pop,
                        )
                      : null,
                );
            Widget card(Widget child) => BoxCard(
              key: _box,
              focus: _focus,
              command: command,
              roomy: roomy,
              child: child,
            );
            final all = Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                if (phone != null)
                  ScrollsOver(
                    most: phone.most,
                    // Queued messages alone take a few rows of a tall
                    // screen, not all there is.
                    cap: tight || choosing || pinnedPlan(chat.items) != null
                        ? double.infinity
                        : QueuePills.rowsHigh,
                    // Asked for, they show from the first too.
                    fromTop: choosing || _unfolded,
                    give: Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        Offstage(
                          key: _over,
                          offstage: away,
                          // Back in the choices' place, under the finger
                          // that picked one.
                          child: Settled(
                            what: away,
                            child: Column(
                              crossAxisAlignment: CrossAxisAlignment.stretch,
                              children: [
                                ...over,
                                drafted(shown: cards && tight, inBox: false),
                              ],
                            ),
                          ),
                        ),
                        choices,
                      ],
                    ),
                    keep: card(
                      ScrollsOver(
                        most: phone.box,
                        give: drafted(shown: cards && !tight),
                        keep: PhoneBox(
                          chat,
                          widget.daemon,
                          plus: plus,
                          field: field,
                          written: written,
                          width: room.maxWidth,
                          pop: pop,
                          needsModel: _needsModel,
                          onSend: _send,
                          tight: tight,
                          stopInMenu: stopInMenu,
                          folded: phone.folds
                              ? FoldedOver(
                                  plan: pinnedPlan(chat.items) != null,
                                  queued: chat.queue.length,
                                  cards: _cards,
                                  open: _unfolded,
                                  onPressed: () =>
                                      setState(() => _unfolded = !_unfolded),
                                )
                              : null,
                        ),
                      ),
                    ),
                  )
                else ...[
                  ...over,
                  choices,
                  card(
                    Column(
                      crossAxisAlignment: CrossAxisAlignment.stretch,
                      children: [
                        drafted(shown: cards),
                        if (roomy) ...[
                          field,
                          const SizedBox(height: 10),
                          Row(
                            children: [
                              plus,
                              const SizedBox(width: 6),
                              Expanded(
                                child: command ? CommandLine(chat) : pickers,
                              ),
                              send,
                            ],
                          ),
                        ] else
                          // The text between the + and what sends it, on one
                          // row: a narrow box is often a short one too.
                          Row(
                            children: [
                              plus,
                              Expanded(child: field),
                              send,
                            ],
                          ),
                      ],
                    ),
                  ),
                ],
                if (!roomy && chat.config.isNotEmpty)
                  FoldedAway(
                    // Behind the + then, which opens these same menus.
                    folded: foldOptions,
                    child: Padding(
                      padding: EdgeInsets.only(top: touch ? 0 : 6),
                      child: pickers,
                    ),
                  ),
                // Hide the new chat's row with the keyboard, keeping its
                // folder watch so dismissing the keyboard needs no reload.
                if (widget.folder)
                  Visibility(
                    visible: !keyboardOpen,
                    maintainState: true,
                    child: EaseSize(
                      alignment: AlignmentDirectional.bottomStart,
                      child: chat.likelyFresh && !chat.archived
                          ? Padding(
                              padding: EdgeInsets.only(top: touch ? 4 : 10),
                              child: NewChatBar(
                                chat: chat,
                                daemon: widget.daemon,
                              ),
                            )
                          : const SizedBox(width: double.infinity),
                    ),
                  ),
              ],
            );
            // On a phone what's around the text is of it too: a tap on
            // Send, a queued message or a card's × is no tap elsewhere,
            // which puts the keyboard away (`phone/touch_outside.dart`).
            return touch ? TextFieldTapRegion(child: all) : all;
          },
        ),
      ),
    );
  }
}
