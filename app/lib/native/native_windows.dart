import 'package:nushi/alerts/alerts_windows.dart';
import 'package:nushi/composer/clipboard_files_windows.dart';
import 'package:nushi/daemon/app_install_windows.dart';
import 'package:nushi/daemon/login_item_windows.dart';
import 'package:nushi/markdown/mermaid_windows.dart';
import 'package:nushi/native/conventions.dart';
import 'package:nushi/native/desktop_windows.dart';
import 'package:nushi/native/file_mode_windows.dart';
import 'package:nushi/native/native.dart';
import 'package:nushi/native/window_drag_windows.dart';
import 'package:nushi/settings/fonts_windows.dart';
import 'package:nushi/spelling/speller_windows.dart';
import 'package:nushi/web/web_views_windows.dart';

/// Windows's implementation of each native capability (ADR 0125, 0134):
/// Explorer, the shell's associations, the clipboard and the spell checker
/// (none without a dictionary for the user's language) through FFI; a
/// preview's page and the diagrams in WebView2s through the runner's
/// channel, a browser tab still a placeholder; notifications as toasts
/// the runner shows (ADR 0178); Start at login does nothing for now.
Native windowsNative() => Native(
  alerts: const WindowsAlertCenter(),
  clipboard: const WindowsClipboardFiles(),
  conventions: windowsConventions,
  desktop: const WindowsDesktop(),
  diagrams: const WindowsDiagrams(),
  fileModes: const WindowsFileModes(),
  fonts: const WindowsFonts(),
  install: WindowsAppInstall(),
  loginItem: const WindowsLoginItem(),
  speller: WindowsSpeller.open(),
  web: const WindowsWebViews(),
  window: const WindowsWindow(),
);
