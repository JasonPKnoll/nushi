#ifndef RUNNER_BROWSER_RULES_H_
#define RUNNER_BROWSER_RULES_H_

#include <windows.h>

#include <optional>
#include <set>
#include <string>

// Where a browser tab's page may go and what it may load on Windows (ADR
// 0094, 0176): the rules of `browser_local.dart` and `browser_navigation.dart`
// in C++, as WebView2 asks of each navigation and request at once, on the
// window's thread, with no way to wait for the app. Addresses are WebView2's,
// which are Chromium's canonical form: the scheme and host in lowercase, an
// IPv4 address dotted, an IPv6 one compressed in brackets.
namespace browser {

// The parts of an address that the rules read.
struct Address {
  std::wstring scheme;  // lowercase, without its colon
  std::wstring user;    // what's before an `@` in the authority
  std::wstring host;    // lowercase; an IPv6 address keeps its brackets
  std::wstring port;    // as written, '' for none
  std::wstring rest;    // the path, query and anchor
};

// |url|'s parts, or none for an address without a scheme. One with no `//`
// (`mailto:`, `about:blank`) has its whole tail as |rest|.
std::optional<Address> Parse(const std::wstring& url);

// Whether |host| (an address's, IPv6 with or without its brackets) is this
// computer or the local network, as `isLocalNetwork` says: loopback
// (`localhost` and `*.localhost`, 127.0.0.0/8, `::1`), 0.0.0.0/8 and `::`,
// the private ranges 10.0.0.0/8, 172.16.0.0/12 and 192.168.0.0/16,
// carrier-grade NAT's 100.64.0.0/10, link-local 169.254.0.0/16 and
// fe80::/10, unique local fc00::/7, an IPv4 address in IPv6 (`::ffff:…`),
// and a `.local` name. A trailing dot counts as none.
bool IsLocalNetwork(std::wstring host);

// Whether |url| is a web page a tab shows: http or https, a host, no user
// name (`inBrowserTab` less a blank page).
bool IsWebPage(const std::wstring& url);

// Whether a page at |address| may reach the local network: one there itself,
// or at a host of |allowed| (`reachesLocal`).
bool ReachesLocal(const std::wstring& address,
                  const std::set<std::wstring>& allowed);

// Whether a navigation to |url| from the address |from| takes a site's page
// to the local network (`blocksLocal`): never from an address there, or at
// a host of |allowed|; always from no page.
bool BlocksLocal(const std::wstring& url, const std::wstring& from,
                 const std::set<std::wstring>& allowed);

// Whether |a| and |b| are one address, as `sameAddress` says: the scheme and
// host in any case, an empty path as `/`, a default port dropped.
bool SameAddress(const std::wstring& a, const std::wstring& b);

// Who sent a tab's main frame where, for its block on the local network: the
// port of `NavigationSource`. The user's ask is bound to the load it names
// (the address typed, the history item Back or Forward goes to, the page a
// Reload loads) and to WebView2's kind for it, for a second, so a page's
// script that navigates meanwhile can't take it. A redirect comes from the
// address that redirected, not the page still on screen.
class NavigationSource {
 public:
  // The user asked for a load of |url| of WebView2's |kind|
  // (`COREWEBVIEW2_NAVIGATION_KIND`); an empty |url| takes back the ask.
  void Asked(int kind, const std::wstring& url);

  // A main frame's navigation to |url|, of |kind| (none when WebView2 doesn't
  // say), a server's redirect or not: whether the user asked for it, taking
  // the ask, and the address it comes from.
  struct Taken {
    bool asked;
    std::wstring from;
  };
  Taken Take(const std::wstring& url, std::optional<int> kind,
             bool redirect);

  // The main frame's navigation to |url| was let go: a redirect next comes
  // from it.
  void Flying(const std::wstring& url) { flight_ = url; }

  // A load committed at |url|: the page on screen is there now. Only a web
  // page's counts: a blank page keeps the address of the one that opened it.
  void Committed(const std::wstring& url);

  // The main frame's navigation ended without a page of its own.
  void Ended() { flight_.clear(); }

  // The committed page's address, and the one let go since (or '').
  const std::wstring& page() const { return page_; }
  const std::wstring& flight() const { return flight_; }

 private:
  struct Ask {
    int kind;
    std::wstring url;
    ULONGLONG at;
  };
  std::optional<Ask> ask_;
  std::wstring page_;
  std::wstring flight_;
};

}  // namespace browser

#endif  // RUNNER_BROWSER_RULES_H_
