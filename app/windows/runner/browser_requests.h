#ifndef RUNNER_BROWSER_REQUESTS_H_
#define RUNNER_BROWSER_REQUESTS_H_

#include <windows.h>

#include <optional>
#include <set>
#include <string>

// Which of a browser tab's requests for a local address go on Windows (ADR
// 0176). WebView2's request filter doesn't say which document or worker sent
// a request, and the page on screen isn't always it: a site's page the user
// left for a local one sends its pagehide's beacon once the local page has
// committed, and a site's shared worker outlives its page for a moment (a
// probe, 2026-12-27). So a request is judged by its sender, as its headers
// name it, as well as by the page on screen. Windows' own: on the Mac
// WebKit's content rules judge a request.
namespace browser {

// What sent a request, as its |origin| and |referer| headers say: the
// Origin unless it's opaque (`null`), else the Referer; '' when neither
// says. A page can leave its Referer out but name no other origin.
// A failed read of either header gives no value.
std::optional<std::wstring> SenderOf(std::optional<std::wstring> origin,
                                     std::optional<std::wstring> referer);

// Whether |a| and |b| are of one origin: the scheme, host and port, a
// default port dropped.
bool SameOrigin(const std::wstring& a, const std::wstring& b);

// A request for a local address, other than the main frame's own load.
struct LocalRequest {
  std::wstring url;
  // SenderOf's, empty for no sender, nullopt for unreadable headers.
  std::optional<std::wstring> sender;
  // A shared or service worker's, not a document's (or its own worker's).
  bool worker = false;
};

// Whether |request| goes, in a tab whose page on screen is at |page|,
// |reaches| saying whether it may reach the local network (`ReachesLocal`,
// with the load in flight), |leaving| that a site's page left the tab for
// it a moment ago:
// - never when the page on screen can't reach or a header read failed;
// - one whose sender is named, when the sender may reach too (a site's
//   frame or worker in a local page doesn't);
// - one that names none (a page's `no-referrer`), from a document, unless
//   a site's page is leaving and the request isn't for the origin of the
//   page on screen; from a worker, never.
bool LetsRequest(const LocalRequest& request, const std::wstring& page,
                 bool reaches, bool leaving,
                 const std::set<std::wstring>& allowed);

}  // namespace browser

#endif  // RUNNER_BROWSER_REQUESTS_H_
