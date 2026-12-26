#include "file_stream.h"

#include <wrl/ftm.h>

#include <algorithm>

using Microsoft::WRL::ChainInterfaces;
using Microsoft::WRL::ClassicCom;
using Microsoft::WRL::ComPtr;
using Microsoft::WRL::FtmBase;
using Microsoft::WRL::RuntimeClass;
using Microsoft::WRL::RuntimeClassFlags;

namespace {

// The stream: its place is its own (a position in [0, length_]), each read
// a positioned one, so nothing else that reads the handle moves it.
class Stream : public RuntimeClass<RuntimeClassFlags<ClassicCom>,
                                   ChainInterfaces<IStream, ISequentialStream>,
                                   FtmBase> {
 public:
  Stream(HANDLE file, uint64_t start, uint64_t length)
      : file_(file), start_(start), length_(length) {}
  ~Stream() override { CloseHandle(file_); }

  STDMETHODIMP Read(void* into, ULONG size, ULONG* read) override {
    ULONG got = 0;
    uint64_t left = length_ - std::min(at_, length_);
    ULONG want = static_cast<ULONG>(std::min<uint64_t>(size, left));
    while (got < want) {
      OVERLAPPED at{};
      uint64_t from = start_ + at_;
      at.Offset = static_cast<DWORD>(from);
      at.OffsetHigh = static_cast<DWORD>(from >> 32);
      DWORD n = 0;
      if (!ReadFile(file_, static_cast<BYTE*>(into) + got, want - got, &n,
                    &at)) {
        if (read) *read = got;
        return got > 0 ? S_FALSE : HRESULT_FROM_WIN32(GetLastError());
      }
      if (n == 0) break;  // the file got shorter
      got += n;
      at_ += n;
    }
    if (read) *read = got;
    return got == size ? S_OK : S_FALSE;
  }

  STDMETHODIMP Write(const void*, ULONG, ULONG*) override {
    return STG_E_ACCESSDENIED;
  }

  STDMETHODIMP Seek(LARGE_INTEGER move, DWORD origin,
                    ULARGE_INTEGER* now) override {
    int64_t base = 0;
    switch (origin) {
      case STREAM_SEEK_SET: base = 0; break;
      case STREAM_SEEK_CUR: base = static_cast<int64_t>(at_); break;
      case STREAM_SEEK_END: base = static_cast<int64_t>(length_); break;
      default: return STG_E_INVALIDFUNCTION;
    }
    int64_t to = base + move.QuadPart;
    if (to < 0) return STG_E_INVALIDFUNCTION;
    at_ = static_cast<uint64_t>(to);
    if (now) now->QuadPart = at_;
    return S_OK;
  }

  STDMETHODIMP Stat(STATSTG* stat, DWORD) override {
    if (stat == nullptr) return STG_E_INVALIDPOINTER;
    *stat = STATSTG{};
    stat->type = STGTY_STREAM;
    stat->cbSize.QuadPart = length_;
    stat->grfMode = STGM_READ;
    return S_OK;
  }

  STDMETHODIMP SetSize(ULARGE_INTEGER) override { return E_NOTIMPL; }
  STDMETHODIMP CopyTo(IStream*, ULARGE_INTEGER, ULARGE_INTEGER*,
                      ULARGE_INTEGER*) override {
    return E_NOTIMPL;
  }
  STDMETHODIMP Commit(DWORD) override { return E_NOTIMPL; }
  STDMETHODIMP Revert() override { return E_NOTIMPL; }
  STDMETHODIMP LockRegion(ULARGE_INTEGER, ULARGE_INTEGER, DWORD) override {
    return STG_E_INVALIDFUNCTION;
  }
  STDMETHODIMP UnlockRegion(ULARGE_INTEGER, ULARGE_INTEGER, DWORD) override {
    return STG_E_INVALIDFUNCTION;
  }
  STDMETHODIMP Clone(IStream**) override { return E_NOTIMPL; }

 private:
  HANDLE file_;
  uint64_t start_;
  uint64_t length_;
  uint64_t at_ = 0;
};

}  // namespace

ComPtr<IStream> FileStream(HANDLE file, uint64_t start, uint64_t length) {
  auto stream = Microsoft::WRL::Make<Stream>(file, start, length);
  if (!stream) {
    CloseHandle(file);
    return nullptr;
  }
  ComPtr<IStream> out;
  stream.As(&out);
  return out;
}
