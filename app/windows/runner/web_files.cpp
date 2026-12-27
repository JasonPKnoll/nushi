#include "web_files.h"

#include <wrl.h>

#include <cstdlib>
#include <cwchar>
#include <cwctype>
#include <optional>
#include <string>
#include <string_view>
#include <utility>
#include <vector>

#include "file_stream.h"

using Microsoft::WRL::ComPtr;

namespace {

// A kind of request (a COREWEBVIEW2_WEB_RESOURCE_CONTEXT) as a bit.
constexpr unsigned Bit(COREWEBVIEW2_WEB_RESOURCE_CONTEXT c) {
  return 1u << static_cast<unsigned>(c);
}
constexpr unsigned kDocument = Bit(COREWEBVIEW2_WEB_RESOURCE_CONTEXT_DOCUMENT);
constexpr unsigned kStyle = Bit(COREWEBVIEW2_WEB_RESOURCE_CONTEXT_STYLESHEET);
constexpr unsigned kImage = Bit(COREWEBVIEW2_WEB_RESOURCE_CONTEXT_IMAGE);
constexpr unsigned kMedia = Bit(COREWEBVIEW2_WEB_RESOURCE_CONTEXT_MEDIA);
constexpr unsigned kFont = Bit(COREWEBVIEW2_WEB_RESOURCE_CONTEXT_FONT);
constexpr unsigned kScript = Bit(COREWEBVIEW2_WEB_RESOURCE_CONTEXT_SCRIPT);
constexpr unsigned kTrack = Bit(COREWEBVIEW2_WEB_RESOURCE_CONTEXT_TEXT_TRACK);

// A type of file served: by its extension, its MIME type and the requests
// it may answer. Nothing answers fetch, XHR, an event source, a beacon or
// a manifest, and no type a page reads as data (JSON, text, WebAssembly)
// is here: those are what a script would read a file with.
struct Type {
  const wchar_t* extension;
  const wchar_t* mime;
  unsigned contexts;
};

constexpr Type kTypes[] = {
    {L"html", L"text/html", kDocument},
    {L"htm", L"text/html", kDocument},
    {L"xhtml", L"application/xhtml+xml", kDocument},
    {L"svg", L"image/svg+xml", kDocument | kImage},
    {L"pdf", L"application/pdf", kDocument},
    {L"css", L"text/css", kStyle},
    {L"js", L"text/javascript", kScript},
    {L"mjs", L"text/javascript", kScript},
    {L"png", L"image/png", kImage},
    {L"jpg", L"image/jpeg", kImage},
    {L"jpeg", L"image/jpeg", kImage},
    {L"gif", L"image/gif", kImage},
    {L"webp", L"image/webp", kImage},
    {L"avif", L"image/avif", kImage},
    {L"bmp", L"image/bmp", kImage},
    {L"ico", L"image/x-icon", kImage},
    {L"mp4", L"video/mp4", kMedia},
    {L"m4v", L"video/mp4", kMedia},
    {L"webm", L"video/webm", kMedia},
    {L"ogv", L"video/ogg", kMedia},
    {L"mov", L"video/quicktime", kMedia},
    {L"mp3", L"audio/mpeg", kMedia},
    {L"m4a", L"audio/mp4", kMedia},
    {L"aac", L"audio/aac", kMedia},
    {L"ogg", L"audio/ogg", kMedia},
    {L"oga", L"audio/ogg", kMedia},
    {L"opus", L"audio/ogg", kMedia},
    {L"wav", L"audio/wav", kMedia},
    {L"flac", L"audio/flac", kMedia},
    {L"woff", L"font/woff", kFont},
    {L"woff2", L"font/woff2", kFont},
    {L"ttf", L"font/ttf", kFont},
    {L"otf", L"font/otf", kFont},
    // WebView2 reports a <track>'s request as media, not as a text track.
    {L"vtt", L"text/vtt", kMedia | kTrack},
};

// What a preview's documents are sandboxed to: scripts, forms, dialogs,
// windows and a frame's link to the top (each window or navigation out is
// cancelled, and sent to the app after a press), but not
// allow-same-origin, so a document's origin is opaque. Its frames, a
// remote site's too, inherit the sandbox.
constexpr wchar_t kSandbox[] =
    L"Content-Security-Policy: sandbox allow-scripts allow-forms "
    L"allow-popups allow-modals allow-top-navigation-by-user-activation\n";

// A string WebView2 allocated, taken and freed.
std::wstring Take(LPWSTR s) {
  if (s == nullptr) return std::wstring();
  std::wstring out(s);
  CoTaskMemFree(s);
  return out;
}

// The type of the file |name| names, by its extension, case aside.
const Type* TypeOf(const std::wstring& name) {
  auto dot = name.rfind(L'.');
  if (dot == std::wstring::npos) return nullptr;
  const wchar_t* extension = name.c_str() + dot + 1;
  for (const Type& type : kTypes) {
    if (_wcsicmp(extension, type.extension) == 0) return &type;
  }
  return nullptr;
}

// |segment| of an address's path, its %-escapes decoded (as UTF-8), or
// nothing if they don't decode.
std::optional<std::wstring> Decoded(const std::wstring& segment) {
  std::string bytes;
  for (size_t i = 0; i < segment.size(); i++) {
    wchar_t c = segment[i];
    if (c == L'%' && i + 2 < segment.size() && iswxdigit(segment[i + 1]) &&
        iswxdigit(segment[i + 2])) {
      bytes.push_back(static_cast<char>(
          std::wcstoul(segment.substr(i + 1, 2).c_str(), nullptr, 16)));
      i += 2;
    } else if (c == L'%' || c < 0x21 || c > 0x7e) {
      return std::nullopt;  // the address is normalized: none of these
    } else {
      bytes.push_back(static_cast<char>(c));
    }
  }
  if (bytes.empty()) return std::wstring();
  int n = MultiByteToWideChar(CP_UTF8, MB_ERR_INVALID_CHARS, bytes.data(),
                              static_cast<int>(bytes.size()), nullptr, 0);
  if (n <= 0) return std::nullopt;
  std::wstring out(n, L'\0');
  MultiByteToWideChar(CP_UTF8, MB_ERR_INVALID_CHARS, bytes.data(),
                      static_cast<int>(bytes.size()), out.data(), n);
  return out;
}

// Whether |name| can only name a file in its folder: not empty, not `.` or
// `..`, no separator, stream (`:`) or wildcard, no control character, and
// not ending in a dot or a space (which Windows would drop, so two names
// would be one file).
bool PlainName(const std::wstring& name) {
  if (name.empty() || name == L"." || name == L"..") return false;
  if (name.back() == L'.' || name.back() == L' ') return false;
  for (wchar_t c : name) {
    if (c < 0x20 || c == 0x7f || wcschr(L"<>:\"/\\|?*", c)) return false;
  }
  return true;
}

// The handle's final path: links followed, `\\?\` and all.
std::wstring FinalPath(HANDLE handle) {
  DWORD n = GetFinalPathNameByHandleW(handle, nullptr, 0, FILE_NAME_NORMALIZED);
  if (n == 0) return std::wstring();
  std::wstring out(n, L'\0');
  n = GetFinalPathNameByHandleW(handle, out.data(), n, FILE_NAME_NORMALIZED);
  if (n == 0 || n >= out.size()) return std::wstring();
  out.resize(n);
  return out;
}

// Both paths are the normalized names returned by the file system. A
// case-sensitive directory can contain distinct siblings Site and site,
// so a link into the latter must fail even when the file type matches.
constexpr bool Inside(std::wstring_view root, std::wstring_view path) {
  return !root.empty() && path.size() > root.size() + 1 &&
         path[root.size()] == L'\\' && path.substr(0, root.size()) == root;
}

static_assert(Inside(L"C:\\Site", L"C:\\Site\\file.png"));
static_assert(!Inside(L"C:\\Site", L"C:\\site\\file.png"));
static_assert(!Inside(L"C:\\Site", L"C:\\Sites\\file.png"));

// The bytes [start, start + length) of a file of |size| a request's Range
// header asks for: one range of bytes, or all of them for none. Nothing
// for a range past the end, or one that's malformed or several.
std::optional<std::pair<uint64_t, uint64_t>> RangeOf(const std::wstring& range,
                                                     uint64_t size) {
  if (range.empty()) return std::make_pair(uint64_t{0}, size);
  const std::wstring prefix = L"bytes=";
  if (range.compare(0, prefix.size(), prefix) != 0) return std::nullopt;
  std::wstring spec = range.substr(prefix.size());
  auto dash = spec.find(L'-');
  if (dash == std::wstring::npos ||
      spec.find_first_not_of(L"0123456789-") != std::wstring::npos ||
      spec.find(L'-', dash + 1) != std::wstring::npos) {
    return std::nullopt;
  }
  std::wstring first = spec.substr(0, dash), last = spec.substr(dash + 1);
  if (first.size() > 18 || last.size() > 18) return std::nullopt;
  if (first.empty()) {  // the last N bytes
    if (last.empty()) return std::nullopt;
    uint64_t n = std::wcstoull(last.c_str(), nullptr, 10);
    if (n == 0) return std::nullopt;
    n = n < size ? n : size;
    if (n == 0) return std::nullopt;  // an empty file has no last bytes
    return std::make_pair(size - n, n);
  }
  uint64_t from = std::wcstoull(first.c_str(), nullptr, 10);
  uint64_t to =
      last.empty() ? size - 1 : std::wcstoull(last.c_str(), nullptr, 10);
  if (from >= size || to < from) return std::nullopt;
  if (to >= size) to = size - 1;
  return std::make_pair(from, to - from + 1);
}

// Sets |args|'s response: |status| with |headers| (lines, each ending in a
// newline) and |content|, or none.
void Respond(ICoreWebView2Environment* env,
             ICoreWebView2WebResourceRequestedEventArgs* args, int status,
             const wchar_t* reason, const std::wstring& headers,
             IStream* content = nullptr) {
  ComPtr<ICoreWebView2WebResourceResponse> response;
  std::wstring all = L"Cache-Control: no-store\n" + headers;
  if (SUCCEEDED(env->CreateWebResourceResponse(content, status, reason,
                                               all.c_str(), &response))) {
    args->put_Response(response.Get());
  }
}

}  // namespace

void Refuse(ICoreWebView2Environment* env,
            ICoreWebView2WebResourceRequestedEventArgs* args) {
  Respond(env, args, 404, L"Not Found", L"");
}

std::unique_ptr<ServedFolder> ServedFolder::Open(std::wstring host,
                                                 const std::wstring& folder,
                                                 bool page) {
  HANDLE handle = CreateFileW(
      folder.c_str(), FILE_READ_ATTRIBUTES,
      FILE_SHARE_READ | FILE_SHARE_WRITE | FILE_SHARE_DELETE, nullptr,
      OPEN_EXISTING, FILE_FLAG_BACKUP_SEMANTICS, nullptr);
  if (handle == INVALID_HANDLE_VALUE) return nullptr;
  BY_HANDLE_FILE_INFORMATION info{};
  bool folderish = GetFileInformationByHandle(handle, &info) &&
                   (info.dwFileAttributes & FILE_ATTRIBUTE_DIRECTORY);
  std::wstring root = folderish ? FinalPath(handle) : std::wstring();
  CloseHandle(handle);
  while (!root.empty() && root.back() == L'\\') root.pop_back();  // C:\ too
  if (root.empty()) return nullptr;
  CharLowerBuffW(host.data(), static_cast<DWORD>(host.size()));
  return std::unique_ptr<ServedFolder>(
      new ServedFolder(std::move(host), std::move(root), page));
}

bool ServedFolder::Serves(const std::wstring& uri) const {
  std::wstring prefix = L"https://" + host_ + L"/";
  return uri.size() >= prefix.size() &&
         _wcsnicmp(uri.c_str(), prefix.c_str(), prefix.size()) == 0;
}

void ServedFolder::Answer(
    ICoreWebView2Environment* env,
    ICoreWebView2WebResourceRequestedEventArgs* args) const {
  ComPtr<ICoreWebView2WebResourceRequest> request;
  if (FAILED(args->get_Request(&request))) return;
  LPWSTR s = nullptr;
  request->get_Uri(&s);
  std::wstring uri = Take(s);
  s = nullptr;
  request->get_Method(&s);
  std::wstring method = Take(s);
  COREWEBVIEW2_WEB_RESOURCE_CONTEXT context =
      COREWEBVIEW2_WEB_RESOURCE_CONTEXT_OTHER;
  args->get_ResourceContext(&context);

  // The file's names under the root, from the address's path.
  std::vector<std::wstring> names;
  bool plain = Serves(uri);
  if (plain) {
    std::wstring path = uri.substr(host_.size() + 9);  // "https://" + "/"
    path = path.substr(0, path.find_first_of(L"?#"));
    for (size_t from = 0; plain;) {
      size_t to = path.find(L'/', from);
      auto name = Decoded(path.substr(from, to - from));
      plain = name && PlainName(*name);
      if (plain) names.push_back(*name);
      if (to == std::wstring::npos) break;
      from = to + 1;
    }
  }
  const Type* type = plain ? TypeOf(names.back()) : nullptr;
  if (type == nullptr) return Refuse(env, args);
  if (!(type->contexts & Bit(context))) {
    return Respond(env, args, 403, L"Forbidden", L"");
  }
  bool head = method == L"HEAD";
  if (!head && method != L"GET") {
    return Respond(env, args, 405, L"Method Not Allowed",
                   L"Allow: GET, HEAD\n");
  }

  // The file, only if it's a regular one inside the root once links are
  // followed (a link to elsewhere is refused, as a name with `..` is), and
  // of the type asked for by its own name: not a link, or a short 8.3 name
  // (`DATA~1.PNG`), that gives another file a type it hasn't.
  std::wstring path = root_;
  for (const auto& name : names) path += L"\\" + name;
  HANDLE file = CreateFileW(
      path.c_str(), GENERIC_READ,
      FILE_SHARE_READ | FILE_SHARE_WRITE | FILE_SHARE_DELETE, nullptr,
      OPEN_EXISTING, FILE_FLAG_SEQUENTIAL_SCAN, nullptr);
  if (file == INVALID_HANDLE_VALUE) return Refuse(env, args);
  BY_HANDLE_FILE_INFORMATION info{};
  std::wstring final_path = FinalPath(file);
  LARGE_INTEGER size{};
  if (GetFileType(file) != FILE_TYPE_DISK ||
      !GetFileInformationByHandle(file, &info) ||
      (info.dwFileAttributes & FILE_ATTRIBUTE_DIRECTORY) ||
      !GetFileSizeEx(file, &size) || !Inside(root_, final_path) ||
      TypeOf(final_path.substr(final_path.rfind(L'\\') + 1)) != type) {
    CloseHandle(file);
    return Refuse(env, args);
  }

  ComPtr<ICoreWebView2HttpRequestHeaders> asked;
  std::wstring range;
  if (SUCCEEDED(request->get_Headers(&asked))) {
    BOOL has = FALSE;
    if (SUCCEEDED(asked->Contains(L"Range", &has)) && has) {
      s = nullptr;
      asked->GetHeader(L"Range", &s);
      range = Take(s);
    }
  }
  uint64_t total = static_cast<uint64_t>(size.QuadPart);
  auto part = RangeOf(range, total);
  if (!part) {
    CloseHandle(file);
    return Respond(env, args, 416, L"Range Not Satisfiable",
                   L"Content-Range: bytes */" + std::to_wstring(total) + L"\n");
  }
  std::wstring headers = std::wstring(L"Content-Type: ") + type->mime +
                         L"\nX-Content-Type-Options: nosniff\n"
                         L"Accept-Ranges: bytes\n"
                         L"Content-Length: " +
                         std::to_wstring(part->second) + L"\n";
  if (!range.empty()) {
    headers += L"Content-Range: bytes " + std::to_wstring(part->first) + L"-" +
               std::to_wstring(part->first + part->second - 1) + L"/" +
               std::to_wstring(total) + L"\n";
  }
  if (page_ && context == COREWEBVIEW2_WEB_RESOURCE_CONTEXT_DOCUMENT) {
    headers += kSandbox;
  }
  // A module script, a font and a `crossorigin` style are CORS requests,
  // and a sandboxed page's origin is opaque: it may use them as it uses a
  // plain style. Pictures and media get none, so a script can't read
  // their pixels or samples through a canvas. Fetch is refused whatever
  // this says.
  if (page_ && (type->contexts & (kStyle | kScript | kFont))) {
    headers += L"Access-Control-Allow-Origin: *\n";
  }
  int status = range.empty() ? 200 : 206;
  const wchar_t* reason = range.empty() ? L"OK" : L"Partial Content";
  if (head) {
    CloseHandle(file);
    return Respond(env, args, status, reason, headers);
  }
  ComPtr<IStream> content = FileStream(file, part->first, part->second);
  if (!content) return Respond(env, args, 500, L"Internal Server Error", L"");
  Respond(env, args, status, reason, headers, content.Get());
}
