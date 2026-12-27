import 'dart:async';

import 'package:nushi/agents/agent_mark.dart';
import 'package:nushi/agents/agents.dart';
import 'package:nushi/agents/trust_ask.dart';
import 'package:nushi/chats/chat.dart';
import 'package:nushi/controls/folder_button.dart';
import 'package:nushi/controls/widgets.dart';
import 'package:nushi/daemon/daemon.dart';
import 'package:nushi/flutter_ui.dart';
import 'package:nushi/phone/chats_screen.dart';
import 'package:nushi/phone/groups.dart';
import 'package:nushi/phone/history.dart';
import 'package:nushi/phone/phone.dart';
import 'package:nushi/phone/start_bar.dart';
import 'package:nushi/phone/start_failure.dart';
import 'package:nushi/phone/trust_dialog.dart';
import 'package:nushi/phone/ui.dart';
import 'package:nushi/theme/theme.dart';

/// Opens the New chat screen, on [folder] if given ('' for none); a chat
/// started there opens.
Future<void> newPhoneChat(
  BuildContext context,
  Phone phone, {
  String? folder,
}) => Navigator.of(context).push(
  MaterialPageRoute<void>(builder: (_) => NewChatScreen(phone, folder: folder)),
);

/// A new chat: an agent, and a folder (one of the chats', none, or a path
/// typed). It opens on the last of each, so the common one is a tap on
/// [StartBar], which stays under the lists and says what it would start.
///
/// A screen and not a sheet: the browser's back goes by the screens
/// ([PhoneHistory]), and the keyboard and the trust question are over it.
class NewChatScreen extends StatefulWidget {
  const new(this.phone, {super.key, this.folder});

  final Phone phone;

  /// The folder picked at first; the most recent one when null.
  final String? folder;

  @override
  State<NewChatScreen> createState() => _NewChatScreenState();
}

class _NewChatScreenState extends State<NewChatScreen> {
  late final Daemon _daemon = widget.phone.daemon!;
  // The folder asked for first, even when no live chat has it.
  late final List<String> _recent = {
    if (widget.folder case final f? when f.isNotEmpty) f,
    ...recentFolders(_daemon.chats.values),
  }.where((f) => !_daemon.isAssistantHome(f)).toList();
  late String _folder = widget.folder ?? _recent.firstOrNull ?? '';
  final _typed = TextEditingController();
  String? _picked; // the agent tapped, or started with

  /// The agent a chat starts with, as shown: the one tapped while it's
  /// offered, else the default among those offered ('' for none). It changes
  /// with a tap or the computer's agents ([_settle]), and not as a chat
  /// starts elsewhere, which nothing here would say.
  String _agent = '';

  /// The chats there were as this opened, whose last agent is the default.
  late final List<ChatState> _chats = [..._daemon.chats.values];

  /// The agents shown before "more" is asked for, in their own order.
  List<String> _front = const [];

  /// How often [_agent] became another without a tap: a press meant for the
  /// one before doesn't start this one.
  int _changes = 0;

  /// The agents offered: those installed on the computer, as the Mac's New
  /// chat dialog offers them (ADR 0037).
  static List<String> _offered() => [
    for (final a in agentList.value.values)
      if (installed(a)) a.name,
  ];
  bool _starting = false;
  bool _all = false; // every recent folder shows, as asked
  bool _allAgents = false;

  /// How many of them show at first; one more shows with them, as saying
  /// there's one more takes as much.
  int get _few => _recent.length == 6 ? 6 : 5;

  /// The most agents that all show at first; of more, [_fewAgents] do.
  static const _mostAgents = 4;
  static const _fewAgents = 3;

  TrustAsk? _asked; // the trust question shown, until answered
  String? _failure; // why the last start failed
  ModalRoute<Object?>? _page;

  /// Whether this is still a screen of the app's: not once it's going, as
  /// it slides away.
  bool get _here => mounted && (_page?.isActive ?? true);

  @override
  void initState() {
    super.initState();
    _settle();
    agentList.addListener(_heard);
    listAgents(_daemon.client).ignore(); // as they are now, as on the Mac
  }

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    _page = ModalRoute.of(context);
  }

  @override
  void dispose() {
    agentList.removeListener(_heard);
    // Backing out is a no: the start doesn't wait on a question gone.
    _asked?.decide(start: false);
    _typed.dispose();
    super.dispose();
  }

  /// The computer's agents came, or changed.
  void _heard() => setState(_settle);

  /// Takes the agent to start with, and those in front, from the ones
  /// offered now. Both stay as they are while they can.
  void _settle() {
    if (_starting) return; // what starts stays shown; again once it ends
    final offered = _offered();
    final to = offered.contains(_picked)
        ? _picked!
        : defaultAgent(_daemon, offered, chats: _chats);
    if (to != _agent) _changes++;
    _agent = to;
    if (offered.length <= _mostAgents) {
      _front = offered;
    } else if (_front.length != _fewAgents ||
        !_front.every(offered.contains) ||
        !_front.contains(to)) {
      final first = offered.take(_fewAgents).toList();
      _front = first.contains(to) ? first : [...first.take(_fewAgents - 1), to];
    }
  }

  /// A folder that brings code of its own asks first, as on the Mac, with
  /// each thing it runs, exactly: "Start anyway" approves them, or "Start
  /// with them" for an agent that can start without ([TrustAsk.holdsBack]).
  Future<bool> _trust(TrustAsk ask) {
    if (!_here) return Future.value(false);
    _asked = ask;
    unawaited(
      showDialog<({bool without})>(
        context: context,
        builder: (_) => TrustDialog(ask),
      ).then(
        (go) => ask.decide(start: go != null, without: go?.without ?? false),
      ),
    );
    return ask.answer.future;
  }

  /// The folder a chat starts in: the one typed, else the one picked.
  String get _chosen {
    final typed = _typed.text.trim();
    return typed.isEmpty ? _folder : typed;
  }

  /// Starts [agent] in [folder], which the bar showed as it was pressed. If
  /// either is another by now, the press was for what is no longer there.
  Future<void> _start(String agent, String folder) async {
    if (!_here || _starting) return;
    if (agent != _agent || folder != _chosen) return;
    // Done typing: what comes next has the keyboard's room.
    FocusScope.of(context).unfocus();
    setState(() {
      _starting = true;
      _failure = null;
      // Kept, so that after a failure Start tries the same again.
      _picked = agent;
    });
    try {
      final id = await _daemon.startChat(
        folder,
        agent,
        by: StartFor(ask: _trust, wanted: () => _here),
      );
      final chat = _daemon.chats[id];
      if (!_here || !mounted || chat == null) return;
      Navigator.of(context).pop();
      await openPhoneChat(context, widget.phone, chat);
    } on Object catch (e) {
      if (_here) setState(() => _failure = errorText(e));
    } finally {
      if (mounted) {
        setState(() {
          _starting = false;
          _settle();
        });
      }
    }
  }

  @override
  Widget build(BuildContext context) => PhoneScreen(
    title: 'New chat',
    body: Stack(
      fit: StackFit.expand,
      children: [
        // Whole, not a lazy list: a field typed in and what's picked are
        // there to scroll back to.
        SingleChildScrollView(
          padding: const EdgeInsets.only(bottom: 16),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.stretch,
            children: [_agents(), _folders()],
          ),
        ),
        if (_failure case final why?)
          StartFailure(why, onClose: () => setState(() => _failure = null)),
      ],
    ),
    bottom: (_) {
      final (agent, folder) = (_agent, _chosen);
      return StartBar(
        agent: agent,
        folder: folder,
        changes: _changes,
        starting: _starting,
        onStart: () => _start(agent, folder),
      );
    },
  );

  /// The row that shows the [count] more [what] there are.
  Widget _more(int count, String what, VoidCallback onTap) => PhoneRow(
    key: ValueKey('more $what'),
    onTap: onTap,
    minHeight: touch + 4,
    child: Padding(
      padding: const EdgeInsets.only(
        left: PhoneChoice.markWide + PhoneChoice.markGap,
      ),
      child: Text(
        '$count more $what',
        style: phoneText(context, color: NushiTheme.of(context).t.accentInk),
      ),
    ),
  );

  Widget _agents() {
    final agents = agentList.value;
    final offered = [
      for (final a in agents.values)
        if (installed(a)) a,
    ];
    final shown = [
      for (final a in offered)
        if (_allAgents || _front.contains(a.name)) a,
    ];
    final more = offered.length - shown.length;
    return PhoneGroup(
      title: 'Agent',
      dividerInset: 0,
      rows: [
        if (offered.isEmpty && agents.isNotEmpty)
          Padding(
            padding: const EdgeInsets.all(16),
            child: Text(
              'No agent is installed on your computer.',
              style: phoneText(
                context,
                color: NushiTheme.of(context).t.textSecondary,
              ),
            ),
          ),
        for (final a in shown)
          PhoneChoice(
            a.title,
            key: ValueKey(a.name),
            // Why it isn't ready, or why it didn't start before.
            detail: a.ready ? _daemon.cantStart[a.name] ?? '' : a.problem,
            mark: AgentMark(a.name),
            picked: _agent == a.name,
            onTap: _starting
                ? null
                : () => setState(() => _agent = _picked = a.name),
          ),
        if (more > 0)
          _more(more, 'agents', () => setState(() => _allAgents = true)),
      ],
    );
  }

  Widget _folders() {
    final t = NushiTheme.of(context).t;
    final typed = _typed.text.trim().isNotEmpty;
    Widget icon(IconData icon) => Icon(icon, size: 20, color: t.textSecondary);
    Widget folder(String f) {
      final (name, parent) = folderParts(f, scratch: f.isEmpty);
      return PhoneChoice(
        name,
        key: ValueKey(f),
        detail: parent,
        mark: icon(
          f.isEmpty ? Icons.folder_off_outlined : Icons.folder_outlined,
        ),
        picked: !typed && _folder == f,
        onTap: _starting
            ? null
            : () {
                FocusScope.of(context).unfocus(); // picked: no more typing
                setState(() {
                  _folder = f;
                  _typed.clear();
                });
              },
      );
    }

    final shown = _all ? _recent : _recent.take(_few).toList();
    final more = _recent.length - shown.length;
    return PhoneGroup(
      title: 'Folder',
      dividerInset: 0,
      rows: [
        for (final f in shown) folder(f),
        if (more > 0) _more(more, 'folders', () => setState(() => _all = true)),
        folder(''),
        Padding(
          padding: const EdgeInsets.fromLTRB(16, 8, 16, 10),
          child: TextField(
            controller: _typed,
            onChanged: (_) => setState(() {}),
            readOnly: _starting,
            autocorrect: false,
            enableSuggestions: false,
            // Its label too, clear of the bar under it.
            scrollPadding: const EdgeInsets.all(16),
            style: phoneText(context),
            decoration: const InputDecoration(
              hintText: 'Another folder: /Users/you/project',
              hintMaxLines: 1,
            ),
          ),
        ),
      ],
    );
  }
}
