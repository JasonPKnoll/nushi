#include "browser_tab.h"

#include <cwctype>
#include <utility>
#include <vector>

#include "browser_strings.h"

using Microsoft::WRL::Callback;
using Microsoft::WRL::ComPtr;

// What the app asks of a browser tab (`browser_page_windows.dart`): its
// loads, each the user's ask (`NavigationSource`), the sites let reach the
// local network, its history and a picture of its page; and of the tabs'
// profile, that it forget every site.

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
  if (method == "snapshot") {
    Snapshot(std::move(result));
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

void BrowserTab::Snapshot(Result result) {
  // The page in sight, as WebView2 draws it, PNG.
  auto shared = SharedResult(std::move(result));
  ComPtr<IStream> stream;
  if (FAILED(CreateStreamOnHGlobal(nullptr, TRUE, &stream))) {
    return shared->Error("snapshot", "No picture");
  }
  std::weak_ptr<BrowserTab> self = weak_from_this();
  HRESULT hr = web_->CapturePreview(
      COREWEBVIEW2_CAPTURE_PREVIEW_IMAGE_FORMAT_PNG, stream.Get(),
      Callback<ICoreWebView2CapturePreviewCompletedHandler>(
          [self, shared, stream](HRESULT hr) -> HRESULT {
            if (!self.lock()) return S_OK;
            STATSTG stat{};
            LARGE_INTEGER start{};
            if (FAILED(hr) || FAILED(stream->Stat(&stat, STATFLAG_NONAME)) ||
                FAILED(stream->Seek(start, STREAM_SEEK_SET, nullptr))) {
              shared->Error("snapshot", "No picture");
              return S_OK;
            }
            std::vector<uint8_t> png(
                static_cast<size_t>(stat.cbSize.QuadPart));
            ULONG read = 0;
            if (png.empty() ||
                FAILED(stream->Read(png.data(), static_cast<ULONG>(png.size()),
                                    &read))) {
              shared->Error("snapshot", "No picture");
              return S_OK;
            }
            png.resize(read);
            shared->Success(EncodableValue(std::move(png)));
            return S_OK;
          })
          .Get());
  if (FAILED(hr)) shared->Error("snapshot", "No picture");
}

void BrowserTab::ClearData(ICoreWebView2Environment* env, HWND parent,
                           std::function<void(HRESULT)> done) {
  // The profile is reached through a web view of it: a hidden one, made
  // for this and closed once it's done, so it clears with no tab open too.
  // WebView2 never finishes a clear asked for while the web view is being
  // made (a probe, 2026-12-27): it's asked once a blank page has loaded.
  ComPtr<ICoreWebView2Environment10> env10;
  ComPtr<ICoreWebView2ControllerOptions> options;
  if (env == nullptr || FAILED(env->QueryInterface(IID_PPV_ARGS(&env10))) ||
      FAILED(env10->CreateCoreWebView2ControllerOptions(&options)) ||
      FAILED(options->put_ProfileName(kProfile))) {
    return done(E_FAIL);
  }
  auto clear = [done](ICoreWebView2Controller* controller,
                      ICoreWebView2* web) {
    ComPtr<ICoreWebView2Controller> held = controller;
    ComPtr<ICoreWebView2_13> web13;
    ComPtr<ICoreWebView2Profile> profile;
    ComPtr<ICoreWebView2Profile2> profile2;
    HRESULT hr = E_FAIL;
    if (SUCCEEDED(web->QueryInterface(IID_PPV_ARGS(&web13))) &&
        SUCCEEDED(web13->get_Profile(&profile)) &&
        SUCCEEDED(profile.As(&profile2))) {
      hr = profile2->ClearBrowsingDataAll(
          Callback<ICoreWebView2ClearBrowsingDataCompletedHandler>(
              [done, held](HRESULT hr) -> HRESULT {
                done(hr);
                held->Close();
                return S_OK;
              })
              .Get());
    }
    if (FAILED(hr)) {
      done(hr);
      held->Close();
    }
  };
  HRESULT hr = env10->CreateCoreWebView2ControllerWithOptions(
      parent, options.Get(),
      Callback<ICoreWebView2CreateCoreWebView2ControllerCompletedHandler>(
          [done, clear](HRESULT hr, ICoreWebView2Controller* made) -> HRESULT {
            ComPtr<ICoreWebView2Controller> controller = made;
            ComPtr<ICoreWebView2> web;
            EventRegistrationToken token;
            if (FAILED(hr) || !controller ||
                FAILED(controller->put_IsVisible(FALSE)) ||
                FAILED(controller->get_CoreWebView2(&web)) ||
                FAILED(web->add_NavigationCompleted(
                    Callback<ICoreWebView2NavigationCompletedEventHandler>(
                        [clear, controller](
                            ICoreWebView2* sender,
                            ICoreWebView2NavigationCompletedEventArgs*) {
                          clear(controller.Get(), sender);
                          return S_OK;
                        })
                        .Get(),
                    &token)) ||
                FAILED(web->Navigate(L"about:blank"))) {
              if (controller) controller->Close();
              done(FAILED(hr) ? hr : E_FAIL);
            }
            return S_OK;
          })
          .Get());
  if (FAILED(hr)) done(hr);
}
