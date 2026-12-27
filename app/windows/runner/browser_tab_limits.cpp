#include "browser_tab.h"

#include "browser_strings.h"

using Microsoft::WRL::Callback;
using Microsoft::WRL::ComPtr;

// What a browser tab refuses (docs/security/web-views.md), as the Mac's
// does: every permission a page asks for (the camera, the microphone, a
// place, notifications, the clipboard, files), downloads (a page saved as
// one too), a certificate WebView2 doesn't trust (no way past it), a
// client certificate, a sign-in prompt (HTTP's Basic and the like: the page
// shows the server's answer), another app's scheme (`zoommtg:`; a mail
// address goes through the tab's navigation, `browser_tab.cpp`), and a
// capture of the screen. A runtime too old for one of these events has no
// way to show what it's for: WebView2's own prompt for it is the rest.
void BrowserTab::Refuse() {
  std::weak_ptr<BrowserTab> self = weak_from_this();
  EventRegistrationToken token;
  web_->add_PermissionRequested(
      Callback<ICoreWebView2PermissionRequestedEventHandler>(
          [](ICoreWebView2*, ICoreWebView2PermissionRequestedEventArgs* args) {
            args->put_State(COREWEBVIEW2_PERMISSION_STATE_DENY);
            return S_OK;
          })
          .Get(),
      &token);
  ComPtr<ICoreWebView2_4> web4;
  if (SUCCEEDED(web_.As(&web4))) {
    web4->add_DownloadStarting(
        Callback<ICoreWebView2DownloadStartingEventHandler>(
            [self](ICoreWebView2*,
                   ICoreWebView2DownloadStartingEventArgs* args) {
              args->put_Cancel(TRUE);
              ComPtr<ICoreWebView2DownloadOperation> download;
              LPWSTR uri = nullptr;
              auto tab = self.lock();
              // The load that became it ended as aborted, before this: it
              // wasn't the page failing.
              if (tab && SUCCEEDED(args->get_DownloadOperation(&download)) &&
                  SUCCEEDED(download->get_Uri(&uri))) {
                tab->Say("download",
                         {{flutter::EncodableValue("url"),
                           flutter::EncodableValue(
                               strings::Narrow(strings::Take(uri)))}});
              }
              return S_OK;
            })
            .Get(),
        &token);
  }
  ComPtr<ICoreWebView2_5> web5;
  if (SUCCEEDED(web_.As(&web5))) {
    web5->add_ClientCertificateRequested(
        Callback<ICoreWebView2ClientCertificateRequestedEventHandler>(
            [](ICoreWebView2*,
               ICoreWebView2ClientCertificateRequestedEventArgs* args) {
              args->put_Cancel(TRUE);
              return S_OK;
            })
            .Get(),
        &token);
  }
  ComPtr<ICoreWebView2_10> web10;
  if (SUCCEEDED(web_.As(&web10))) {
    web10->add_BasicAuthenticationRequested(
        Callback<ICoreWebView2BasicAuthenticationRequestedEventHandler>(
            [](ICoreWebView2*,
               ICoreWebView2BasicAuthenticationRequestedEventArgs* args) {
              args->put_Cancel(TRUE);
              return S_OK;
            })
            .Get(),
        &token);
  }
  ComPtr<ICoreWebView2_14> web14;
  if (SUCCEEDED(web_.As(&web14))) {
    web14->add_ServerCertificateErrorDetected(
        Callback<ICoreWebView2ServerCertificateErrorDetectedEventHandler>(
            [self](ICoreWebView2*,
                   ICoreWebView2ServerCertificateErrorDetectedEventArgs* args) {
              args->put_Action(
                  COREWEBVIEW2_SERVER_CERTIFICATE_ERROR_ACTION_CANCEL);
              COREWEBVIEW2_WEB_ERROR_STATUS status;
              LPWSTR uri = nullptr;
              auto tab = self.lock();
              if (tab && SUCCEEDED(args->get_ErrorStatus(&status)) &&
                  SUCCEEDED(args->get_RequestUri(&uri))) {
                tab->refused_ = {strings::Take(uri), status};
              }
              return S_OK;
            })
            .Get(),
        &token);
  }
  ComPtr<ICoreWebView2_18> web18;
  if (SUCCEEDED(web_.As(&web18))) {
    web18->add_LaunchingExternalUriScheme(
        Callback<ICoreWebView2LaunchingExternalUriSchemeEventHandler>(
            [](ICoreWebView2*,
               ICoreWebView2LaunchingExternalUriSchemeEventArgs* args) {
              args->put_Cancel(TRUE);
              return S_OK;
            })
            .Get(),
        &token);
  }
  ComPtr<ICoreWebView2_25> web25;
  if (SUCCEEDED(web_.As(&web25))) {
    web25->add_SaveAsUIShowing(
        Callback<ICoreWebView2SaveAsUIShowingEventHandler>(
            [](ICoreWebView2*, ICoreWebView2SaveAsUIShowingEventArgs* args) {
              args->put_Cancel(TRUE);
              return S_OK;
            })
            .Get(),
        &token);
  }
  ComPtr<ICoreWebView2_27> web27;
  if (SUCCEEDED(web_.As(&web27))) {
    web27->add_ScreenCaptureStarting(
        Callback<ICoreWebView2ScreenCaptureStartingEventHandler>(
            [](ICoreWebView2*,
               ICoreWebView2ScreenCaptureStartingEventArgs* args) {
              args->put_Cancel(TRUE);
              return S_OK;
            })
            .Get(),
        &token);
  }
}
