#include "alerts.h"

#include <flutter/standard_method_codec.h>

#include <cstdio>
#include <optional>
#include <string>
#include <utility>
#include <vector>

#include "app_identity.h"

namespace {

using flutter::EncodableList;
using flutter::EncodableMap;
using flutter::EncodableValue;

// |s| (UTF-8) as UTF-16.
std::wstring Wide(const std::string& s) {
  if (s.empty()) return std::wstring();
  int n = MultiByteToWideChar(CP_UTF8, 0, s.data(), static_cast<int>(s.size()),
                              nullptr, 0);
  std::wstring out(n, L'\0');
  MultiByteToWideChar(CP_UTF8, 0, s.data(), static_cast<int>(s.size()),
                      out.data(), n);
  return out;
}

// The string argument |key| of |args|.
std::optional<std::wstring> Text(const EncodableMap& args, const char* key) {
  auto it = args.find(EncodableValue(key));
  if (it == args.end()) return std::nullopt;
  if (auto v = std::get_if<std::string>(&it->second)) return Wide(*v);
  return std::nullopt;
}

// A failed call's answer: what Windows said, as a code the app shows.
void Failed(flutter::MethodResult<EncodableValue>& result, HRESULT hr) {
  char code[16];
  snprintf(code, sizeof(code), "0x%08lx", static_cast<unsigned long>(hr));
  result.Error("failed", code);
}

}  // namespace

Alerts::Alerts(flutter::BinaryMessenger* messenger)
    : channel_(std::make_unique<flutter::MethodChannel<EncodableValue>>(
          messenger, "nushi/alerts",
          &flutter::StandardMethodCodec::GetInstance())),
      toasts_(NushiIdentity().id) {
  channel_->SetMethodCallHandler(
      [this](const flutter::MethodCall<EncodableValue>& call, Result result) {
        Handle(call, std::move(result));
      });
}

Alerts::~Alerts() { channel_->SetMethodCallHandler(nullptr); }

void Alerts::Handle(const flutter::MethodCall<EncodableValue>& call,
                    Result result) {
  const std::string& method = call.method_name();
  const EncodableValue* args = call.arguments();
  HRESULT hr = S_OK;
  if (method == "post") {
    const auto* map = std::get_if<EncodableMap>(args);
    if (map == nullptr) return result->Error("bad-args", "No toast");
    auto xml = Text(*map, "xml");
    auto tag = Text(*map, "tag");
    auto group = Text(*map, "group");
    if (!xml || !tag || !group) return result->Error("bad-args", "No toast");
    hr = toasts_.Show(*xml, *tag, *group);
  } else if (method == "withdraw") {
    const auto* list = std::get_if<EncodableList>(args);
    if (list == nullptr) return result->Error("bad-args", "No tags");
    std::vector<std::wstring> tags;
    for (const auto& v : *list) {
      if (auto s = std::get_if<std::string>(&v)) tags.push_back(Wide(*s));
    }
    hr = toasts_.Withdraw(tags);
  } else if (method == "clear") {
    const auto* group = std::get_if<std::string>(args);
    if (group == nullptr) return result->Error("bad-args", "No group");
    hr = toasts_.Clear(Wide(*group));
  } else if (method == "status") {
    std::optional<bool> allowed = toasts_.Allowed();
    if (!allowed) return result->Success();
    return result->Success(EncodableValue(*allowed ? "allowed" : "denied"));
  } else {
    return result->NotImplemented();
  }
  if (FAILED(hr)) return Failed(*result, hr);
  result->Success();
}
