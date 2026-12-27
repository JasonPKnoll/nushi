#ifndef RUNNER_TOAST_CLICKS_H_
#define RUNNER_TOAST_CLICKS_H_

#include <windows.h>

#include <functional>
#include <memory>
#include <string>

// The clicks on Nushi's toasts (ADR 0178). Windows sends a click on a
// toast of an app without a package to the COM class its
// AppUserModelID's registration names (`CustomActivator`), as a call to
// that class's INotificationActivationCallback::Activate: to this process
// while it runs and has the class registered, which this does for as
// long as it lives, else to the program the class's `LocalServer32`
// starts. Calls come on the thread that made this (the window's, a
// single-threaded apartment), through its message loop.
class ToastClicks {
 public:
  // A click's arguments: the clicked toast's `launch`.
  using Clicked = std::function<void(const std::wstring& arguments)>;

  // Registers |activator| for this process, sending each click to
  // |clicked|.
  ToastClicks(const CLSID& activator, Clicked clicked);
  ~ToastClicks();

  ToastClicks(const ToastClicks&) = delete;
  ToastClicks& operator=(const ToastClicks&) = delete;

 private:
  // Shared with the class's objects, which a caller may hold after this
  // is gone: empty from then on.
  std::shared_ptr<Clicked> clicked_;
  DWORD cookie_ = 0;
};

#endif  // RUNNER_TOAST_CLICKS_H_
