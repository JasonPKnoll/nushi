#ifndef RUNNER_WEB_FILES_H_
#define RUNNER_WEB_FILES_H_

#include <windows.h>

#include <WebView2.h>

#include <memory>
#include <string>
#include <utility>

// A folder's files served to a web view as https://<host>/ (ADR 0179), in
// place of WebView2's folder mapping, which gives any file under it to
// anything that asks, a page's fetch and XHR too: a page's script could
// read a .env or a .git/config beside it. A file is served only if its
// type is one these know (by its name's extension), only to the kind of
// request that type is for (a style to a stylesheet, a picture to an
// image, a page to a document), never to fetch or XHR, and only if it's
// inside the folder once links are followed. A preview's documents also
// get an opaque origin (a CSP sandbox without allow-same-origin): no
// cookies, no storage, and no reading another document of the folder
// through a frame, as a `file:` page on the Mac can't.
class ServedFolder {
 public:
  // |folder| served as https://|host|/, a preview's (|page|) if its
  // documents are sandboxed; null if |folder| isn't a folder that can be
  // opened.
  static std::unique_ptr<ServedFolder> Open(std::wstring host,
                                            const std::wstring& folder,
                                            bool page);

  const std::wstring& host() const { return host_; }

  // The WebResourceRequested filter for the host's every address.
  std::wstring Filter() const { return L"https://" + host_ + L"/*"; }

  // Whether |uri| is an address of the host.
  bool Serves(const std::wstring& uri) const;

  // Answers |args|, a request for an address of the host: the file, or a
  // response that refuses it. Never left for the network.
  void Answer(ICoreWebView2Environment* env,
              ICoreWebView2WebResourceRequestedEventArgs* args) const;

 private:
  ServedFolder(std::wstring host, std::wstring root, bool page)
      : host_(std::move(host)), root_(std::move(root)), page_(page) {}

  std::wstring host_;  // in lower case, as WebView2 normalizes a request's
  // The folder's final path (links followed), `\\?\` and all.
  std::wstring root_;
  bool page_;
};

// Answers |args| with a 404: a request for a host no folder is served as
// any longer, which never goes to the network (or a proxy) either.
void Refuse(ICoreWebView2Environment* env,
            ICoreWebView2WebResourceRequestedEventArgs* args);

#endif  // RUNNER_WEB_FILES_H_
