// The Windows runner's rules for a browser tab (`browser_rules.h`,
// `browser_requests.h`), tested without WebView2 or Flutter: the hosts
// `browser_local_test.dart` checks `isLocalNetwork` against (the file named
// as the program's argument), and the cases of its navigation tests that
// the C++ copy decides. CI's App build (Windows) job runs it.
#include <windows.h>

#include <fstream>
#include <iostream>
#include <optional>
#include <string>

#include "browser_requests.h"
#include "browser_rules.h"

namespace {

int failures = 0;
int checks = 0;

std::wstring Wide(const std::string& s) {
  if (s.empty()) return std::wstring();
  int n = MultiByteToWideChar(CP_UTF8, 0, s.data(), static_cast<int>(s.size()),
                              nullptr, 0);
  std::wstring out(n, L'\0');
  MultiByteToWideChar(CP_UTF8, 0, s.data(), static_cast<int>(s.size()),
                      out.data(), n);
  return out;
}

void Check(bool ok, const std::wstring& what) {
  checks++;
  if (!ok) {
    failures++;
    std::wcerr << L"FAIL: " << what << L"\n";
  }
}

// Every host of the shared list, as browser_local_test.dart reads it.
void Hosts(const char* path) {
  std::ifstream in(path);
  Check(in.good(), L"the hosts' list opens");
  int hosts = 0;
  for (std::string line; std::getline(in, line);) {
    if (!line.empty() && line.back() == '\r') line.pop_back();
    if (line.empty() || line[0] == '#') continue;
    size_t space = line.find(' ');
    std::string kind = line.substr(0, space);
    std::wstring host =
        space == std::string::npos ? L"" : Wide(line.substr(space + 1));
    Check(kind == "local" || kind == "not", Wide(line) + L": its kind");
    Check(browser::IsLocalNetwork(host) == (kind == "local"),
          L"IsLocalNetwork(" + host + L")");
    hosts++;
  }
  Check(hosts > 40, L"the list has its hosts");
}

void Pages() {
  const std::set<std::wstring> none;
  const std::set<std::wstring> tools = {L"tools.example"};
  Check(browser::IsWebPage(L"http://localhost:3000/"), L"a local page");
  Check(browser::IsWebPage(L"https://example.com"), L"a site's page");
  Check(!browser::IsWebPage(L"http://user@example.com/"), L"a user's name");
  Check(!browser::IsWebPage(L"file:///C:/notes.txt"), L"a file");
  Check(!browser::IsWebPage(L"about:blank"), L"a blank page");
  Check(!browser::IsWebPage(L"mailto:someone@example.com"), L"mail");
  Check(!browser::IsWebPage(L"http:///"), L"no host");
  Check(browser::ReachesLocal(L"http://localhost:5173/", none), L"dev");
  Check(browser::ReachesLocal(L"https://tools.example/", tools), L"let");
  Check(!browser::ReachesLocal(L"https://evil.example/", none), L"a site");
  Check(!browser::ReachesLocal(L"", none), L"no page");
  Check(!browser::ReachesLocal(L"about:blank", none), L"a blank page");
  // browser_local_test.dart's 'where a page's own navigation may go', for
  // the loads the user didn't ask for.
  const std::wstring dev = L"http://localhost:5173/";
  const std::wstring evil = L"https://evil.example/";
  struct Case {
    std::wstring url, from;
    const std::set<std::wstring>& allowed;
    bool blocks;
  };
  for (const Case& c : {
           Case{dev, evil, none, true},
           Case{L"http://192.168.1.1/", evil, none, true},
           Case{dev, L"about:blank", none, true},
           Case{dev, L"", none, true},
           Case{dev, L"http://localhost:3000/", none, false},
           Case{L"http://192.168.1.1/", L"http://printer.local/", none, false},
           Case{L"https://example.com/", L"http://localhost:3000/", none,
                false},
           Case{dev, L"https://tools.example/", tools, false},
           Case{L"https://example.org/", L"https://example.com/", none, false},
       }) {
    Check(browser::BlocksLocal(c.url, c.from, c.allowed) == c.blocks,
          L"BlocksLocal(" + c.url + L", " + c.from + L")");
  }
  Check(browser::SameAddress(L"HTTP://Example.COM", L"http://example.com/"),
        L"case and an empty path");
  Check(browser::SameAddress(L"http://example.com:80/a",
                             L"http://example.com/a"),
        L"http's default port");
  Check(browser::SameAddress(L"https://example.com:443/",
                             L"https://example.com/"),
        L"https's default port");
  Check(!browser::SameAddress(L"http://example.com/a", L"http://example.com/b"),
        L"another path");
  Check(!browser::SameAddress(L"", L""), L"no address");
}

// browser_local_test.dart's 'who sent the main frame', its main cases.
void Sources() {
  // COREWEBVIEW2_NAVIGATION_KIND's NEW_DOCUMENT and BACK_OR_FORWARD.
  const int typed = 2;
  const int step = 1;
  const std::wstring evil = L"https://evil.example/";
  const std::wstring dev = L"http://localhost:5173/";
  const std::wstring router = L"http://192.168.1.1/cgi-bin/reboot";
  {
    // The site's script goes first and takes nothing; the typed load is
    // the user's.
    browser::NavigationSource s;
    s.Committed(evil);
    s.Asked(typed, L"http://localhost:5173");
    auto script = s.Take(router, typed, false);
    Check(!script.asked && script.from == evil, L"a script's isn't asked");
    Check(s.Take(dev, typed, false).asked, L"the typed load is asked");
    Check(!s.Take(dev, typed, false).asked, L"an ask is taken once");
  }
  {
    // Back isn't a typed load, and a typed address isn't Back.
    browser::NavigationSource s;
    s.Committed(evil);
    s.Asked(step, dev);
    Check(!s.Take(dev, typed, false).asked, L"another kind isn't asked");
    s.Asked(step, dev);
    Check(!s.Take(dev, std::nullopt, false).asked, L"no kind isn't asked");
    s.Asked(step, dev);
    Check(s.Take(dev, step, false).asked, L"Back is asked");
  }
  {
    // A redirect comes from the address that redirected, and is never the
    // user's.
    browser::NavigationSource s;
    s.Committed(dev);
    s.Asked(typed, L"https://evil.example/next");
    s.Flying(L"https://evil.example/next");
    auto redirect = s.Take(router, typed, true);
    Check(!redirect.asked && redirect.from == L"https://evil.example/next",
          L"a redirect's sender");
    s.Ended();
    Check(s.Take(router, typed, true).from == dev, L"none in flight");
  }
  {
    // A blank page keeps the address of the one before; an ask lasts a
    // second.
    browser::NavigationSource s;
    s.Committed(evil);
    s.Committed(L"about:blank");
    Check(s.page() == evil, L"a blank page keeps the page");
    s.Asked(typed, dev);
    Sleep(1100);
    Check(!s.Take(dev, typed, false).asked, L"an ask runs out");
  }
}

// Who sent a request for a local address, and whether it goes.
void Requests() {
  const std::set<std::wstring> none;
  const std::set<std::wstring> tools = {L"tools.example"};
  Check(browser::SenderOf(L"https://site.example",
                          L"https://other.example/") == L"https://site.example",
        L"the Origin first");
  Check(browser::SenderOf(L"null", L"https://site.example/page") ==
            L"https://site.example/page",
        L"an opaque Origin names none");
  Check(browser::SenderOf(L"", L"") == L"", L"no sender");
  Check(browser::SameOrigin(L"http://localhost:8080/a",
                            L"http://localhost:8080/b"),
        L"one origin");
  Check(browser::SameOrigin(L"http://localhost/", L"http://LOCALHOST:80/"),
        L"a default port");
  Check(!browser::SameOrigin(L"http://localhost:8080/",
                             L"http://127.0.0.1:8080/"),
        L"another host");
  Check(!browser::SameOrigin(L"https://localhost/", L"http://localhost/"),
        L"another scheme");
  Check(!browser::SameOrigin(L"", L""), L"no origin");
  const std::wstring page = L"http://localhost:8080/app";
  const std::wstring own = L"http://localhost:8080/api";
  const std::wstring router = L"http://192.168.1.1/";
  // Even on a local page, neither an unreadable Origin nor an unreadable
  // Referer counts as both headers being absent.
  for (const auto& sender : {browser::SenderOf(std::nullopt, page),
                             browser::SenderOf(L"", std::nullopt)}) {
    Check(!browser::LetsRequest({router, sender, false}, page, true, false, none),
          L"unreadable sender");
  }
  auto lets = [&](const std::wstring& url, const std::wstring& sender,
                  bool worker, bool reaches, bool leaving,
                  const std::set<std::wstring>& allowed) {
    return browser::LetsRequest({url, sender, worker}, page, reaches, leaving,
                                allowed);
  };
  Check(!lets(router, page, false, false, false, none), L"a site's page");
  Check(lets(router, page, false, true, false, none), L"a local page's");
  Check(!lets(router, L"https://site.example/", false, true, false, none),
        L"a site's frame or leaving page");
  Check(!lets(router, L"https://site.example/w.js", true, true, false, none),
        L"a site's worker");
  Check(lets(router, L"https://tools.example/", false, true, false, tools),
        L"a site let through");
  Check(lets(router, L"", false, true, false, none), L"a no-referrer page's");
  Check(!lets(router, L"", true, true, false, none), L"a worker's, unnamed");
  Check(!lets(router, L"", false, true, true, none),
        L"unnamed while a site's page leaves");
  Check(lets(own, L"", false, true, true, none),
        L"unnamed for the page's own origin while one leaves");
  Check(lets(router, page, false, true, true, none),
        L"named while a site's page leaves");
}

}  // namespace

int main(int argc, char** argv) {
  if (argc < 2) {
    std::cerr << "usage: browser_rules_test <browser_local_hosts.txt>\n";
    return 2;
  }
  Hosts(argv[1]);
  Pages();
  Sources();
  Requests();
  std::wcout << checks << L" checks, " << failures << L" failed\n";
  return failures == 0 ? 0 : 1;
}
