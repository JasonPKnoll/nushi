import 'dart:async';
import 'dart:math' as math;

import 'package:nushi/chats/chat.dart';
import 'package:nushi/chats/chat_files.dart';
import 'package:nushi/chats/fork_chat.dart';
import 'package:nushi/composer/composer.dart';
import 'package:nushi/controls/folder_button.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/gen/nushi/v1/nushi.pb.dart';
import 'package:nushi/github/github_link_chip.dart';
import 'package:nushi/phone/artifacts_screen.dart';
import 'package:nushi/phone/chat_sheet.dart';
import 'package:nushi/phone/chats_screen.dart';
import 'package:nushi/phone/connection_bar.dart';
import 'package:nushi/phone/inbox_parts.dart' show NotConnected;
import 'package:nushi/phone/new_chat_screen.dart';
import 'package:nushi/phone/paste.dart';
import 'package:nushi/phone/phone.dart';
import 'package:nushi/phone/phone_title.dart';
import 'package:nushi/phone/preview_screen.dart';
import 'package:nushi/phone/transcript_skeleton.dart';
import 'package:nushi/phone/ui.dart';
import 'package:nushi/preview/preview.dart';
import 'package:nushi/theme/theme.dart';
import 'package:nushi/transcript/file_links.dart' show fileLinkRefusal;
import 'package:nushi/transcript/jump_chip.dart';
import 'package:nushi/transcript/opened_asks.dart';
import 'package:nushi/transcript/transcript.dart';
import 'package:nushi/transcript/transcript_loading.dart' show awaitsTranscript;
import 'package:nushi/transcript/turn_status.dart';

export 'package:nushi/phone/transcript_skeleton.dart' show TranscriptSkeleton;

/// A chat on the phone: the Mac's transcript (messages, tool rows
/// collapsed, plans, subagents, answerable prompts and questions) and its
/// composer (send, queue, stop and send, stop); Artifacts in its bar lists
/// the files it wrote, to preview. The assistant's chat (ADR 0168) is
/// titled "Assistant", as its row is.
class ChatScreen extends StatelessWidget {
  const new(this.phone, this.chat, {super.key});

  final Phone phone;
  final ChatState chat;

  @override
  Widget build(BuildContext context) {
    final daemon = phone.daemon!;
    // Read here, above the screen's Scaffold, whose body has the keyboard
    // taken out.
    final media = MediaQuery.of(context);
    final typing = media.viewInsets.bottom > 0;
    final roomy = phoneRoomy(context);
    final assistant = daemon.isAssistantChat(chat.id);
    return ListenableBuilder(
      listenable: Listenable.merge([chat, daemon]),
      builder: (context, _) => PhoneScreen(
        title: assistant ? 'Assistant' : chat.shownTitle,
        under: _under(assistant: assistant),
        actions: [
          if (chatFilesOf(chat).isNotEmpty)
            ListenableBuilder(
              listenable: chat.opened,
              builder: (context, _) => ArtifactsAction(
                chatArtifacts(chat, pins: false).recent.length,
                onTap: () => ArtifactsScreen.open(context, daemon, chat),
              ),
            ),
          PhoneIcon(
            Icons.more_horiz,
            label: 'Chat',
            // design: the sheet waits on the user; a fork says its own wait
            onTap: () => unawaited(
              showChatSheet(
                context,
                daemon,
                chat,
                onFork: () => unawaited(_fork(context, daemon)),
              ),
            ),
          ),
        ],
        body: LayoutBuilder(
          builder: (context, box) {
            final h = box.maxHeight;
            Widget status(Widget? jump) => TurnFoot(chat, jump: jump, most: h);
            return Column(
              crossAxisAlignment: CrossAxisAlignment.stretch,
              children: [
                atMost(
                  h * 0.6,
                  // Over the keyboard with little room, in a line, as the
                  // chats have it: what's typed and read needs the rest.
                  typing && !roomy
                      ? daemon.connected
                            ? const SizedBox.shrink()
                            : const NotConnected()
                      : Column(
                          crossAxisAlignment: CrossAxisAlignment.stretch,
                          children: [
                            ConnectionBar(phone),
                            // A call the daemon lacks still says the same.
                            if (!typing) OldDaemonBar(phone),
                          ],
                        ),
                ),
                Expanded(
                  child: _Body(
                    chat,
                    status: status,
                    transcript: (afterSkeleton) => Previews(
                      open: (path) =>
                          PreviewScreen.open(context, daemon, chat, path),
                      refusal: (path) => fileLinkRefusal(daemon, chat, path),
                      folder: chat.folder,
                      // Link chips, a tap opens the address as any link
                      // does; no linking on the phone (ADR 0117).
                      child: GitHubLinks(
                        daemon: daemon,
                        child: Transcript(
                          chat: chat,
                          daemon: daemon,
                          header: chat.older > 0 ? Earlier(daemon, chat) : null,
                          onReply:
                              chat.archived || (chat.sessionGone && !assistant)
                              ? null
                              : chat.draft.addReply,
                          loading: (percent) =>
                              TranscriptSkeleton(chat, percent: percent),
                          loadingAtOnce: afterSkeleton,
                          foot: status,
                        ),
                      ),
                    ),
                  ),
                ),
              ],
            );
          },
        ),
        bottom: chat.archived
            ? null
            // The assistant's next message rolls a gone session to a
            // fresh one (ADR 0168), as on the Mac: its box stays.
            : chat.sessionGone && !assistant
            ? (_) => ExpiredBar(phone, chat)
            : (room) => Padding(
                // The home indicator's room is room enough.
                padding: EdgeInsets.only(
                  bottom: MediaQuery.paddingOf(context).bottom > 0 ? 0 : 6,
                ),
                // The Scaffold removed the keyboard inset from its body.
                // The composer's menus open over the whole screen.
                child: MediaQuery(
                  data: media,
                  child: Composer(
                    chat: chat,
                    daemon: daemon,
                    folder: !assistant,
                    room: room,
                    onPaste: (context, focus) =>
                        pasteInto(chat, context, focus),
                  ),
                ),
              ),
      ),
    );
  }

  /// What the title says the chat is of: its project's name, as its row in
  /// the inbox has it, and its worktree's branch, from what the app holds;
  /// first that it's archived, which nothing else on the screen says. None
  /// for the assistant's, whose home is no folder the user picked.
  List<TitleDetail> _under({required bool assistant}) => [
    if (chat.archived)
      (icon: Icons.archive_outlined, words: 'Archived', label: 'State'),
    if (!assistant) ...[
      (
        icon: Icons.folder_outlined,
        words: folderParts(chat.home, scratch: chat.scratch).$1,
        label: 'Project',
      ),
      if (chat.worktree?.branch case final branch? when branch.isNotEmpty)
        (icon: Icons.account_tree_outlined, words: branch, label: 'Branch'),
    ],
  ];

  /// [child], a bar around the transcript, at its own height up to [max]:
  /// taller (a bar's words in large text, on a small phone), it scrolls,
  /// and the transcript keeps the rest.
  static Widget atMost(double max, Widget child) => ConstrainedBox(
    constraints: BoxConstraints(maxHeight: max),
    // Not the screen's own scroll, which is the transcript's.
    child: SingleChildScrollView(primary: false, child: child),
  );

  /// Forks the chat and shows the fork on a screen of its own, over this
  /// one; the toast's Undo comes back to this one, if it's still open.
  Future<void> _fork(BuildContext context, Daemon daemon) async {
    final here = ModalRoute.of(context);
    final navigator = Navigator.of(context);
    final fork = await forkChat(
      context,
      daemon,
      chat,
      select: false,
      back: () {
        if (here != null && here.isActive) {
          navigator.popUntil((r) => r == here);
        }
      },
    );
    if (fork != null && context.mounted) {
      await openPhoneChat(context, phone, fork);
    }
  }
}

/// Under the transcript: what the turn does ([TurnStatus]), and while the
/// agent waits on an answer, [jump] (Jump to latest) at its end, clear of
/// the prompt's buttons over it. The jump's room is kept as long as it
/// waits, so nothing moves as the button comes and goes with a scroll, but
/// where hardly any of the chat shows only while the button does.
class TurnFoot extends StatelessWidget {
  const new(this.chat, {required this.jump, required this.most, super.key});

  final ChatState chat;
  final Widget? jump;

  /// The height of the room the transcript and this share.
  final double most;

  /// From this [most], which leaves the chat as much, the jump's room is
  /// there before it is.
  static const double _keepsJump = 2 * touch;

  @override
  Widget build(BuildContext context) {
    // The screen's room is the box's: the line folds between turns.
    final line = TurnStatus(chat, keepsRoom: false);
    final waits = chat.waiting;
    // A line whole, or none where the box and the keyboard leave no room
    // for one; what waits on the user always says so.
    final least = waits ? touch : MediaQuery.textScalerOf(context).scale(26);
    return ChatScreen.atMost(
      // And some of the chat over it, a line at least.
      waits || most >= least * 2.2
          ? math.min(most, math.max(least, most * 0.3))
          : 0,
      // The same row waiting or not, so the line keeps its state.
      Row(
        children: [
          Expanded(child: line),
          SizedBox(
            // With little room, only once there's a jump: the chat it goes
            // to needs it more till then.
            height: !waits
                ? 0
                : most < _keepsJump
                ? null
                : touch,
            // Its face's edge on the column's, its target around it.
            width: waits ? touch + 20 - (touch - JumpChip.round) / 2 : 0,
            child: Align(
              alignment: Alignment.centerLeft,
              heightFactor: 1,
              child: jump,
            ),
          ),
        ],
      ),
    );
  }
}

/// In place of the composer for a chat whose agent deleted its session, as
/// the Mac has it: read-only (a message would fail), with a new chat in
/// its folder.
class ExpiredBar extends StatelessWidget {
  const new(this.phone, this.chat, {super.key});

  final Phone phone;
  final ChatState chat;

  @override
  Widget build(BuildContext context) {
    final t = NushiTheme.of(context).t;
    return Container(
      decoration: BoxDecoration(
        border: Border(top: BorderSide(color: t.line)),
      ),
      padding: const EdgeInsets.fromLTRB(16, 8, 8, 8),
      child: Row(
        spacing: 8,
        children: [
          Icon(Icons.history_toggle_off, size: 16, color: t.textMuted),
          Expanded(
            child: Text(
              chat.items.any((it) => it.kind != ItemKind.ITEM_KIND_NOTICE)
                  ? 'Read-only: Nushi’s copy of the transcript.'
                  : 'Read-only.',
              style: phoneText(context, color: t.textSecondary, size: 14),
            ),
          ),
          PhoneLink(
            'New chat here',
            onTap: () => newPhoneChat(
              context,
              phone,
              folder: chat.scratch ? '' : chat.folder,
            ),
          ),
        ],
      ),
    );
  }
}

/// Above a chat's recent part: how many items come before it, and a tap
/// (or scrolling up) takes the next page.
class Earlier extends StatelessWidget {
  const new(this.daemon, this.chat, {super.key});

  final Daemon daemon;
  final ChatState chat;

  @override
  Widget build(BuildContext context) {
    final n = chat.older;
    return SizedBox(
      height: touch,
      child: Center(
        child: chat.loadingOlder
            ? const PhoneSpinner()
            : PhoneLink(
                n == 1 ? '1 earlier item' : '$n earlier items',
                onTap: () => daemon.loadOlder(chat),
              ),
      ),
    );
  }
}

/// The chat's transcript ([transcript]), its skeleton until the snapshot
/// is in. The transcript's own look while it can't be seen is the same
/// skeleton: after this one it shows at once, so the two follow with no
/// blank or move between; a chat opened loaded waits as the Mac does, so
/// a short fill to where it was left never flashes it. The turn's [status]
/// is under either.
class _Body extends StatefulWidget {
  const new(this.chat, {required this.status, required this.transcript});

  final ChatState chat;
  final Widget Function(Widget? jump) status;
  final Widget Function(bool afterSkeleton) transcript;

  @override
  State<_Body> createState() => _BodyState();
}

class _BodyState extends State<_Body> {
  bool _skeleton = false; // the skeleton showed

  /// The prompts there were as the transcript first showed. Kept here, as
  /// an empty chat's transcript goes while the chat loads again.
  Set<String>? _asks;

  @override
  Widget build(BuildContext context) {
    final chat = widget.chat;
    if (!chat.loaded && chat.items.isEmpty) {
      _skeleton = true;
      return Column(
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          Expanded(child: TranscriptSkeleton(chat)),
          widget.status(null),
        ],
      );
    }
    if (!awaitsTranscript(chat)) _asks ??= OpenedAsks.of(chat);
    return OpenedAsks(ids: _asks, child: widget.transcript(_skeleton));
  }
}
