#include "app_identity.h"

#include <shobjidl_core.h>

#include <cstdint>
#include <cwchar>

namespace {

// The installed app's AppUserModelID, the Linux app's id too (ADR 0104).
constexpr wchar_t kId[] = L"com.nushihq.Nushi";

// The installed app's activator, {6E2A7C14-9B3D-4F58-A1E0-5C8D2B7F4A93};
// a data folder's is this with the last 8 bytes its id's hash.
constexpr CLSID kActivator = {
    0x6e2a7c14,
    0x9b3d,
    0x4f58,
    {0xa1, 0xe0, 0x5c, 0x8d, 0x2b, 0x7f, 0x4a, 0x93}};

// The environment variable |name|, empty when it isn't set.
std::wstring Environment(const wchar_t* name) {
  DWORD n = GetEnvironmentVariableW(name, nullptr, 0);
  if (n == 0) return std::wstring();
  std::wstring value(n, L'\0');
  n = GetEnvironmentVariableW(name, value.data(), n);
  value.resize(n);
  return value;
}

// FNV-1a over |s|'s UTF-16 code units, 64 bits.
uint64_t Fnv1a64(const std::wstring& s) {
  uint64_t h = 14695981039346656037ull;
  for (wchar_t c : s) {
    h ^= static_cast<uint16_t>(c);
    h *= 1099511628211ull;
  }
  return h;
}

// |path|'s last name: a folder's own, whatever separators end it.
std::wstring LastName(std::wstring path) {
  while (!path.empty() && (path.back() == L'\\' || path.back() == L'/')) {
    path.pop_back();
  }
  size_t at = path.find_last_of(L"\\/");
  return at == std::wstring::npos ? path : path.substr(at + 1);
}

// This executable's full path.
std::wstring ExecutablePath() {
  std::wstring path(MAX_PATH, L'\0');
  while (true) {
    DWORD n = GetModuleFileNameW(nullptr, path.data(),
                                 static_cast<DWORD>(path.size()));
    if (n == 0) return std::wstring();
    if (n < path.size()) {
      path.resize(n);
      return path;
    }
    path.resize(path.size() * 2);
  }
}

// Sets the user's string value |name| (the key's default for nullptr) of
// |key| under HKEY_CURRENT_USER, making the key if it isn't there.
void SetValue(const std::wstring& key, const wchar_t* name,
              const std::wstring& value) {
  RegSetKeyValueW(HKEY_CURRENT_USER, key.c_str(), name, REG_SZ, value.c_str(),
                  static_cast<DWORD>((value.size() + 1) * sizeof(wchar_t)));
}

}  // namespace

const AppIdentity& NushiIdentity() {
  static const AppIdentity identity = [] {
    std::wstring data = Environment(L"NUSHI_DATA");
    if (data.empty()) return AppIdentity{kId, L"Nushi", kActivator, true};
    wchar_t hash[17];
    swprintf(hash, 17, L"%016llx",
             static_cast<unsigned long long>(Fnv1a64(data)));
    AppIdentity own{std::wstring(kId) + L".data" + hash,
                    L"Nushi (" + LastName(data) + L")", kActivator, false};
    uint64_t mix = Fnv1a64(own.id);
    for (int i = 0; i < 8; i++) {
      own.activator.Data4[i] = static_cast<unsigned char>(mix >> (8 * i));
    }
    return own;
  }();
  return identity;
}

void ClaimIdentity() {
  const AppIdentity& identity = NushiIdentity();
  SetCurrentProcessExplicitAppUserModelID(identity.id.c_str());
  std::wstring exe = ExecutablePath();
  if (exe.empty()) return;
  std::wstring folder = exe.substr(0, exe.find_last_of(L'\\') + 1);
  std::wstring key = L"Software\\Classes\\AppUserModelId\\" + identity.id;
  SetValue(key, L"DisplayName", identity.name);
  SetValue(key, L"IconUri", folder + L"app_icon.png");
  wchar_t activator[39];
  if (StringFromGUID2(identity.activator, activator, 39) == 0) return;
  SetValue(key, L"CustomActivator", activator);
  if (identity.launches) {
    SetValue(std::wstring(L"Software\\Classes\\CLSID\\") + activator +
                 L"\\LocalServer32",
             nullptr, L"\"" + exe + L"\"");
  }
}
