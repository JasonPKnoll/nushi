#include "web_presses.h"

#include <cstdint>
#include <mutex>

namespace {

// How long a press (or its release) lets a navigation leave, as the Mac's.
constexpr ULONGLONG kPressLasts = 1000;  // ms

// Asks the hook's thread to set its hook again.
constexpr UINT kRearm = WM_APP;

// The latest press, written by the hook's thread and taken on the
// window's, under |mu|.
struct Press {
  ULONGLONG at = 0;  // GetTickCount64 of the press, or of its release
  POINT point{};     // on the screen, in physical pixels
  HWND window = nullptr;
  DWORD process = 0;  // the window's
  bool taken = true;  // none yet
};

std::mutex mu;
Press latest;

LRESULT CALLBACK Hook(int code, WPARAM message, LPARAM data) {
  if (code == HC_ACTION) {
    const auto* m = reinterpret_cast<const MSLLHOOKSTRUCT*>(data);
    // One SendInput made counts (a remote-control or assistive tool's),
    // but not one a process of lower integrity made: a sandboxed one's.
    bool counts = !(m->flags & LLMHF_LOWER_IL_INJECTED);
    switch (counts ? message : 0) {
      case WM_LBUTTONDOWN:
      case WM_RBUTTONDOWN:
      case WM_MBUTTONDOWN:
      case WM_XBUTTONDOWN: {
        // WindowFromPoint sends nothing to another thread's windows, and
        // this thread has none: quick, as a hook must be.
        HWND window = WindowFromPoint(m->pt);
        DWORD process = 0;
        if (window) GetWindowThreadProcessId(window, &process);
        std::lock_guard<std::mutex> lock(mu);
        latest = {GetTickCount64(), m->pt, window, process, false};
        break;
      }
      case WM_LBUTTONUP:
      case WM_RBUTTONUP:
      case WM_MBUTTONUP:
      case WM_XBUTTONUP: {
        // A link opens on the release: a long press still counts.
        std::lock_guard<std::mutex> lock(mu);
        if (!latest.taken) latest.at = GetTickCount64();
        break;
      }
    }
  }
  return CallNextHookEx(nullptr, code, message, data);
}

HHOOK SetHook() {
  return SetWindowsHookExW(WH_MOUSE_LL, Hook, GetModuleHandleW(nullptr), 0);
}

}  // namespace

Presses::~Presses() {
  if (watchers_ > 0) {
    watchers_ = 1;
    Unwatch();
  }
}

DWORD WINAPI Presses::Run(void* ready) {
  MSG msg;
  // The thread's message queue, so Unwatch's WM_QUIT finds it.
  PeekMessageW(&msg, nullptr, WM_USER, WM_USER, PM_NOREMOVE);
  // Windows removes a hook that's late without a word: this thread, which
  // only notes presses, goes before the busier ones.
  SetThreadPriority(GetCurrentThread(), THREAD_PRIORITY_TIME_CRITICAL);
  HHOOK hook = SetHook();
  SetEvent(static_cast<HANDLE>(ready));
  while (GetMessageW(&msg, nullptr, 0, 0) > 0) {
    if (msg.message == kRearm) {
      if (hook) UnhookWindowsHookEx(hook);
      hook = SetHook();
    }
  }
  if (hook) UnhookWindowsHookEx(hook);
  return 0;
}

void Presses::Watch() {
  if (watchers_++ > 0) return;
  {
    std::lock_guard<std::mutex> lock(mu);
    latest = Press{};  // none from before
  }
  HANDLE ready = CreateEventW(nullptr, TRUE, FALSE, nullptr);
  if (ready == nullptr) return;
  thread_ = CreateThread(nullptr, 0, Run, ready, 0, &thread_id_);
  if (thread_) WaitForSingleObject(ready, 5000);
  CloseHandle(ready);
}

void Presses::Unwatch() {
  if (watchers_ == 0 || --watchers_ > 0 || thread_ == nullptr) return;
  PostThreadMessageW(thread_id_, WM_QUIT, 0, 0);
  WaitForSingleObject(thread_, 5000);
  CloseHandle(thread_);
  thread_ = nullptr;
  thread_id_ = 0;
}

bool Presses::Take(DWORD browser, HWND parent, const RECT& bounds) {
  std::lock_guard<std::mutex> lock(mu);
  if (latest.taken || GetTickCount64() - latest.at > kPressLasts) {
    // The user started it with no press noted: the hook may be gone.
    if (thread_id_) PostThreadMessageW(thread_id_, kRearm, 0, 0);
    return false;
  }
  if (browser == 0 || latest.process != browser) return false;
  if (IsChild(parent, latest.window)) {
    POINT at = latest.point;
    if (!ScreenToClient(parent, &at) || !PtInRect(&bounds, at)) return false;
  }
  latest.taken = true;
  return true;
}
