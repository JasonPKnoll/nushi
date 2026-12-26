#include "login_start.h"

#include <windows.h>

#include <cstdlib>
#include <string>
#include <vector>

#include "utils.h"

bool IsLoginStart() {
  const std::vector<std::string> args = GetCommandLineArguments();
  return args.size() == 1 && args[0] == "-login";
}

int StartDaemonAtLogin() {
  std::wstring self(MAX_PATH, L'\0');
  for (;;) {
    const DWORD n = ::GetModuleFileNameW(nullptr, self.data(),
                                         static_cast<DWORD>(self.size()));
    if (n == 0) {
      return EXIT_FAILURE;
    }
    if (n < self.size()) {  // whole: a cut path fills the buffer
      self.resize(n);
      break;
    }
    self.resize(self.size() * 2);
  }
  const size_t slash = self.find_last_of(L'\\');
  if (slash == std::wstring::npos) {
    return EXIT_FAILURE;
  }
  const std::wstring folder = self.substr(0, slash);
  const std::wstring daemon = folder + L"\\nushid.exe";
  // Its own path quoted, as argv[0], and no argument: the app's launch's.
  std::wstring command = L"\"" + daemon + L"\"";
  STARTUPINFOW startup = {};
  startup.cb = sizeof(startup);
  PROCESS_INFORMATION process = {};
  if (!::CreateProcessW(daemon.c_str(), command.data(), nullptr, nullptr,
                        FALSE, DETACHED_PROCESS | CREATE_NEW_PROCESS_GROUP,
                        nullptr, folder.c_str(), &startup, &process)) {
    return EXIT_FAILURE;
  }
  ::CloseHandle(process.hThread);
  ::CloseHandle(process.hProcess);
  return EXIT_SUCCESS;
}
