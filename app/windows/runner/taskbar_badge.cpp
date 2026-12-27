#include "taskbar_badge.h"

#include <utility>

namespace {

// An icon of |pixels|, |size| square: a 32-bit colour bitmap whose alpha
// is the shape, with an empty mask; nullptr for pixels of another size.
HICON MakeIcon(int size, const std::vector<uint8_t>& pixels) {
  if (size <= 0 || size > 256 ||
      pixels.size() != static_cast<size_t>(size) * size * 4) {
    return nullptr;
  }
  BITMAPV5HEADER header = {};
  header.bV5Size = sizeof(header);
  header.bV5Width = size;
  header.bV5Height = -size;  // top row first, as the pixels are
  header.bV5Planes = 1;
  header.bV5BitCount = 32;
  header.bV5Compression = BI_BITFIELDS;
  header.bV5RedMask = 0x00ff0000;
  header.bV5GreenMask = 0x0000ff00;
  header.bV5BlueMask = 0x000000ff;
  header.bV5AlphaMask = 0xff000000;
  void* bits = nullptr;
  HDC screen = GetDC(nullptr);
  HBITMAP color = CreateDIBSection(
      screen, reinterpret_cast<BITMAPINFO*>(&header), DIB_RGB_COLORS, &bits,
      nullptr, 0);
  ReleaseDC(nullptr, screen);
  if (color == nullptr || bits == nullptr) return nullptr;
  auto* out = static_cast<uint8_t*>(bits);
  for (size_t i = 0; i < pixels.size(); i += 4) {
    out[i] = pixels[i + 2];      // blue
    out[i + 1] = pixels[i + 1];  // green
    out[i + 2] = pixels[i];      // red
    out[i + 3] = pixels[i + 3];  // alpha
  }
  // A monochrome bitmap's rows are padded to 16 bits.
  std::vector<uint8_t> clear(((size + 15) / 16) * 2 * size, 0);
  HBITMAP mask = CreateBitmap(size, size, 1, 1, clear.data());
  ICONINFO info = {TRUE, 0, 0, mask, color};
  HICON icon = mask == nullptr ? nullptr : CreateIconIndirect(&info);
  if (mask != nullptr) DeleteObject(mask);
  DeleteObject(color);
  return icon;
}

}  // namespace

TaskbarBadge::TaskbarBadge(FlutterDesktopPluginRegistrarRef registrar,
                           HWND window)
    : registrar_(registrar),
      window_(window),
      button_made_(RegisterWindowMessageW(L"TaskbarButtonCreated")) {
  // An elevated Nushi still hears from Explorer, which isn't.
  ChangeWindowMessageFilterEx(window_, button_made_, MSGFLT_ALLOW, nullptr);
  FlutterDesktopPluginRegistrarRegisterTopLevelWindowProcDelegate(
      registrar_, &TaskbarBadge::Message, this);
}

TaskbarBadge::~TaskbarBadge() {
  FlutterDesktopPluginRegistrarUnregisterTopLevelWindowProcDelegate(
      registrar_, &TaskbarBadge::Message);
  if (icon_ != nullptr) DestroyIcon(icon_);
}

HRESULT TaskbarBadge::Show(int size, const std::vector<uint8_t>& pixels,
                           const std::wstring& description) {
  HICON icon = MakeIcon(size, pixels);
  if (icon == nullptr) return E_INVALIDARG;
  if (icon_ != nullptr) DestroyIcon(icon_);
  icon_ = icon;
  description_ = description;
  Apply();
  return S_OK;
}

void TaskbarBadge::Clear() {
  if (icon_ != nullptr) DestroyIcon(icon_);
  icon_ = nullptr;
  description_.clear();
  Apply();
}

// Sets the badge on the button, the taskbar's object made the first time.
// Before the button is made it fails, and the button's message sets it.
HRESULT TaskbarBadge::Apply() {
  if (!taskbar_) {
    Microsoft::WRL::ComPtr<ITaskbarList3> taskbar;
    HRESULT hr = CoCreateInstance(CLSID_TaskbarList, nullptr,
                                  CLSCTX_INPROC_SERVER, IID_PPV_ARGS(&taskbar));
    if (FAILED(hr)) return hr;
    hr = taskbar->HrInit();
    if (FAILED(hr)) return hr;
    taskbar_ = std::move(taskbar);
  }
  return taskbar_->SetOverlayIcon(
      window_, icon_, icon_ == nullptr ? nullptr : description_.c_str());
}

bool TaskbarBadge::Message(HWND window, UINT message, WPARAM wparam,
                           LPARAM lparam, void* self, LRESULT* result) {
  auto* badge = static_cast<TaskbarBadge*>(self);
  if (message == badge->button_made_ && window == badge->window_) {
    badge->taskbar_ = nullptr;  // a new taskbar's, after Explorer restarts
    badge->Apply();
  }
  return false;  // the window handles it too
}
