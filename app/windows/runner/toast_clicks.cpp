#include "toast_clicks.h"

#include <NotificationActivationCallback.h>
#include <wrl/client.h>
#include <wrl/implements.h>

#include <utility>

namespace {

using Microsoft::WRL::ClassicCom;
using Microsoft::WRL::Make;
using Microsoft::WRL::RuntimeClass;
using Microsoft::WRL::RuntimeClassFlags;

// The object a click is sent to.
class Activator
    : public RuntimeClass<RuntimeClassFlags<ClassicCom>,
                          INotificationActivationCallback> {
 public:
  explicit Activator(std::shared_ptr<ToastClicks::Clicked> clicked)
      : clicked_(std::move(clicked)) {}

  // |arguments| is the toast's `launch`; the AppUserModelID and what the
  // user typed (a toast of Nushi's has no box) aren't needed.
  IFACEMETHODIMP Activate(LPCWSTR app, LPCWSTR arguments,
                          const NOTIFICATION_USER_INPUT_DATA* data,
                          ULONG count) override {
    if (*clicked_) (*clicked_)(arguments == nullptr ? L"" : arguments);
    return S_OK;
  }

 private:
  std::shared_ptr<ToastClicks::Clicked> clicked_;
};

// The class's factory, which COM asks for an Activator for each click.
class Factory
    : public RuntimeClass<RuntimeClassFlags<ClassicCom>, IClassFactory> {
 public:
  explicit Factory(std::shared_ptr<ToastClicks::Clicked> clicked)
      : clicked_(std::move(clicked)) {}

  IFACEMETHODIMP CreateInstance(IUnknown* outer, REFIID iid,
                                void** out) override {
    if (out == nullptr) return E_POINTER;
    *out = nullptr;
    if (outer != nullptr) return CLASS_E_NOAGGREGATION;
    auto activator = Make<Activator>(clicked_);
    if (!activator) return E_OUTOFMEMORY;
    return activator.CopyTo(iid, out);
  }

  IFACEMETHODIMP LockServer(BOOL lock) override { return S_OK; }

 private:
  std::shared_ptr<ToastClicks::Clicked> clicked_;
};

}  // namespace

ToastClicks::ToastClicks(const CLSID& activator, Clicked clicked)
    : clicked_(std::make_shared<Clicked>(std::move(clicked))) {
  auto factory = Make<Factory>(clicked_);
  if (!factory) return;
  if (FAILED(CoRegisterClassObject(activator, factory.Get(),
                                   CLSCTX_LOCAL_SERVER, REGCLS_MULTIPLEUSE,
                                   &cookie_))) {
    cookie_ = 0;
  }
}

ToastClicks::~ToastClicks() {
  *clicked_ = nullptr;
  if (cookie_ != 0) CoRevokeClassObject(cookie_);
}
