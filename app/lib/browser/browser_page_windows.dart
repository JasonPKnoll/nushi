import 'dart:async';
import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:flutter/widgets.dart';
import 'package:nushi/browser/browser_address.dart';
import 'package:nushi/browser/browser_local.dart';
import 'package:nushi/browser/browser_page.dart';
import 'package:nushi/daemon/daemon.dart' show dataDir;
import 'package:nushi/preview/preview_entry.dart';
import 'package:nushi/settings/settings.dart' show localNetworkSites;
import 'package:nushi/theme/tokens.dart';
import 'package:nushi/web/outside_page.dart';
import 'package:nushi/web/web_find.dart';
import 'package:nushi/web/web_page.dart';
import 'package:nushi/web/web_view_windows.dart';

// A browser tab's page on Windows (ADR 0094, 0176): a WebView2 of the
// runner's made for a tab (`windows/runner/browser_tab.cpp`). WebView2 asks
// of each navigation and request at once, so the runner keeps the tab's
// rules (`browser_rules.cpp`, the port of `browser_navigation.dart` and
// `browser_local.dart`); this tells it the sites let through and what the
// user asked for, and follows what it tells of the page.

/// A WebView2 for a browser tab: web pages only, a site's kept off this
/// computer and the local network unless the user let it through
/// ([localNetworkSites]) or asked for the load, no window a script opens by
/// itself (a link with a target loads in the tab), no web messages or host
/// objects (nothing from the page reaches Nushi). Its profile is the tabs'
/// own, kept, apart from the previews' (docs/security/web-views.md). It
/// tells [tab] its address as loads commit ([PageAddress]) and its title;
/// without the WebView2 runtime (or one too old to keep the page off the
/// local network) it's the placeholder that opens the page in the browser
/// ([OutsideTab]); it loads nothing if the runner can't take the sites let
/// through.
class WindowsTab implements BrowserHost {
  new(this.tab) : _page = PageAddress(tab), _outside = OutsideTab(tab) {
    _web.onTab = _told;
    _ready = _web.ready.then((made) async {
      if (!_gone) _made.value = made;
      if (!made) throw StateError('no web view');
      await _sites();
    })..ignore(); // its error is open's to meet, not the zone's
    localNetworkSites.addListener(_sitesChanged);
  }

  final BrowserTab tab;
  final PageAddress _page;
  final OutsideTab _outside;
  final _web = WebView2(
    folder: webViewFolder(dataDir),
    background: Tokens.light.base, // a page's own ground, as a browser's
    tab: true,
  );
  late final Future<void> _ready;
  final _made = ValueNotifier<bool?>(null);
  final _canBack = ValueNotifier<bool>(false);
  final _canForward = ValueNotifier<bool>(false);
  final _failed = ValueNotifier<PageFailure?>(null);
  final _blocked = ValueNotifier<Uri?>(null);
  // A load has committed: until one does there's no page to reload (a
  // first load that failed leaves none), and Reload opens the tab's address.
  bool _loaded = false;
  bool _gone = false; // disposed: the view's last events change nothing

  /// Its web view (a test drives the runner's side through it).
  @visibleForTesting
  WebView2 get web => _web;

  @override
  ValueListenable<bool> get canBack => _canBack;
  @override
  ValueListenable<bool> get canForward => _canForward;
  @override
  ValueListenable<PageFailure?> get failed => _failed;
  @override
  ValueListenable<Uri?> get blockedLocal => _blocked;

  /// None yet: the find's script is WebKit's (ADR 0143).
  @override
  PageFinder? get finder => null;

  @override
  Widget view(BuildContext context) => ListenableBuilder(
    listenable: Listenable.merge([_made, _failed]),
    builder: (context, _) {
      if (_made.value == false) return _outside.view(context);
      // The native child window would cover BrowserPane's failure message
      // in the same Flutter Stack. Detach its placement until the retry.
      if (_failed.value != null) return const SizedBox.shrink();
      return _web.view();
    },
  );

  @override
  Future<void> open(Uri url) async {
    if (!inBrowserTab(url)) return;
    // A download or a refused redirect leaves the old page interactive.
    // Keep its address in the bar until another page commits. On the first
    // load there is no page yet and Reload needs the requested address.
    if (!_loaded) tab.address.value = '$url';
    try {
      await _ready;
    } on Object {
      if (!_gone && (_made.value ?? true)) {
        _failed.value = (
          kind: PageFailureKind.unreachable,
          reason: _unwatched,
          url: '$url',
        );
      }
      return;
    }
    // Closed while the sites went to the runner: the page would run unseen.
    if (_gone) return;
    // The runner takes it as the user's ask: it may go to the local network.
    await _web.call<void>('open', {'url': '$url'});
  }

  static const _unwatched =
      'Nushi couldn’t keep this tab’s page off your local network, so it '
      'loads nothing.';

  @override
  Future<Uint8List> snapshot() async {
    await _ready;
    final png = await _web.call<Uint8List>('snapshot');
    if (png == null) throw StateError('The page gave no picture');
    return png;
  }

  @override
  Future<void> reload() async {
    if (!_loaded) {
      if (Uri.tryParse(tab.address.value) case final url?) await open(url);
      return;
    }
    await _step(0);
  }

  @override
  Future<void> back() => _step(-1);

  @override
  Future<void> forward() => _step(1);

  /// Back, Forward or Reload ([by] -1, 1 or 0), asked by the user: the load
  /// of the history item it goes to may go to a local address (the runner's
  /// `NavigationSource`). With no item to go to, Back and Forward do
  /// nothing; when WebView2 can't say which, the load goes unasked.
  Future<void> _step(int by) async {
    String? to;
    var known = true;
    try {
      to = historyItem(await _web.call<String>('history') ?? '', by);
    } on Object {
      known = false;
    }
    if (_gone || (known && to == null && by != 0)) return;
    await _web.call<void>('step', {'by': by, 'url': ?to});
  }

  /// Tells the runner the sites let reach the local network, as they are
  /// now (only those a rule can hold, [allowableHost]).
  Future<void> _sites() => _web.call<void>('sites', {
    'hosts': [
      for (final h in localNetworkSites.value)
        if (allowableHost(h)) h,
    ],
  });

  /// The sites let reach the local network changed: the runner's follow. If
  /// they can't, the page goes, rather than keep the sites it had.
  void _sitesChanged() => unawaited(
    _ready.then((_) => _sites()).catchError((Object _) {
      if (_gone || _made.value != true) return;
      // A blank navigation would clear the failure on 'started' and
      // leave the view available for another load with the old rules.
      _web.close();
      _canBack.value = false;
      _canForward.value = false;
      _failed.value = (
        kind: PageFailureKind.unreachable,
        reason: _unwatched,
        url: tab.address.value,
      );
    }),
  );

  /// What the runner told of the page (`browser_tab.cpp`).
  void _told(String method, Map<String, Object?> args) {
    if (_gone) return;
    final url = switch (args['url']) {
      final String u => u,
      _ => '',
    };
    switch (method) {
      case 'started':
        _failed.value = null;
      case 'committed':
        _loaded = true;
        _page.committed(url);
      case 'changed':
        _page.changed(url);
      case 'moved':
        tab.title.value = switch (args['title']) {
          final String t => t,
          _ => '',
        };
        _canBack.value = args['back'] == true;
        _canForward.value = args['forward'] == true;
      case 'failed':
        final status = switch (args['status']) {
          final int s => s,
          _ => 0,
        };
        _failed.value = (
          kind: failureKind(status),
          reason: failureReason(status),
          url: url.isEmpty ? tab.address.value : url,
        );
      case 'download':
        // Its load ended as aborted first: it wasn't the page failing.
        if (_failed.value?.url == url) _failed.value = null;
      case 'blocked':
        // Set again even for the same address: the pane says so each time.
        _blocked
          ..value = null
          ..value = Uri.tryParse(url);
      case 'mail':
        if (Uri.tryParse(url) case final mail?) {
          unawaited(openInBrowser(mail).catchError((_) {}));
        }
    }
  }

  @override
  void dispose() {
    _gone = true;
    localNetworkSites.removeListener(_sitesChanged);
    _web.close(); // its page stops with it
    _outside.dispose();
    _made.dispose();
    _canBack.dispose();
    _canForward.dispose();
    _failed.dispose();
    _blocked.dispose();
  }
}

/// The address of the history item [by] steps from the current one in
/// [json], Chromium's `Page.getNavigationHistory` answer (`currentIndex`,
/// `entries`, each with its `url`), or null when there's none. Throws when
/// [json] isn't such an answer: WebView2 couldn't say.
String? historyItem(String json, int by) {
  final answer = jsonDecode(json);
  if (answer case {
    'currentIndex': final int at,
    'entries': final List<Object?> entries,
  }) {
    final i = at + by;
    if (i < 0 || i >= entries.length) return null;
    return switch (entries[i]) {
      {'url': final String url} => url,
      _ => null,
    };
  }
  throw const FormatException('Not a navigation history');
}

/// What WebView2's `COREWEBVIEW2_WEB_ERROR_STATUS` [status] says went wrong
/// with a page that didn't load.
PageFailureKind failureKind(int status) => switch (status) {
  // The common name, a date, revoked, invalid.
  1 || 2 || 4 || 5 => PageFailureKind.badCertificate,
  // A client certificate's errors.
  3 => PageFailureKind.insecure,
  _ => PageFailureKind.unreachable,
};

/// WebView2's [status] in words, for under the pane's heading (WebView2
/// gives no reason of its own, as WebKit does).
String failureReason(int status) => switch (status) {
  1 => 'The certificate is for another site.',
  2 => 'The certificate has expired.',
  3 => 'The site asked for a client certificate, which Nushi doesn’t send.',
  4 => 'The certificate has been revoked.',
  5 => 'The certificate isn’t trusted.',
  6 => 'The server can’t be reached.',
  7 => 'The server took too long to answer.',
  8 => 'The server’s answer couldn’t be read.',
  9 => 'The connection was stopped.',
  10 => 'The connection was reset.',
  11 => 'You’re offline.',
  12 => 'Couldn’t connect to the server.',
  13 => 'The site’s address couldn’t be found.',
  15 => 'The page redirected somewhere it can’t go.',
  17 => 'The server asks for a sign-in, which a tab doesn’t answer.',
  18 => 'The proxy asks for a sign-in.',
  _ => 'The page didn’t load.',
};
