#ifndef RUNNER_APP_IDENTITY_H_
#define RUNNER_APP_IDENTITY_H_

#include <windows.h>

#include <string>

// Who Nushi is to Windows's shell (ADR 0178): the AppUserModelID its
// window, its taskbar button and its toasts go by, and the name and icon
// a toast and Settings › Notifications show for it. An app without a
// package has none of its own, so it registers one for the user.
struct AppIdentity {
  // The AppUserModelID.
  std::wstring id;
  // The name Windows shows for it.
  std::wstring name;
};

// This process's identity, the same for its whole run: `com.nushihq.Nushi`,
// or, with `NUSHI_DATA` set (a run on a data folder of its own), an id of
// that folder's own, so a development run's toasts are never another
// Nushi's.
const AppIdentity& NushiIdentity();

// Sets NushiIdentity's id on this process and registers its name and
// icon (the PNG beside the executable) under the user's
// `Software\Classes\AppUserModelId`. Called once, before the window is
// made: the id must be the process's before it shows anything.
void ClaimIdentity();

#endif  // RUNNER_APP_IDENTITY_H_
