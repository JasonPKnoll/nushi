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

// |s| as UTF-8.
std::string Narrow(const std::wstring& s) {
  if (s.empty()) return std::string();
  int n = WideCharToMultiByte(CP_UTF8, 0, s.data(), static_cast<int>(s.size()),
                              nullptr, 0, nullptr, nullptr);
  std::string out(n, '\0');
  WideCharToMultiByte(CP_UTF8, 0, s.data(), static_cast<int>(s.size()),
                      out.data(), n, nullptr, nullptr);
  return out;
}

// The longest click argument the app is sent: a chat's id is far shorter,
// and any program of the user's can send a click.
constexpr size_t kArgumentLimit = 256;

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

Alerts::Alerts(flutter::FlutterEngine* engine, HWND window)
    : window_(window),
      channel_(std::make_unique<flutter::MethodChannel<EncodableValue>>(
          engine->messenger(), "nushi/alerts",
          &flutter::StandardMethodCodec::GetInstance())),
      toasts_(NushiIdentity().id),
      badge_(engine->GetRegistrarForPlugin("NushiTaskbarBadge"), window) {
  channel_->SetMethodCallHandler(
      [this](const flutter::MethodCall<EncodableValue>& call, Result result) {
        Handle(call, std::move(result));
      });
  clicks_ = std::make_unique<ToastClicks>(
      NushiIdentity().activator,
      [this](const std::wstring& arguments) { Clicked(arguments); });
}

Alerts::~Alerts() {
  clicks_ = nullptr;
  channel_->SetMethodCallHandler(nullptr);
}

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
  } else if (method == "delivered") {
    std::vector<Toasts::Name> shown;
    hr = toasts_.Delivered(&shown);
    if (FAILED(hr)) return Failed(*result, hr);
    EncodableList tags;
    for (const auto& name : shown) tags.emplace_back(Narrow(name.tag));
    return result->Success(EncodableValue(std::move(tags)));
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
  } else if (method == "badge") {
    const auto* map = std::get_if<EncodableMap>(args);
    if (map == nullptr) return result->Error("bad-args", "No badge");
    std::wstring description = Text(*map, "description").value_or(L"");
    if (description.empty()) {
      badge_.Clear();
    } else {
      auto size = map->find(EncodableValue("size"));
      auto pixels = map->find(EncodableValue("pixels"));
      const int32_t* side = size == map->end()
                                ? nullptr
                                : std::get_if<int32_t>(&size->second);
      const auto* bytes = pixels == map->end()
                              ? nullptr
                              : std::get_if<std::vector<uint8_t>>(
                                    &pixels->second);
      if (side == nullptr || bytes == nullptr) {
        return result->Error("bad-args", "No picture");
      }
      hr = badge_.Show(*side, *bytes, description);
    }
  } else if (method == "listen") {
    const auto* on = std::get_if<bool>(args);
    if (on == nullptr) return result->Error("bad-args", "No switch");
    Listen(*on);
    return result->Success();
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

// The app listens for clicks (|on|) or stops: a click that waited for it
// is sent now.
void Alerts::Listen(bool on) {
  listening_ = on;
  if (!on) return;
  listened_ = true;
  if (auto chat = std::exchange(waiting_, std::nullopt)) {
    channel_->InvokeMethod("open", std::make_unique<EncodableValue>(*chat));
  }
}

// A toast was clicked, its launch |arguments| a chat's id: the window
// comes to the front (Windows lets the clicked app take it), or, refused,
// its taskbar button flashes until it's chosen, as `AppWindow.present`
// does; and the app opens the chat, which, before the app first listens,
// waits.
void Alerts::Clicked(const std::wstring& arguments) {
  if (IsWindowVisible(window_)) {
    if (IsIconic(window_)) ShowWindow(window_, SW_RESTORE);
    if (!SetForegroundWindow(window_)) {
      FLASHWINFO flash = {sizeof(flash), window_,
                          FLASHW_ALL | FLASHW_TIMERNOFG, 0, 0};
      FlashWindowEx(&flash);
    }
  }
  if (arguments.empty() || arguments.size() > kArgumentLimit) return;
  std::string chat = Narrow(arguments);
  if (listening_) {
    channel_->InvokeMethod("open", std::make_unique<EncodableValue>(chat));
  } else if (!listened_) {
    waiting_ = std::move(chat);
  }
}
