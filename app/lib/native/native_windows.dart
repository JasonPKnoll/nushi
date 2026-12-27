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

/// Windows uses FFI for Explorer, the shell's associations, the clipboard
/// and spell checking (with a dictionary for the user's language).
/// The runner hosts previews, diagrams and browser tabs in WebView2
/// (ADR 0134, 0176, 0179) and shows toasts (ADR 0178). Start at login
/// uses the user's Run key (ADR 0180).
Native windowsNative() => Native(
  alerts: const WindowsAlertCenter(),
  clipboard: const WindowsClipboardFiles(),
  conventions: windowsConventions,
  desktop: const WindowsDesktop(),
  diagrams: const WindowsDiagrams(),
  fileModes: const WindowsFileModes(),
  fonts: const WindowsFonts(),
  install: WindowsAppInstall(),
  loginItem: WindowsLoginItem(),
  speller: WindowsSpeller.open(),
  web: const WindowsWebViews(),
  window: const WindowsWindow(),
);
