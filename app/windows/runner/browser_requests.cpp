#include "browser_requests.h"

#include <optional>

#include "browser_rules.h"

namespace browser {

namespace {

// |url|'s origin as SameOrigin compares it, or none.
std::optional<std::wstring> OriginOf(const std::wstring& url) {
  auto a = Parse(url);
  if (!a || a->host.empty()) return std::nullopt;
  std::wstring port = a->port;
  if ((a->scheme == L"http" && port == L"80") ||
      (a->scheme == L"https" && port == L"443")) {
    port.clear();
  }
  return a->scheme + L"://" + a->host + L":" + port;
}

}  // namespace

std::optional<std::wstring> SenderOf(std::optional<std::wstring> origin,
                                     std::optional<std::wstring> referer) {
  if (!origin || !referer) return std::nullopt;
  if (!origin->empty() && *origin != L"null") return origin;
  return referer;
}

bool SameOrigin(const std::wstring& a, const std::wstring& b) {
  auto x = OriginOf(a);
  return x && x == OriginOf(b);
}

bool LetsRequest(const LocalRequest& request, const std::wstring& page,
                 bool reaches, bool leaving,
                 const std::set<std::wstring>& allowed) {
  if (!reaches || !request.sender) return false;
  if (!request.sender->empty()) return ReachesLocal(*request.sender, allowed);
  if (request.worker) return false;
  return !leaving || SameOrigin(request.url, page);
}

}  // namespace browser
