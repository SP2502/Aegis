#ifndef AEGIS_DESKTOP_CHANNEL_H_
#define AEGIS_DESKTOP_CHANNEL_H_

#include <flutter/encodable_value.h>
#include <flutter/flutter_engine.h>
#include <flutter/method_channel.h>
#include <shellapi.h>
#include <windows.h>

#include <memory>

// Current-user frontend lifecycle only. Never manages the service or network.
class DesktopChannel {
 public:
  DesktopChannel(flutter::FlutterEngine* engine, HWND window);
  ~DesktopChannel();

  bool HandleWindowMessage(UINT message, LPARAM lparam);

 private:
  using Value = flutter::EncodableValue;
  using Result = flutter::MethodResult<Value>;

  void Handle(const flutter::MethodCall<Value>& call,
              std::unique_ptr<Result> result);
  bool StartupEnabled() const;
  void SetStartupEnabled(bool enabled);
  void SetTrayVisible(bool visible);
  void ShowNotification(const std::wstring& title, const std::wstring& body);
  void OpenWindow() const;

  std::unique_ptr<flutter::MethodChannel<Value>> channel_;
  HWND window_;
  NOTIFYICONDATAW icon_{};
  bool tray_visible_ = false;
};

#endif  // AEGIS_DESKTOP_CHANNEL_H_
