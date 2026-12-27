#include "browser_rules.h"

#include <array>
#include <cwctype>

namespace browser {

namespace {

// How long the user's ask holds (`userGesture`).
constexpr ULONGLONG kAskFor = 1000;

std::wstring Lower(std::wstring s) {
  for (auto& c : s) c = static_cast<wchar_t>(std::towlower(c));
  return s;
}

bool Digits(const std::wstring& s) {
  if (s.empty()) return false;
  for (wchar_t c : s) {
    if (c < L'0' || c > L'9') return false;
  }
  return true;
}

// |h|'s four numbers, if it's a dotted IPv4 address.
std::optional<std::array<int, 4>> Four(const std::wstring& h) {
  std::array<int, 4> n{};
  size_t at = 0;
  for (int i = 0; i < 4; i++) {
    size_t dot = h.find(L'.', at);
    if ((i < 3) != (dot != std::wstring::npos)) return std::nullopt;
    std::wstring part = h.substr(at, i < 3 ? dot - at : std::wstring::npos);
    if (!Digits(part) || part.size() > 3) return std::nullopt;
    n[i] = std::stoi(part);
    if (n[i] > 255) return std::nullopt;
    at = dot + 1;
  }
  return n;
}

// Whether the IPv6 address |h| is local: `::1`, `::`, an IPv4 one
// (`::ffff:…`), or its first group in fc00::/7 or fe80::/10.
bool LocalSix(const std::wstring& h) {
  if (h == L"::1" || h == L"::" || h.rfind(L"::ffff:", 0) == 0) return true;
  if (h.empty() || h[0] == L':') return false;
  std::wstring first = h.substr(0, h.find(L':'));
  if (first.empty() || first.size() > 4) return false;
  unsigned group = 0;
  for (wchar_t c : first) {
    if (!std::iswxdigit(c)) return false;
    group = group * 16 + (std::iswdigit(c) ? c - L'0' : (c | 0x20) - L'a' + 10);
  }
  return (group & 0xfe00) == 0xfc00 || (group & 0xffc0) == 0xfe80;
}

// |url| as `sameAddress` compares it, or '' for none.
std::wstring Plain(const std::wstring& url) {
  auto a = Parse(url);
  if (!a) return std::wstring();
  std::wstring port = a->port;
  if ((a->scheme == L"http" && port == L"80") ||
      (a->scheme == L"https" && port == L"443")) {
    port.clear();
  }
  std::wstring rest = a->rest;
  if (rest.empty() || rest[0] != L'/') rest = L"/" + rest;
  return a->scheme + L"://" + (a->user.empty() ? L"" : a->user + L"@") +
         a->host + (port.empty() ? L"" : L":" + port) + rest;
}

}  // namespace

std::optional<Address> Parse(const std::wstring& url) {
  size_t colon = url.find(L':');
  if (colon == 0 || colon == std::wstring::npos) return std::nullopt;
  Address a;
  a.scheme = Lower(url.substr(0, colon));
  for (wchar_t c : a.scheme) {
    if (!std::iswalnum(c) && c != L'+' && c != L'-' && c != L'.') {
      return std::nullopt;
    }
  }
  std::wstring tail = url.substr(colon + 1);
  if (tail.rfind(L"//", 0) != 0) {
    a.rest = tail;
    return a;
  }
  size_t end = tail.find_first_of(L"/?#", 2);
  std::wstring authority =
      tail.substr(2, end == std::wstring::npos ? std::wstring::npos : end - 2);
  a.rest = end == std::wstring::npos ? std::wstring() : tail.substr(end);
  size_t at = authority.rfind(L'@');
  if (at != std::wstring::npos) {
    a.user = authority.substr(0, at);
    authority = authority.substr(at + 1);
  }
  size_t port = std::wstring::npos;
  if (!authority.empty() && authority[0] == L'[') {
    size_t close = authority.find(L']');
    if (close == std::wstring::npos) return std::nullopt;
    if (close + 1 < authority.size()) {
      if (authority[close + 1] != L':') return std::nullopt;
      port = close + 1;
    }
  } else {
    port = authority.find(L':');
  }
  a.host = Lower(authority.substr(0, port));
  if (port != std::wstring::npos) a.port = authority.substr(port + 1);
  return a;
}

bool IsLocalNetwork(std::wstring host) {
  std::wstring h = Lower(std::move(host));
  if (h.size() >= 2 && h.front() == L'[' && h.back() == L']') {
    h = h.substr(1, h.size() - 2);
  }
  if (!h.empty() && h.back() == L'.') h.pop_back();
  if (h.empty()) return false;
  auto ends = [&h](const wchar_t* tail) {
    std::wstring t(tail);
    return h.size() > t.size() &&
           h.compare(h.size() - t.size(), t.size(), t) == 0;
  };
  if (h == L"localhost" || ends(L".localhost") || ends(L".local")) return true;
  if (h.find(L':') != std::wstring::npos) return LocalSix(h);
  auto four = Four(h);
  if (!four) return false;
  int a = (*four)[0], b = (*four)[1];
  return a == 127 || a == 0 || a == 10 || (a == 172 && b >= 16 && b <= 31) ||
         (a == 192 && b == 168) || (a == 100 && b >= 64 && b <= 127) ||
         (a == 169 && b == 254);
}

bool IsWebPage(const std::wstring& url) {
  auto a = Parse(url);
  return a && (a->scheme == L"http" || a->scheme == L"https") &&
         !a->host.empty() && a->user.empty();
}

bool ReachesLocal(const std::wstring& address,
                  const std::set<std::wstring>& allowed) {
  auto a = Parse(address);
  if (!a || a->host.empty()) return false;
  return IsLocalNetwork(a->host) || allowed.count(a->host) > 0;
}

bool BlocksLocal(const std::wstring& url, const std::wstring& from,
                 const std::set<std::wstring>& allowed) {
  if (!IsWebPage(url)) return false;
  return IsLocalNetwork(Parse(url)->host) && !ReachesLocal(from, allowed);
}

bool SameAddress(const std::wstring& a, const std::wstring& b) {
  std::wstring x = Plain(a);
  return !x.empty() && x == Plain(b);
}

void NavigationSource::Asked(int kind, const std::wstring& url) {
  if (url.empty()) {
    ask_.reset();
  } else {
    ask_ = Ask{kind, url, GetTickCount64()};
  }
}

NavigationSource::Taken NavigationSource::Take(const std::wstring& url,
                                               std::optional<int> kind,
                                               bool redirect) {
  bool asked = ask_ && kind && !redirect && ask_->kind == *kind &&
               SameAddress(ask_->url, url) &&
               GetTickCount64() - ask_->at <= kAskFor;
  if (asked) ask_.reset();
  return {asked, flight_.empty() || !redirect ? page_ : flight_};
}

void NavigationSource::Committed(const std::wstring& url) {
  flight_.clear();
  auto a = Parse(url);
  if (a && (a->scheme == L"http" || a->scheme == L"https")) page_ = url;
}

}  // namespace browser
