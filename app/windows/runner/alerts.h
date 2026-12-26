#ifndef RUNNER_ALERTS_H_
#define RUNNER_ALERTS_H_

#include <flutter/encodable_value.h>
#include <flutter/flutter_engine.h>
#include <flutter/method_channel.h>
#include <windows.h>

#include <memory>
#include <optional>
#include <string>

#include "taskbar_badge.h"
#include "toast_clicks.h"
#include "toasts.h"

// Nushi's notifications on Windows (ADR 0178), answering the
// `nushi/alerts` channel (`alerts_windows.dart`): toasts under the
// process's AppUserModelID (`app_identity.h`), their clicks, which bring
// the window to the front and are sent to the app as "open" once it
// listens, and the taskbar button's badge. A click that came before the
// app first listened (one that started Nushi) waits for it, the last one
// only.
class Alerts {
 public:
  // Answers `nushi/alerts` on |engine|'s messenger for the top-level
  // |window|.
  Alerts(flutter::FlutterEngine* engine, HWND window);
  ~Alerts();

  Alerts(const Alerts&) = delete;
  Alerts& operator=(const Alerts&) = delete;

 private:
  using Result =
      std::unique_ptr<flutter::MethodResult<flutter::EncodableValue>>;

  void Handle(const flutter::MethodCall<flutter::EncodableValue>& call,
              Result result);
  void Listen(bool on);
  void Clicked(const std::wstring& arguments);

  HWND window_;
  std::unique_ptr<flutter::MethodChannel<flutter::EncodableValue>> channel_;
  Toasts toasts_;
  TaskbarBadge badge_;
  bool listening_ = false;
  bool listened_ = false;
  std::optional<std::string> waiting_;
  // Last, so it's gone first: no click comes once the rest is going.
  std::unique_ptr<ToastClicks> clicks_;
};

#endif  // RUNNER_ALERTS_H_
