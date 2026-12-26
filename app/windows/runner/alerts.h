#ifndef RUNNER_ALERTS_H_
#define RUNNER_ALERTS_H_

#include <flutter/binary_messenger.h>
#include <flutter/encodable_value.h>
#include <flutter/method_channel.h>
#include <windows.h>

#include <memory>

#include "toasts.h"

// Nushi's notifications on Windows (ADR 0178), answering the
// `nushi/alerts` channel (`alerts_windows.dart`): toasts under the
// process's AppUserModelID (`app_identity.h`).
class Alerts {
 public:
  // Answers `nushi/alerts` on |messenger|.
  explicit Alerts(flutter::BinaryMessenger* messenger);
  ~Alerts();

  Alerts(const Alerts&) = delete;
  Alerts& operator=(const Alerts&) = delete;

 private:
  using Result =
      std::unique_ptr<flutter::MethodResult<flutter::EncodableValue>>;

  void Handle(const flutter::MethodCall<flutter::EncodableValue>& call,
              Result result);

  std::unique_ptr<flutter::MethodChannel<flutter::EncodableValue>> channel_;
  Toasts toasts_;
};

#endif  // RUNNER_ALERTS_H_
