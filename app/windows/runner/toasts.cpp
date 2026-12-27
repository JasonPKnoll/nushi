#include "toasts.h"

#include <roapi.h>
#include <windows.data.xml.dom.h>
#include <windows.ui.notifications.h>
#include <wrl/client.h>
#include <wrl/wrappers/corewrappers.h>

#include <algorithm>
#include <utility>

namespace {

namespace dom = ABI::Windows::Data::Xml::Dom;
namespace ui = ABI::Windows::UI::Notifications;
using Microsoft::WRL::ComPtr;
using Microsoft::WRL::Wrappers::HString;
using Microsoft::WRL::Wrappers::HStringReference;

// |s|'s characters, borrowed for one call (|s| outlives it).
HStringReference Ref(const std::wstring& s) {
  return HStringReference(s.c_str(), static_cast<unsigned int>(s.size()));
}

// What |h| holds.
std::wstring Text(const HString& h) {
  UINT32 n = 0;
  const wchar_t* s = h.GetRawBuffer(&n);
  return std::wstring(s, n);
}

// The toast manager's statics.
HRESULT Manager(ComPtr<ui::IToastNotificationManagerStatics>* out) {
  return ::Windows::Foundation::GetActivationFactory(
      HStringReference(
          RuntimeClass_Windows_UI_Notifications_ToastNotificationManager)
          .Get(),
      out->ReleaseAndGetAddressOf());
}

// Toasts' history: those shown that are still in the notification centre.
HRESULT History(ComPtr<ui::IToastNotificationHistory>* out) {
  ComPtr<ui::IToastNotificationManagerStatics> manager;
  ComPtr<ui::IToastNotificationManagerStatics2> manager2;
  HRESULT hr = Manager(&manager);
  if (FAILED(hr)) return hr;
  hr = manager.As(&manager2);
  if (FAILED(hr)) return hr;
  return manager2->get_History(out->ReleaseAndGetAddressOf());
}

}  // namespace

Toasts::Toasts(std::wstring app) : app_(std::move(app)) {}

HRESULT Toasts::Show(const std::wstring& xml, const std::wstring& tag,
                     const std::wstring& group) {
  ComPtr<dom::IXmlDocument> doc;
  HRESULT hr = ::Windows::Foundation::ActivateInstance(
      HStringReference(RuntimeClass_Windows_Data_Xml_Dom_XmlDocument).Get(),
      doc.ReleaseAndGetAddressOf());
  if (FAILED(hr)) return hr;
  ComPtr<dom::IXmlDocumentIO> io;
  hr = doc.As(&io);
  if (FAILED(hr)) return hr;
  hr = io->LoadXml(Ref(xml).Get());
  if (FAILED(hr)) return hr;

  ComPtr<ui::IToastNotificationFactory> factory;
  hr = ::Windows::Foundation::GetActivationFactory(
      HStringReference(RuntimeClass_Windows_UI_Notifications_ToastNotification)
          .Get(),
      factory.ReleaseAndGetAddressOf());
  if (FAILED(hr)) return hr;
  ComPtr<ui::IToastNotification> toast;
  hr = factory->CreateToastNotification(doc.Get(), &toast);
  if (FAILED(hr)) return hr;
  ComPtr<ui::IToastNotification2> named;
  hr = toast.As(&named);
  if (FAILED(hr)) return hr;
  hr = named->put_Tag(Ref(tag).Get());
  if (FAILED(hr)) return hr;
  hr = named->put_Group(Ref(group).Get());
  if (FAILED(hr)) return hr;

  ComPtr<ui::IToastNotificationManagerStatics> manager;
  hr = Manager(&manager);
  if (FAILED(hr)) return hr;
  ComPtr<ui::IToastNotifier> notifier;
  hr = manager->CreateToastNotifierWithId(Ref(app_).Get(), &notifier);
  if (FAILED(hr)) return hr;
  return notifier->Show(toast.Get());
}

HRESULT Toasts::Delivered(std::vector<Name>* names) {
  ComPtr<ui::IToastNotificationHistory> history;
  HRESULT hr = History(&history);
  if (FAILED(hr)) return hr;
  ComPtr<ui::IToastNotificationHistory2> listing;
  hr = history.As(&listing);
  if (FAILED(hr)) return hr;
  ComPtr<ABI::Windows::Foundation::Collections::IVectorView<
      ui::ToastNotification*>>
      shown;
  hr = listing->GetHistoryWithId(Ref(app_).Get(), &shown);
  if (FAILED(hr)) return hr;
  UINT32 count = 0;
  hr = shown->get_Size(&count);
  if (FAILED(hr)) return hr;
  for (UINT32 i = 0; i < count; i++) {
    ComPtr<ui::IToastNotification> toast;
    ComPtr<ui::IToastNotification2> named;
    if (FAILED(shown->GetAt(i, &toast)) || FAILED(toast.As(&named))) continue;
    HString tag, group;
    if (FAILED(named->get_Tag(tag.GetAddressOf())) ||
        FAILED(named->get_Group(group.GetAddressOf()))) {
      continue;
    }
    names->push_back({Text(tag), Text(group)});
  }
  return S_OK;
}

HRESULT Toasts::Withdraw(const std::vector<std::wstring>& tags) {
  if (tags.empty()) return S_OK;
  std::vector<Name> shown;
  HRESULT hr = Delivered(&shown);
  if (FAILED(hr)) return hr;
  ComPtr<ui::IToastNotificationHistory> history;
  hr = History(&history);
  if (FAILED(hr)) return hr;
  for (const auto& [tag, group] : shown) {
    if (std::find(tags.begin(), tags.end(), tag) == tags.end()) continue;
    hr = history->RemoveGroupedTagWithId(Ref(tag).Get(), Ref(group).Get(),
                                         Ref(app_).Get());
    if (FAILED(hr)) return hr;
  }
  return S_OK;
}

HRESULT Toasts::Clear(const std::wstring& group) {
  ComPtr<ui::IToastNotificationHistory> history;
  HRESULT hr = History(&history);
  if (FAILED(hr)) return hr;
  return history->RemoveGroupWithId(Ref(group).Get(), Ref(app_).Get());
}

std::optional<bool> Toasts::Allowed() {
  ComPtr<ui::IToastNotificationManagerStatics> manager;
  ComPtr<ui::IToastNotifier> notifier;
  ui::NotificationSetting setting = ui::NotificationSetting_Enabled;
  if (FAILED(Manager(&manager)) ||
      FAILED(manager->CreateToastNotifierWithId(Ref(app_).Get(),
                                                &notifier)) ||
      FAILED(notifier->get_Setting(&setting))) {
    return std::nullopt;
  }
  return setting == ui::NotificationSetting_Enabled;
}
