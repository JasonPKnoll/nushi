#ifndef RUNNER_LOGIN_START_H_
#define RUNNER_LOGIN_START_H_

// Start at login on Windows (ADR 0180): the Run key's value starts
// `nushi.exe -login`, which starts the daemon beside it and no window, as
// the Mac's launch agent opens only the daemon's helper.

// Whether the app was started that way: its one argument is -login.
bool IsLoginStart();

// Starts nushid.exe from this program's own folder, never from PATH,
// detached: with no console it starts itself again with one of no window,
// its stderr nushid.log (cmd/nushid/console_windows.go). It has the
// session's environment, as Linux's autostart entry gives the daemon. The
// process's exit code: EXIT_SUCCESS once it started.
int StartDaemonAtLogin();

#endif  // RUNNER_LOGIN_START_H_
