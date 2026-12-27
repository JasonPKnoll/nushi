#ifndef RUNNER_TOASTS_H_
#define RUNNER_TOASTS_H_

#include <windows.h>

#include <optional>
#include <string>
#include <vector>

// Windows's toasts for one AppUserModelID (ADR 0178), through the
// Windows Runtime's `Windows.UI.Notifications` (its ABI, by WRL: no C++/WinRT,
// whose errors are exceptions the runner is built without). Each toast
// is named by a tag in a group, the pair Windows replaces a toast by and
// takes it back by; the app's side writes its XML.
class Toasts {
 public:
  explicit Toasts(std::wstring app);

  // Shows the toast |xml|, in place of any shown as |tag| in |group|.
  HRESULT Show(const std::wstring& xml, const std::wstring& tag,
               const std::wstring& group);

  // The app's toasts still in the notification centre, across launches.
  struct Name {
    std::wstring tag;
    std::wstring group;
  };
  HRESULT Delivered(std::vector<Name>* names);

  // Takes back every toast whose tag is one of |tags|, in any group.
  HRESULT Withdraw(const std::vector<std::wstring>& tags);

  // Takes back every toast in |group|.
  HRESULT Clear(const std::wstring& group);

  // Whether Windows shows the app's toasts: false when the user, a policy
  // or Windows turned them off; none when it doesn't say.
  std::optional<bool> Allowed();

 private:
  std::wstring app_;
};

#endif  // RUNNER_TOASTS_H_
