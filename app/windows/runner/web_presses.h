#ifndef RUNNER_WEB_PRESSES_H_
#define RUNNER_WEB_PRESSES_H_

#include <windows.h>

// The user's own pointer presses on the web views (ADR 0179), which let a
// preview's click leave it: one navigation or window a press, as the
// Mac's preview allows, where WebView2's IsUserInitiated lets every one
// through for a while after a click. WebView2's windows belong to its
// browser process, so the app's window gets no mouse messages for them:
// a low-level mouse hook, on a thread of its own and only while a preview
// is open, notes the latest press of any button and its release, with
// where it was and whose window it hit: the user's, or one SendInput made
// (a remote-control or assistive tool's, as the Mac counts posted clicks),
// but not one a process of lower integrity made. Nothing else of the
// mouse is kept, and moves are passed on untouched.
class Presses {
 public:
  Presses() = default;
  ~Presses();

  Presses(const Presses&) = delete;
  Presses& operator=(const Presses&) = delete;

  // Watches for presses while there's a caller that asked (each Watch
  // undone by one Unwatch): a preview open. A hook Windows refuses notes
  // nothing, so nothing leaves.
  void Watch();
  void Unwatch();

  // Takes the latest press: whether it was at most a second ago (its
  // release counts as the press), not taken already, on a window of the
  // |browser| process, and, if that's one of |parent|'s child windows, at
  // a point inside |bounds| (|parent|'s client pixels). A window of the
  // browser's own outside the app (its context menu) holds for any view.
  // For a navigation WebView2 says the user started: if no press is
  // there, the hook is set again, as Windows removes one that's late
  // (LowLevelHooksTimeout) without a word.
  bool Take(DWORD browser, HWND parent, const RECT& bounds);

 private:
  static DWORD WINAPI Run(void* ready);

  int watchers_ = 0;
  HANDLE thread_ = nullptr;
  DWORD thread_id_ = 0;
};

#endif  // RUNNER_WEB_PRESSES_H_
