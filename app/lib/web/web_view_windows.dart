import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:ui' show PlatformDispatcher;

import 'package:flutter/rendering.dart';
import 'package:flutter/scheduler.dart';
import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart';

import 'package:nushi/run_state.dart';
import 'package:nushi/theme/tokens.dart';

/// The runner's web views (`windows/runner/web_views.cpp`, ADR 0134).
const _channel = MethodChannel('nushi/webview');

/// One of the runner's WebView2s: a child window over the Flutter view,
/// placed where its [view] is laid out, shown while that is (not on an
/// offstage route or a hidden tab), hidden when it goes. It shows one page
/// ([load]); a navigation elsewhere is cancelled, and one the user started
/// comes to [onLeave]. One made for a browser tab (`tab`) goes where its
/// rules let it instead (`windows/runner/browser_tab.cpp`), and tells
/// [onTab] of it.
final class WebView2 {
  /// Asks the runner for a web view whose data is under [folder], filled
  /// with [background] until its page draws; a browser tab's, in the tabs'
  /// own profile, when [tab].
  new({required String folder, required Color background, bool tab = false})
    : id = _next++ {
    _views[id] = this;
    _listen();
    ready = _channel
        .invokeMethod<void>('make', {
          'id': id,
          'folder': folder,
          'background': background.toARGB32(),
          if (tab) 'tab': true,
        })
        .then((_) => true, onError: (Object _) => false);
  }

  static var _next = 1;
  static final Map<int, WebView2> _views = runMap();
  static var _listening = false;

  /// Its number, the runner's name for it.
  final int id;

  /// Whether the runner made it: false without the WebView2 runtime.
  late final Future<bool> ready;

  /// A navigation the user started (a click on a link, a new window) to an
  /// address this web view doesn't show, cancelled: for the app to open
  /// in the browser.
  void Function(String url)? onLeave;

  /// A main-frame navigation ended, at its address, loaded or not.
  void Function(String url, {required bool ok})? onFinished;

  /// What a browser tab's web view told of its page: its `method` (a load
  /// started or committed, a move, a failure, a refusal) and what it says.
  void Function(String method, Map<String, Object?> args)? onTab;

  bool _closed = false;
  Rect? _placed; // in the view's physical pixels, while shown

  /// The widget that holds its place: it fills what it's given, and the
  /// web view is put over it.
  // ignore: use_to_and_as_if_applicable, a view of it, not a conversion
  Widget view() => _Place(this);

  /// Serves [folder]'s files as `https://<host>/` (the runner's
  /// `web_files.cpp`), and none outside it: a file of a type it knows,
  /// inside [folder] once links are followed, only to the kind of request
  /// its type is for (a style to a stylesheet), never to fetch or XHR. A
  /// [page]'s documents (a preview's, not the app's own diagram page) get
  /// an opaque origin: no cookies, no storage, no reading another of them.
  Future<void> map(String host, String folder, {bool page = false}) =>
      _call('map', {'host': host, 'folder': folder, 'page': page});

  /// Shows [url], the one page it shows from now on.
  Future<void> load(String url) => _call('load', {'url': url});

  Future<void> reload() => _call('reload');

  /// Asks a browser tab's web view [method] (`browser_tab_calls.cpp`), its
  /// answer; null when it was never made or is closed.
  Future<T?> call<T>(String method, [Map<String, Object?>? args]) =>
      _invoke<T>(method, args);

  /// Removes every site's data from the browser tabs' profile under
  /// [folder] (the runner makes a web view of its own for it).
  static Future<void> clearTabs(String folder) =>
      _channel.invokeMethod<void>('clearData', {'folder': folder});

  /// Runs [js] in the page; its result, decoded from JSON (a promise's is
  /// `{}`: WebView2 doesn't wait for one).
  Future<Object?> script(String js) async {
    final json = await _invoke<String>('script', {'js': js});
    return json == null ? null : jsonDecode(json);
  }

  /// Puts it at [r] (physical pixels of the Flutter view), shown when
  /// [visible]: a hidden one is still laid out at that size.
  Future<void> bounds(Rect r, {required bool visible}) => _call('bounds', {
    'x': r.left.round(),
    'y': r.top.round(),
    'width': r.width.round(),
    'height': r.height.round(),
    'visible': visible,
  });

  void _place(Rect? r) {
    if (_closed || r == _placed) return;
    final was = _placed;
    _placed = r;
    if (r != null) {
      unawaited(bounds(r, visible: true).catchError((Object _) {}));
    } else if (was != null) {
      unawaited(bounds(was, visible: false).catchError((Object _) {}));
    }
  }

  /// Closes it: its page stops, and it's gone from the window.
  void close() {
    if (_closed) return;
    _closed = true;
    _views.remove(id);
    unawaited(_call('close').catchError((Object _) {}));
  }

  Future<void> _call(String method, [Map<String, Object?>? args]) =>
      _invoke<void>(method, args);

  Future<T?> _invoke<T>(String method, Map<String, Object?>? args) async {
    if (!await ready || _closed && method != 'close') return null;
    return await _channel.invokeMethod<T>(method, {'id': id, ...?args});
  }

  static void _listen() {
    if (_listening) return;
    _listening = true;
    _channel.setMethodCallHandler((call) async {
      final args = (call.arguments as Map).cast<String, Object?>();
      final view = _views[args['id']];
      if (view == null) return;
      final url = '${args['url'] ?? ''}';
      switch (call.method) {
        case 'leave':
          view.onLeave?.call(url);
        case 'finished':
          view.onFinished?.call(url, ok: args['ok'] == true);
        default:
          view.onTab?.call(call.method, args);
      }
    });
  }
}

/// Where a [WebView2] goes: a box that fills what it's given, and after
/// each frame puts the web view over itself, or hides it while its
/// subtree's tickers are off (an offstage route, a hidden tab), while
/// something an overlay draws over it covers any of it, or once it's gone.
class _Place extends LeafRenderObjectWidget {
  const new(this.web);

  final WebView2 web;

  @override
  RenderObject createRenderObject(BuildContext context) => _RenderPlace(
    web,
    ratio: View.of(context).devicePixelRatio,
    shown: TickerMode.valuesOf(context).enabled,
    overlays: _overlays(context),
  );

  @override
  void updateRenderObject(BuildContext context, _RenderPlace place) => place
    ..ratio = View.of(context).devicePixelRatio
    ..shown = TickerMode.valuesOf(context).enabled
    ..overlays = _overlays(context);

  /// The overlays [context] is in, the nearest first.
  static List<OverlayState> _overlays(BuildContext context) => [
    for (
      var o = context.findAncestorStateOfType<OverlayState>();
      o != null;
      o = o.context.findAncestorStateOfType<OverlayState>()
    )
      o,
  ];
}

class _RenderPlace extends RenderBox {
  new(
    this.web, {
    required this.ratio,
    required this.shown,
    required this.overlays,
  });

  final WebView2 web;
  double ratio;
  bool shown;
  List<OverlayState> overlays;
  bool _watching = false;

  @override
  bool get sizedByParent => true;

  @override
  Size computeDryLayout(BoxConstraints constraints) => constraints.biggest;

  @override
  void attach(PipelineOwner owner) {
    super.attach(owner);
    _watch();
  }

  @override
  void detach() {
    web._place(null);
    super.detach();
  }

  /// After each frame while attached, where it is now (a scroll or a
  /// slide moves it without a layout of its own).
  void _watch() {
    if (_watching) return;
    _watching = true;
    SchedulerBinding.instance.addPostFrameCallback((_) {
      _watching = false;
      if (!attached) return;
      _check();
      _watch();
    });
  }

  void _check() {
    if (!hasSize || !shown || size.isEmpty) return web._place(null);
    final at = localToGlobal(Offset.zero);
    if (_covered(at & size)) return web._place(null);
    web._place(at * ratio & size * ratio);
  }

  /// Whether anything an overlay paints over this one overlaps [box]
  /// (global): a later route (a dialog, the palette, a popup menu), an
  /// overlay portal's child (a menu, a tooltip) or a toast. Flutter draws
  /// under the web view's window, so the web view hides while one is up.
  bool _covered(Rect box) {
    for (final overlay in overlays) {
      if (!overlay.mounted) continue;
      final theater = overlay.context.findRenderObject();
      RenderObject? mine = this;
      while (mine != null && mine.parent != theater) {
        mine = mine.parent;
      }
      if (theater == null || mine == null) continue;
      var above = false;
      var covered = false;
      // The onstage entries in paint order, each followed by its overlay
      // portals' children.
      theater.visitChildrenForSemantics((entry) {
        if (covered) return;
        if (identical(entry, mine)) {
          above = true;
        } else if (above && _paintsOver(entry, box)) {
          covered = true;
        }
      });
      if (covered) return true;
    }
    return false;
  }
}

/// Whether a box [node] paints, or one under it, overlaps [box] (global),
/// past what isn't painted (an offstage child, one at zero opacity, an
/// indexed stack's others: what semantics passes over too, but for
/// semantics excluded).
bool _paintsOver(RenderObject node, Rect box) {
  if (node is RenderBox &&
      _paints(node) &&
      node.attached &&
      node.hasSize &&
      !node.size.isEmpty &&
      MatrixUtils.transformRect(
        node.getTransformTo(null),
        Offset.zero & node.size,
      ).overlaps(box)) {
    return true;
  }
  var found = false;
  void visit(RenderObject child) {
    if (!found && _paintsOver(child, box)) found = true;
  }

  if (node is RenderExcludeSemantics) {
    node.visitChildren(visit);
  } else {
    node.visitChildrenForSemantics(visit);
  }
  return found;
}

/// Whether [node] paints something of its own over its rectangle: text, a
/// picture, a fill, a shadowed shape, a painter, or a box with no children
/// (the app's drawn icons). Not a box that only sizes or places its child,
/// which an overlay's entry fills the window with (an empty toast layer's
/// `SizedBox.shrink`, a popup menu's clear barrier).
bool _paints(RenderBox node) => switch (node) {
  RenderParagraph() || RenderEditable() || RenderImage() => true,
  RenderDecoratedBox() ||
  RenderPhysicalModel() ||
  RenderPhysicalShape() => true,
  RenderCustomPaint(:final painter, :final foregroundPainter) =>
    painter != null || foregroundPainter != null,
  RenderObjectWithChildMixin() || ContainerRenderObjectMixin() =>
    // ColoredBox's (a dialog's barrier) is private to the widgets library.
    node.runtimeType.toString() == '_RenderColoredBox',
  _ => true,
};

/// The folder where the web views keep their data: beside Nushi's data
/// folder (`%LOCALAPPDATA%\Nushi.WebView2`), not in it. Chromium gives its
/// cache folders access entries of their own, and the daemon won't start
/// on a data folder with such an entry (ADR 0124); nor is the app's
/// folder writable once installed. A data folder named with a separator
/// at its end (`NUSHI_DATA=C:\nd\`) is the same folder: its trailing
/// separators go, or the web views' folder would be inside it.
String webViewFolder(String dataFolder) =>
    '${dataFolder.replaceFirst(RegExp(r'[\\/]+$'), '')}.WebView2';

/// The app's bundled mermaid assets (`assets/mermaid/`), as Flutter puts
/// them beside `nushi.exe`.
String mermaidFolder() =>
    '${File(Platform.resolvedExecutable).parent.path}'
    r'\data\flutter_assets\assets\mermaid';

/// The host the mermaid assets are served as, and their page's address.
const diagramHost = 'diagrams.nushi.example';
const diagramUrl = 'https://$diagramHost/mermaid.html';

/// What a web view shows before its page draws: the system's light or
/// dark ground, as the app starts in.
Color ground() =>
    (PlatformDispatcher.instance.platformBrightness == Brightness.dark
            ? Tokens.dark
            : Tokens.light)
        .base;
