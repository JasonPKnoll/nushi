#ifndef RUNNER_TASKBAR_BADGE_H_
#define RUNNER_TASKBAR_BADGE_H_

#include <flutter_windows.h>
#include <shobjidl_core.h>
#include <windows.h>
#include <wrl/client.h>

#include <cstdint>
#include <string>
#include <vector>

// The count on Nushi's taskbar button (ADR 0178): an overlay icon the app
// draws (`taskbar_badge.dart`), set through ITaskbarList3, and set again
// whenever the taskbar makes the button afresh (Explorer restarted, or
// the button made after the first count), which it says with its
// TaskbarButtonCreated message to the top-level window.
class TaskbarBadge {
 public:
  // The badge of top-level |window|, whose messages it reads through
  // |registrar|.
  TaskbarBadge(FlutterDesktopPluginRegistrarRef registrar, HWND window);
  ~TaskbarBadge();

  TaskbarBadge(const TaskbarBadge&) = delete;
  TaskbarBadge& operator=(const TaskbarBadge&) = delete;

  // Shows |pixels| (|size| square, RGBA row by row, alpha not
  // premultiplied), with |description| for a screen reader, once the
  // button is there; E_INVALIDARG for pixels of another size.
  HRESULT Show(int size, const std::vector<uint8_t>& pixels,
               const std::wstring& description);

  // Takes the badge away.
  void Clear();

 private:
  static bool Message(HWND window, UINT message, WPARAM wparam,
                      LPARAM lparam, void* self, LRESULT* result);
  HRESULT Apply();

  FlutterDesktopPluginRegistrarRef registrar_;
  HWND window_;
  UINT button_made_;
  Microsoft::WRL::ComPtr<ITaskbarList3> taskbar_;
  HICON icon_ = nullptr;
  std::wstring description_;
};

#endif  // RUNNER_TASKBAR_BADGE_H_
