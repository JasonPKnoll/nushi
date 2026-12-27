#ifndef RUNNER_BROWSER_TAB_H_
#define RUNNER_BROWSER_TAB_H_

#include <flutter/encodable_value.h>
#include <flutter/method_result.h>
#include <windows.h>
#include <wrl.h>

#include <WebView2.h>

#include <functional>
#include <memory>
#include <set>
#include <string>
#include <utility>

#include "browser_rules.h"

// A browser tab's WebView2 on Windows (ADR 0094, 0176): one of the runner's
// web views (`web_views.cpp`) made for a tab, which goes to web pages
// anywhere but keeps a site's page off this computer and the local network
// (`browser_rules.h`), and tells the app (`browser_page_windows.dart`) where
// its page is as loads commit. It loads nothing but http, https and a blank
// page in its main frame, and no file anywhere; it downloads nothing, is
// refused every permission and any certificate WebView2 doesn't trust, and
// answers no sign-in prompt. Its profile is its own (`browser`) and kept, so
// a site's logins last, apart from the previews' in-private one and from
// Edge's.
class BrowserTab : public std::enable_shared_from_this<BrowserTab> {
 public:
  using Result =
      std::unique_ptr<flutter::MethodResult<flutter::EncodableValue>>;
  using SharedResult =
      std::shared_ptr<flutter::MethodResult<flutter::EncodableValue>>;
  // Sends the app an event of the tab's (its `id` added).
  using Tell =
      std::function<void(const std::string& method, flutter::EncodableMap)>;

  // The profile every tab shares, kept on disk (not in-private).
  static constexpr const wchar_t* kProfile = L"browser";

  // Watches |web|, made for tab |id| in |env| (in the kProfile profile),
  // telling the app through |tell|; null when the runtime lacks what a tab
  // needs to keep its page off the local network (a worker's requests among
  // them, ICoreWebView2_22) or one of the events it watches for that
  // couldn't be, and the tab is then made of none.
  static std::shared_ptr<BrowserTab> Attach(int64_t id,
                                            ICoreWebView2Environment* env,
                                            ICoreWebView2* web, Tell tell);

  // Answers |method| of the app's for this tab, taking |result|: false when
  // it isn't a tab's, and |result| is left.
  bool Handle(const std::string& method, const flutter::EncodableMap& args,
              Result& result);

  // Removes every site's data from the tabs' profile (cookies, storage,
  // caches, service workers, its history), through a hidden web view of it
  // made in |env| under |parent|, then calls |done| with how it went.
  static void ClearData(ICoreWebView2Environment* env, HWND parent,
                        std::function<void(HRESULT)> done);

  BrowserTab(int64_t id, ICoreWebView2Environment* env, ICoreWebView2* web,
             Tell tell);

 private:
  // Tells the app |method| of this tab.
  void Say(const std::string& method, flutter::EncodableMap args);
  // Watches the page's moves and loads (`browser_tab.cpp`), and refuses
  // what a tab refuses (`browser_tab_limits.cpp`): false when an event the
  // block needs couldn't be watched.
  bool Watch();
  void Refuse();
  // Decides a main frame's navigation, and a request's.
  void Navigation(ICoreWebView2NavigationStartingEventArgs* args);
  void Requested(ICoreWebView2WebResourceRequestedEventArgs* args);
  // Whether the page may reach the local network: the one on screen, and
  // the one its main frame is going to, if any.
  bool TopReaches() const;
  // Whether a site's page left the tab for a page that may reach the
  // local network a moment ago (`browser_requests.h`): its last requests
  // come after the page it left for committed.
  bool Leaving() const;
  // Tells the app the page's title and what Back and Forward can do.
  void Moved();
  void Snapshot(Result result);
  void History(Result result);

  int64_t id_;
  Microsoft::WRL::ComPtr<ICoreWebView2Environment> env_;
  Microsoft::WRL::ComPtr<ICoreWebView2> web_;
  Tell tell_;
  browser::NavigationSource source_;
  // The hosts let reach the local network (`localNetworkSites`).
  std::set<std::wstring> allowed_;
  // When a page that may reach the local network committed after one that
  // may not (GetTickCount64's), or 0.
  ULONGLONG left_ = 0;
  // The main frame's navigation let go last, and its address, for its
  // failure's.
  UINT64 flying_ = 0;
  std::wstring going_;
  // The address of the error page on screen, if one is.
  std::wstring failed_;
  // The address a certificate was refused for, and why.
  std::pair<std::wstring, COREWEBVIEW2_WEB_ERROR_STATUS> refused_;
};

#endif  // RUNNER_BROWSER_TAB_H_
