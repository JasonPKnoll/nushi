#ifndef RUNNER_BROWSER_STRINGS_H_
#define RUNNER_BROWSER_STRINGS_H_

#include <flutter/encodable_value.h>
#include <windows.h>

#include <cwchar>
#include <optional>
#include <string>

// What a browser tab's code (`browser_tab.cpp`) shares of strings and the
// channel's arguments: UTF-8 and UTF-16 both ways, whole (a page's address or
// history can be longer than the runner's Utf8FromUtf16 takes), WebView2's
// strings taken and freed, and a string put in a script.
namespace strings {

// |s| (UTF-8) as UTF-16.
inline std::wstring Wide(const std::string& s) {
  if (s.empty()) return std::wstring();
  int n = MultiByteToWideChar(CP_UTF8, 0, s.data(), static_cast<int>(s.size()),
                              nullptr, 0);
  std::wstring out(n, L'\0');
  MultiByteToWideChar(CP_UTF8, 0, s.data(), static_cast<int>(s.size()),
                      out.data(), n);
  return out;
}

// |s| as UTF-8.
inline std::string Narrow(const std::wstring& s) {
  if (s.empty()) return std::string();
  int n = WideCharToMultiByte(CP_UTF8, 0, s.data(), static_cast<int>(s.size()),
                              nullptr, 0, nullptr, nullptr);
  std::string out(n, '\0');
  WideCharToMultiByte(CP_UTF8, 0, s.data(), static_cast<int>(s.size()),
                      out.data(), n, nullptr, nullptr);
  return out;
}

// A string WebView2 allocated, taken and freed.
inline std::wstring Take(LPWSTR s) {
  if (s == nullptr) return std::wstring();
  std::wstring out(s);
  CoTaskMemFree(s);
  return out;
}

// The argument |key| of |args|, if it's a T.
template <typename T>
std::optional<T> Arg(const flutter::EncodableMap& args, const char* key) {
  auto it = args.find(flutter::EncodableValue(key));
  if (it == args.end()) return std::nullopt;
  if (auto v = std::get_if<T>(&it->second)) return *v;
  return std::nullopt;
}

// An integer argument, which the codec sends as 32 or 64 bits by its size.
inline std::optional<int64_t> Int(const flutter::EncodableMap& args,
                                  const char* key) {
  if (auto v = Arg<int32_t>(args, key)) return *v;
  return Arg<int64_t>(args, key);
}

// |s| as a script's string, JSON's escapes for what needs one.
inline std::wstring Quoted(const std::wstring& s) {
  std::wstring out = L"\"";
  for (wchar_t c : s) {
    if (c == L'"' || c == L'\\') {
      out += L'\\';
      out += c;
    } else if (c < 0x20 || c == 0x2028 || c == 0x2029) {
      wchar_t code[7];
      swprintf_s(code, L"\\u%04x", static_cast<unsigned>(c));
      out += code;
    } else {
      out += c;
    }
  }
  return out + L"\"";
}

}  // namespace strings

#endif  // RUNNER_BROWSER_STRINGS_H_
