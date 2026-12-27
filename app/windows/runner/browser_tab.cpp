#include "browser_tab.h"

#include <optional>
#include <utility>

#include "browser_requests.h"
#include "browser_strings.h"

using Microsoft::WRL::Callback;
using Microsoft::WRL::ComPtr;

namespace {

using flutter::EncodableMap;
using flutter::EncodableValue;

// How long a site's page left for a local one may still send requests: its
// pagehide's came within 50 ms of the local page's commit, its shared
// worker's within 100 ms, and one sent after a pagehide's 1.5 s of work
// came never (a probe of WebView2 159, 2026-12-27).
constexpr ULONGLONG kLeaving = 2000;

// A missing header is empty. A failed read gives no value, so a request
// with unreadable headers never gets the no-referrer exception.
std::optional<std::wstring> HeaderOf(ICoreWebView2HttpRequestHeaders* headers,
                                     const wchar_t* name) {
  BOOL has = FALSE;
  if (FAILED(headers->Contains(name, &has))) return std::nullopt;
  if (!has) return std::wstring();
  LPWSTR value = nullptr;
  if (FAILED(headers->GetHeader(name, &value)) || value == nullptr) {
    return std::nullopt;
  }
  return strings::Take(value);
}

// The address an event's |args| name.
template <typename A>
std::wstring UriOf(A* args) {
  LPWSTR s = nullptr;
  args->get_Uri(&s);
  return strings::Take(s);
}

// The address of |web|'s page.
std::wstring SourceOf(ICoreWebView2* web) {
  LPWSTR s = nullptr;
  web->get_Source(&s);
  return strings::Take(s);
}

// |url| without its anchor: what a request for it asks for.
std::wstring Unanchored(const std::wstring& url) {
  return url.substr(0, url.find(L'#'));
}

}  // namespace

BrowserTab::BrowserTab(int64_t id, ICoreWebView2Environment* env,
                       ICoreWebView2* web, Tell tell)
    : id_(id), env_(env), web_(web), tell_(std::move(tell)) {}

std::shared_ptr<BrowserTab> BrowserTab::Attach(int64_t id,
                                               ICoreWebView2Environment* env,
                                               ICoreWebView2* web, Tell tell) {
  // A worker's requests (a service worker's, a shared one's) are seen only
  // through _22's filter: without it the block would miss them.
  ComPtr<ICoreWebView2_22> web22;
  if (env == nullptr || FAILED(web->QueryInterface(IID_PPV_ARGS(&web22)))) {
    return nullptr;
  }
  auto tab = std::make_shared<BrowserTab>(id, env, web, std::move(tell));
  if (FAILED(web22->AddWebResourceRequestedFilterWithRequestSourceKinds(
          L"*", COREWEBVIEW2_WEB_RESOURCE_CONTEXT_ALL,
          COREWEBVIEW2_WEB_RESOURCE_REQUEST_SOURCE_KINDS_ALL))) {
    return nullptr;
  }
  if (!tab->Watch()) return nullptr;
  // Its profile keeps no form entries or passwords: the Mac's tabs save
  // neither.
  ComPtr<ICoreWebView2_13> web13;
  ComPtr<ICoreWebView2Profile> profile;
  ComPtr<ICoreWebView2Profile6> profile6;
  if (SUCCEEDED(web->QueryInterface(IID_PPV_ARGS(&web13))) &&
      SUCCEEDED(web13->get_Profile(&profile)) &&
      SUCCEEDED(profile.As(&profile6))) {
    profile6->put_IsPasswordAutosaveEnabled(FALSE);
    profile6->put_IsGeneralAutofillEnabled(FALSE);
  }
  return tab;
}

void BrowserTab::Say(const std::string& method, EncodableMap args) {
  args[EncodableValue("id")] = EncodableValue(id_);
  tell_(method, std::move(args));
}

bool BrowserTab::TopReaches() const {
  return browser::ReachesLocal(source_.page(), allowed_) &&
         (source_.flight().empty() ||
          browser::ReachesLocal(source_.flight(), allowed_));
}

bool BrowserTab::Watch() {
  std::weak_ptr<BrowserTab> self = weak_from_this();
  EventRegistrationToken token;
  // What keeps the page off the local network and in the tab: a tab that
  // missed one isn't made.
  bool missed = false;
  auto must = [&missed](HRESULT hr) { missed = missed || FAILED(hr); };
  must(web_->add_NavigationStarting(
      Callback<ICoreWebView2NavigationStartingEventHandler>(
          [self](ICoreWebView2*,
                 ICoreWebView2NavigationStartingEventArgs* args) {
            if (auto tab = self.lock()) {
              tab->Navigation(args);
            } else {
              args->put_Cancel(TRUE);
            }
            return S_OK;
          })
          .Get(),
      &token));
  // A frame loads anything but a file, and nothing local from a site's page
  // (the requests' block, below, would refuse it too).
  must(web_->add_FrameNavigationStarting(
      Callback<ICoreWebView2NavigationStartingEventHandler>(
          [self](ICoreWebView2*,
                 ICoreWebView2NavigationStartingEventArgs* args) {
            auto tab = self.lock();
            std::wstring url = UriOf(args);
            auto a = browser::Parse(url);
            if (!tab || !a || a->scheme == L"file" ||
                (browser::IsLocalNetwork(a->host) && !tab->TopReaches())) {
              args->put_Cancel(TRUE);
            }
            return S_OK;
          })
          .Get(),
      &token));
  must(web_->add_WebResourceRequested(
      Callback<ICoreWebView2WebResourceRequestedEventHandler>(
          [self](ICoreWebView2*,
                 ICoreWebView2WebResourceRequestedEventArgs* args) {
            if (auto tab = self.lock()) tab->Requested(args);
            return S_OK;
          })
          .Get(),
      &token));
  // A load committed: the page on screen is there now. An error page isn't
  // a page of the site's: the tab keeps the address it had.
  must(web_->add_ContentLoading(
      Callback<ICoreWebView2ContentLoadingEventHandler>(
          [self](ICoreWebView2* sender,
                 ICoreWebView2ContentLoadingEventArgs* args) {
            auto tab = self.lock();
            BOOL error = FALSE;
            args->get_IsErrorPage(&error);
            if (!tab) return S_OK;
            if (error) {
              tab->failed_ = tab->going_;
              return S_OK;
            }
            tab->failed_.clear();
            std::wstring url = SourceOf(sender);
            std::wstring before = tab->source_.page();
            tab->source_.Committed(url);
            if (!before.empty() &&
                !browser::ReachesLocal(before, tab->allowed_) &&
                browser::ReachesLocal(tab->source_.page(), tab->allowed_)) {
              tab->left_ = GetTickCount64();
            }
            tab->Say("committed",
                     {{EncodableValue("url"),
                       EncodableValue(strings::Narrow(url))}});
            tab->Moved();
            return S_OK;
          })
          .Get(),
      &token));
  // The page's own move within its document (an anchor, its history).
  web_->add_SourceChanged(
      Callback<ICoreWebView2SourceChangedEventHandler>(
          [self](ICoreWebView2* sender,
                 ICoreWebView2SourceChangedEventArgs* args) {
            auto tab = self.lock();
            BOOL fresh = TRUE;
            args->get_IsNewDocument(&fresh);
            if (!tab || fresh) return S_OK;
            tab->Say("changed",
                     {{EncodableValue("url"),
                       EncodableValue(strings::Narrow(SourceOf(sender)))}});
            return S_OK;
          })
          .Get(),
      &token);
  web_->add_NavigationCompleted(
      Callback<ICoreWebView2NavigationCompletedEventHandler>(
          [self](ICoreWebView2*,
                 ICoreWebView2NavigationCompletedEventArgs* args) {
            auto tab = self.lock();
            if (!tab) return S_OK;
            UINT64 navigation = 0;
            args->get_NavigationId(&navigation);
            if (navigation == tab->flying_) tab->source_.Ended();
            BOOL ok = FALSE;
            args->get_IsSuccess(&ok);
            COREWEBVIEW2_WEB_ERROR_STATUS status =
                COREWEBVIEW2_WEB_ERROR_STATUS_UNKNOWN;
            args->get_WebErrorStatus(&status);
            // A server's answer, an error's status among them, is a page of
            // its own; a load this tab stopped isn't the page failing.
            int http = 0;
            ComPtr<ICoreWebView2NavigationCompletedEventArgs2> args2;
            if (SUCCEEDED(args->QueryInterface(IID_PPV_ARGS(&args2)))) {
              args2->get_HttpStatusCode(&http);
            }
            // A certificate refused ends the load as aborted: its own
            // status says why.
            if (Unanchored(tab->refused_.first) == Unanchored(tab->going_)) {
              status = tab->refused_.second;
            }
            tab->refused_ = {};
            if (!ok && http == 0 &&
                status != COREWEBVIEW2_WEB_ERROR_STATUS_OPERATION_CANCELED &&
                navigation == tab->flying_) {
              tab->Say("failed",
                       {{EncodableValue("url"),
                         EncodableValue(strings::Narrow(tab->going_))},
                        {EncodableValue("status"),
                         EncodableValue(static_cast<int32_t>(status))}});
            }
            tab->Moved();
            return S_OK;
          })
          .Get(),
      &token);
  auto moved = [self](ICoreWebView2*, IUnknown*) {
    if (auto tab = self.lock()) tab->Moved();
    return S_OK;
  };
  web_->add_DocumentTitleChanged(
      Callback<ICoreWebView2DocumentTitleChangedEventHandler>(moved).Get(),
      &token);
  web_->add_HistoryChanged(
      Callback<ICoreWebView2HistoryChangedEventHandler>(moved).Get(), &token);
  // No window of its own: a link with a target, or a script's window.open
  // in a click, loads in the tab, as the Mac's; a script's own opens none.
  must(web_->add_NewWindowRequested(
      Callback<ICoreWebView2NewWindowRequestedEventHandler>(
          [self](ICoreWebView2* sender,
                 ICoreWebView2NewWindowRequestedEventArgs* args) {
            args->put_Handled(TRUE);
            BOOL user = FALSE;
            args->get_IsUserInitiated(&user);
            std::wstring url = UriOf(args);
            auto tab = self.lock();
            if (!tab || !user) return S_OK;
            // A mail address with a target, as mail links often have, opens
            // in the mail app as one without does.
            auto a = browser::Parse(url);
            if (a && a->scheme == L"mailto") {
              tab->Say("mail", {{EncodableValue("url"),
                                 EncodableValue(strings::Narrow(url))}});
              return S_OK;
            }
            if (!browser::IsWebPage(url)) return S_OK;
            // The page's own navigation, which the tab's rules then judge
            // as any of the page's: a host's Navigate is an address the
            // user typed to Chromium, sent with the other site's
            // SameSite=Strict cookies, where a site's link to another site
            // goes without them (a probe of WebView2 159, 2026-12-27).
            // `location` can't be replaced by the page's scripts.
            std::wstring script =
                L"location.assign(" + strings::Quoted(url) + L")";
            sender->ExecuteScript(script.c_str(), nullptr);
            return S_OK;
          })
          .Get(),
      &token));
  Refuse();
  return !missed;
}

void BrowserTab::Navigation(ICoreWebView2NavigationStartingEventArgs* args) {
  std::wstring url = UriOf(args);
  BOOL redirect = FALSE;
  args->get_IsRedirected(&redirect);
  BOOL user = FALSE;
  args->get_IsUserInitiated(&user);
  std::optional<int> kind;
  ComPtr<ICoreWebView2NavigationStartingEventArgs3> args3;
  COREWEBVIEW2_NAVIGATION_KIND k;
  if (SUCCEEDED(args->QueryInterface(IID_PPV_ARGS(&args3))) &&
      SUCCEEDED(args3->get_NavigationKind(&k))) {
    kind = static_cast<int>(k);
  }
  auto taken = source_.Take(url, kind, redirect != FALSE);
  // An error page's own reload of the address that failed (Chromium's, as
  // the network comes back): the tab says it failed, as the Mac's does, and
  // the user's Reload is what loads it again.
  if (!taken.asked && !redirect &&
      kind == COREWEBVIEW2_NAVIGATION_KIND_RELOAD &&
      browser::SameAddress(url, failed_)) {
    args->put_Cancel(TRUE);
    return;
  }
  if (browser::IsWebPage(url) || url == L"about:blank") {
    if (!taken.asked && browser::BlocksLocal(url, taken.from, allowed_)) {
      args->put_Cancel(TRUE);
      Say("blocked", {{EncodableValue("url"),
                       EncodableValue(strings::Narrow(url))}});
      return;
    }
    UINT64 navigation = 0;
    args->get_NavigationId(&navigation);
    flying_ = navigation;
    going_ = url;
    source_.Flying(url);
    Say("started", {});
    return;
  }
  // A file, a name with a user, every other scheme: nowhere. A mail address
  // the user clicked (WebView2's IsUserInitiated) opens in the mail app.
  args->put_Cancel(TRUE);
  auto a = browser::Parse(url);
  if (a && a->scheme == L"mailto" && user) {
    Say("mail",
        {{EncodableValue("url"), EncodableValue(strings::Narrow(url))}});
  }
}

bool BrowserTab::Leaving() const {
  return left_ != 0 && GetTickCount64() - left_ < kLeaving;
}

void BrowserTab::Requested(ICoreWebView2WebResourceRequestedEventArgs* args) {
  // A request whose address or headers can't be read is refused.
  ComPtr<ICoreWebView2WebResourceRequest> request;
  std::wstring url;
  if (SUCCEEDED(args->get_Request(&request))) url = UriOf(request.Get());
  auto a = browser::Parse(url);
  if (a && !browser::IsLocalNetwork(a->host)) return;
  COREWEBVIEW2_WEB_RESOURCE_CONTEXT context;
  ComPtr<ICoreWebView2WebResourceRequestedEventArgs2> args2;
  COREWEBVIEW2_WEB_RESOURCE_REQUEST_SOURCE_KINDS kind;
  ComPtr<ICoreWebView2HttpRequestHeaders> headers;
  if (a && SUCCEEDED(args->get_ResourceContext(&context)) &&
      SUCCEEDED(args->QueryInterface(IID_PPV_ARGS(&args2))) &&
      SUCCEEDED(args2->get_RequestedSourceKind(&kind)) &&
      SUCCEEDED(request->get_Headers(&headers)) && headers) {
    // The main frame's own load: its navigation's rule let it go.
    if (context == COREWEBVIEW2_WEB_RESOURCE_CONTEXT_DOCUMENT &&
        Unanchored(url) == Unanchored(source_.flight())) {
      return;
    }
    browser::LocalRequest local;
    local.url = url;
    local.sender = browser::SenderOf(HeaderOf(headers.Get(), L"Origin"),
                                     HeaderOf(headers.Get(), L"Referer"));
    local.worker =
        kind != COREWEBVIEW2_WEB_RESOURCE_REQUEST_SOURCE_KINDS_DOCUMENT;
    if (browser::LetsRequest(local, source_.page(), TopReaches(), Leaving(),
                             allowed_)) {
      return;
    }
  }
  ComPtr<ICoreWebView2WebResourceResponse> response;
  if (SUCCEEDED(env_->CreateWebResourceResponse(nullptr, 403, L"Blocked",
                                                L"", &response))) {
    args->put_Response(response.Get());
  }
}

void BrowserTab::Moved() {
  LPWSTR title = nullptr;
  web_->get_DocumentTitle(&title);
  BOOL back = FALSE;
  BOOL forward = FALSE;
  web_->get_CanGoBack(&back);
  web_->get_CanGoForward(&forward);
  Say("moved", {{EncodableValue("title"),
                 EncodableValue(strings::Narrow(strings::Take(title)))},
                {EncodableValue("back"), EncodableValue(back != FALSE)},
                {EncodableValue("forward"), EncodableValue(forward != FALSE)}});
}
