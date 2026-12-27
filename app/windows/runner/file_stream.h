#ifndef RUNNER_FILE_STREAM_H_
#define RUNNER_FILE_STREAM_H_

#include <windows.h>
#include <objidl.h>
#include <wrl.h>

#include <cstdint>

// A read-only stream of |length| bytes of the file |file| holds, from
// |start|, for a web view's response (web_files.cpp): agile, as WebView2
// reads a response's content off the window's thread, and over the handle
// that was checked, not the path opened again. It closes |file| when it
// goes, and takes it in any case.
Microsoft::WRL::ComPtr<IStream> FileStream(HANDLE file, uint64_t start,
                                           uint64_t length);

#endif  // RUNNER_FILE_STREAM_H_
