#include "browser_tab.h"

#include <cwctype>
#include <utility>

#include "browser_strings.h"

using Microsoft::WRL::Callback;
using Microsoft::WRL::ComPtr;

// What the app asks of a browser tab (`browser_page_windows.dart`): its
// loads, each the user's ask (`NavigationSource`), the sites let reach the
// local network, and its history.

namespace {

using flutter::EncodableList;
using flutter::EncodableMap;
using flutter::EncodableValue;

}  // namespace

bool BrowserTab::Handle(const std::string& method, const EncodableMap& args,
                        Result& result) {
  if (method == "open") {
    // An address the user typed, or opened from a chat: it may go to the
    // local network.
    auto url = strings::Arg<std::string>(args, "url");
    std::wstring wide = url ? strings::Wide(*url) : std::wstring();
    if (!browser::IsWebPage(wide) && wide != L"about:blank") {
      result->Error("bad-args", "Not a page for a tab");
      return true;
    }
    source_.Asked(COREWEBVIEW2_NAVIGATION_KIND_NEW_DOCUMENT, wide);
    if (FAILED(web_->Navigate(wide.c_str()))) {
      result->Error("load", "Can't load the page");
    } else {
      result->Success();
    }
    return true;
  }
  if (method == "step") {
    // Back, Forward or Reload (|by| -1, 1 or 0), asked by the user, for the
    // history item at |url| (none: WebView2 couldn't say which, and the
    // load goes unasked).
    int64_t by = strings::Int(args, "by").value_or(0);
    auto url = strings::Arg<std::string>(args, "url");
    source_.Asked(by == 0 ? COREWEBVIEW2_NAVIGATION_KIND_RELOAD
                          : COREWEBVIEW2_NAVIGATION_KIND_BACK_OR_FORWARD,
                  url ? strings::Wide(*url) : std::wstring());
    HRESULT hr = by < 0   ? web_->GoBack()
                 : by > 0 ? web_->GoForward()
                          : web_->Reload();
    if (FAILED(hr)) {
      result->Error("step", "Can't go there");
    } else {
      result->Success();
    }
    return true;
  }
  if (method == "sites") {
    std::set<std::wstring> hosts;
    if (auto list = strings::Arg<EncodableList>(args, "hosts")) {
      for (const auto& host : *list) {
        if (auto s = std::get_if<std::string>(&host)) {
          std::wstring h = strings::Wide(*s);
          for (auto& c : h) c = static_cast<wchar_t>(std::towlower(c));
          hosts.insert(std::move(h));
        }
      }
    }
    allowed_ = std::move(hosts);
    result->Success();
    return true;
  }
  if (method == "history") {
    History(std::move(result));
    return true;
  }
  return false;
}

void BrowserTab::History(Result result) {
  // WebView2 has no list of its own: Chromium's DevTools protocol has it,
  // which a host may call whether or not DevTools may open.
  auto shared = SharedResult(std::move(result));
  std::weak_ptr<BrowserTab> self = weak_from_this();
  HRESULT hr = web_->CallDevToolsProtocolMethod(
      L"Page.getNavigationHistory", L"{}",
      Callback<ICoreWebView2CallDevToolsProtocolMethodCompletedHandler>(
          [self, shared](HRESULT hr, LPCWSTR json) -> HRESULT {
            if (!self.lock()) return S_OK;  // closed, or the window is
            if (FAILED(hr) || json == nullptr) {
              shared->Error("history", "No history");
            } else {
              shared->Success(EncodableValue(strings::Narrow(json)));
            }
            return S_OK;
          })
          .Get());
  if (FAILED(hr)) shared->Error("history", "No history");
}
