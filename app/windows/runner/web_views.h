#ifndef RUNNER_WEB_VIEWS_H_
#define RUNNER_WEB_VIEWS_H_

#include <flutter/binary_messenger.h>
#include <flutter/encodable_value.h>
#include <flutter/method_channel.h>
#include <windows.h>
#include <wrl.h>

#include <WebView2.h>

#include <functional>
#include <map>
#include <memory>
#include <set>
#include <string>
#include <vector>

#include "browser_tab.h"
#include "web_files.h"
#include "web_presses.h"

// The app's web views on Windows (ADR 0134): WebView2 controllers, each a
// child window of the Flutter view placed over the widget that shows it
// (`web_view_windows.dart` sends where), driven over the `nushi/webview`
// channel. A preview stays on one page. The app sends links the user
// clicks to the default browser, one per press (web_presses.h). Previews
// use an in-private profile and give documents opaque origins (web_files.h).
// Browser tabs (browser_tab.h) use a separate persistent profile and follow
// their own navigation rules. Neither kind accepts downloads, grants
// permissions or exposes host objects or web messages.
class WebViews {
 public:
  // Answers `nushi/webview` on |messenger|; the views are |parent|'s
  // children.
  WebViews(flutter::BinaryMessenger* messenger, HWND parent);
  ~WebViews();

  WebViews(const WebViews&) = delete;
  WebViews& operator=(const WebViews&) = delete;

 private:
  using Result =
      std::unique_ptr<flutter::MethodResult<flutter::EncodableValue>>;
  using Ready = std::function<void(ICoreWebView2Environment*, HRESULT)>;

  // One web view: its controller once made, the one page its main frame
  // may show (scheme, host and path: a query or an anchor of it stays
  // too), the folder it serves, if any, the request filters of every
  // host it has served, where it is in the parent (client pixels), and
  // whether it's a preview's (presses are watched while one is open).
  struct View {
    Microsoft::WRL::ComPtr<ICoreWebView2Controller> controller;
    Microsoft::WRL::ComPtr<ICoreWebView2_22> web;
    std::wstring page;
    std::unique_ptr<ServedFolder> folder;
    std::set<std::wstring> filtered;
    RECT bounds{};
    bool preview = false;
    bool closed = false;
    std::shared_ptr<BrowserTab> tab;  // a browser tab's, once made
  };

  void Handle(const flutter::MethodCall<flutter::EncodableValue>& call,
              Result result);
  void Make(int64_t id, const std::wstring& folder, int64_t background,
            bool tab, Result result);
  void WithEnvironment(const std::wstring& folder, Ready ready);
  bool Watch(int64_t id, ICoreWebView2_22* web);
  bool Serve(View& view, std::unique_ptr<ServedFolder> folder);
  bool Allowed(int64_t id, const std::wstring& url) const;
  bool Pressed(int64_t id);
  void Tell(const std::string& method, flutter::EncodableMap args);

  HWND parent_;
  std::unique_ptr<flutter::MethodChannel<flutter::EncodableValue>> channel_;
  Microsoft::WRL::ComPtr<ICoreWebView2Environment> environment_;
  HRESULT environment_error_ = S_OK;
  bool environment_asked_ = false;
  std::vector<Ready> waiting_;
  std::map<int64_t, std::shared_ptr<View>> views_;
  Presses presses_;
  // False once this is gone: WebView2's callbacks hold it, not |this|, as
  // the environment can finish being made after the window has closed.
  std::shared_ptr<bool> alive_ = std::make_shared<bool>(true);
};

#endif  // RUNNER_WEB_VIEWS_H_
