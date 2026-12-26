#include "desktop_channel.h"

#include <flutter/standard_method_codec.h>

#include <cwchar>
#include <stdexcept>
#include <string>
#include <utility>
#include <vector>

#include "resource.h"

namespace {
constexpr UINT kTrayMessage = WM_APP + 0x4a4;
constexpr wchar_t kRunKey[] =
    L"Software\\Microsoft\\Windows\\CurrentVersion\\Run";
constexpr wchar_t kRunValue[] = L"AEGIS Desktop";
constexpr UINT kOpenCommand = 1;
constexpr UINT kExitCommand = 2;

struct DesktopError : std::runtime_error {
  DesktopError(std::string code, std::string message)
      : std::runtime_error(std::move(message)), code(std::move(code)) {}
  std::string code;
};

std::wstring ExecutableCommand() {
  std::vector<wchar_t> buffer(32768);
  const DWORD count = GetModuleFileNameW(nullptr, buffer.data(),
                                         static_cast<DWORD>(buffer.size()));
  if (!count || count >= buffer.size()) {
    throw DesktopError("STARTUP_FAILED", "Cannot locate the frontend executable.");
  }
  return L"\"" + std::wstring(buffer.data(), count) + L"\"";
}

std::wstring Wide(const std::string& value) {
  if (value.empty()) return {};
  const int count = MultiByteToWideChar(CP_UTF8, MB_ERR_INVALID_CHARS,
                                         value.data(),
                                         static_cast<int>(value.size()),
                                         nullptr, 0);
  if (!count) {
    throw DesktopError("INVALID_ARGUMENT", "Invalid notification text.");
  }
  std::wstring result(count, L'\0');
  MultiByteToWideChar(CP_UTF8, MB_ERR_INVALID_CHARS, value.data(),
                      static_cast<int>(value.size()), result.data(), count);
  return result;
}

void CopyBounded(wchar_t* target, size_t capacity, const std::wstring& value) {
  if (!capacity) return;
  wcsncpy_s(target, capacity, value.c_str(), capacity - 1);
}
}  // namespace

DesktopChannel::DesktopChannel(flutter::FlutterEngine* engine, HWND window)
    : window_(window) {
  channel_ = std::make_unique<flutter::MethodChannel<Value>>(
      engine->messenger(), "aegis/desktop_v1",
      &flutter::StandardMethodCodec::GetInstance());
  channel_->SetMethodCallHandler(
      [this](const auto& call, auto result) { Handle(call, std::move(result)); });
}

DesktopChannel::~DesktopChannel() {
  channel_->SetMethodCallHandler(nullptr);
  SetTrayVisible(false);
}

bool DesktopChannel::StartupEnabled() const {
  HKEY key = nullptr;
  const LONG open =
      RegOpenKeyExW(HKEY_CURRENT_USER, kRunKey, 0, KEY_QUERY_VALUE, &key);
  if (open == ERROR_FILE_NOT_FOUND) {
    return false;
  }
  if (open != ERROR_SUCCESS) {
    throw DesktopError("STARTUP_FAILED",
                       "Windows startup preference could not be read.");
  }
  DWORD type = 0;
  DWORD bytes = 0;
  LONG code = RegQueryValueExW(key, kRunValue, nullptr, &type, nullptr, &bytes);
  if (code == ERROR_FILE_NOT_FOUND) {
    RegCloseKey(key);
    return false;
  }
  if (code != ERROR_SUCCESS || type != REG_SZ || bytes < sizeof(wchar_t) ||
      bytes > 65536) {
    RegCloseKey(key);
    throw DesktopError("STARTUP_CONFLICT",
                       "The AEGIS startup entry is not owned by this frontend.");
  }
  std::vector<wchar_t> value(bytes / sizeof(wchar_t) + 1, L'\0');
  code = RegQueryValueExW(key, kRunValue, nullptr, &type,
                          reinterpret_cast<BYTE*>(value.data()), &bytes);
  RegCloseKey(key);
  if (code != ERROR_SUCCESS) {
    throw DesktopError("STARTUP_FAILED",
                       "Windows startup preference could not be read.");
  }
  if (std::wstring(value.data()) != ExecutableCommand()) {
    throw DesktopError("STARTUP_CONFLICT",
                       "The AEGIS startup entry points to a different executable.");
  }
  return true;
}

void DesktopChannel::SetStartupEnabled(bool enabled) {
  HKEY key = nullptr;
  const LONG open = RegCreateKeyExW(HKEY_CURRENT_USER, kRunKey, 0, nullptr, 0,
                                     KEY_SET_VALUE, nullptr, &key, nullptr);
  if (open != ERROR_SUCCESS) {
    throw DesktopError("STARTUP_FAILED", "Windows startup preference could not be opened.");
  }
  LONG code = ERROR_SUCCESS;
  if (enabled) {
    const std::wstring command = ExecutableCommand();
    code = RegSetValueExW(
        key, kRunValue, 0, REG_SZ,
        reinterpret_cast<const BYTE*>(command.c_str()),
        static_cast<DWORD>((command.size() + 1) * sizeof(wchar_t)));
  } else {
    code = RegDeleteValueW(key, kRunValue);
    if (code == ERROR_FILE_NOT_FOUND) code = ERROR_SUCCESS;
  }
  RegCloseKey(key);
  if (code != ERROR_SUCCESS) {
    throw DesktopError("STARTUP_FAILED", "Windows startup preference could not be saved.");
  }
}

void DesktopChannel::SetTrayVisible(bool visible) {
  if (visible == tray_visible_) return;
  if (!visible) {
    Shell_NotifyIconW(NIM_DELETE, &icon_);
    tray_visible_ = false;
    return;
  }
  icon_ = {};
  icon_.cbSize = sizeof(icon_);
  icon_.hWnd = window_;
  icon_.uID = 1;
  icon_.uFlags = NIF_MESSAGE | NIF_ICON | NIF_TIP;
  icon_.uCallbackMessage = kTrayMessage;
  icon_.hIcon = LoadIconW(GetModuleHandleW(nullptr), MAKEINTRESOURCEW(IDI_APP_ICON));
  CopyBounded(icon_.szTip, ARRAYSIZE(icon_.szTip), L"AEGIS desktop");
  if (!icon_.hIcon || !Shell_NotifyIconW(NIM_ADD, &icon_)) {
    throw DesktopError("TRAY_FAILED", "Windows could not create the notification-area icon.");
  }
  icon_.uVersion = NOTIFYICON_VERSION_4;
  Shell_NotifyIconW(NIM_SETVERSION, &icon_);
  tray_visible_ = true;
}

void DesktopChannel::ShowNotification(const std::wstring& title,
                                      const std::wstring& body) {
  if (!tray_visible_) {
    throw DesktopError("TRAY_REQUIRED", "Enable the notification-area icon first.");
  }
  icon_.uFlags = NIF_INFO;
  icon_.dwInfoFlags = NIIF_INFO | NIIF_NOSOUND;
  CopyBounded(icon_.szInfoTitle, ARRAYSIZE(icon_.szInfoTitle), title);
  CopyBounded(icon_.szInfo, ARRAYSIZE(icon_.szInfo), body);
  if (!Shell_NotifyIconW(NIM_MODIFY, &icon_)) {
    throw DesktopError("NOTIFICATION_FAILED", "Windows did not accept the notification.");
  }
}

void DesktopChannel::OpenWindow() const {
  ShowWindow(window_, SW_RESTORE);
  SetForegroundWindow(window_);
}

bool DesktopChannel::HandleWindowMessage(UINT message, LPARAM lparam) {
  if (message != kTrayMessage) return false;
  const UINT event = LOWORD(lparam);
  if (event == WM_LBUTTONUP || event == WM_LBUTTONDBLCLK) {
    OpenWindow();
  } else if (event == WM_RBUTTONUP || event == WM_CONTEXTMENU) {
    POINT point{};
    GetCursorPos(&point);
    HMENU menu = CreatePopupMenu();
    if (menu) {
      AppendMenuW(menu, MF_STRING, kOpenCommand, L"Open AEGIS");
      AppendMenuW(menu, MF_SEPARATOR, 0, nullptr);
      AppendMenuW(menu, MF_STRING, kExitCommand, L"Exit frontend");
      SetForegroundWindow(window_);
      const UINT command = TrackPopupMenu(
          menu, TPM_RETURNCMD | TPM_RIGHTBUTTON, point.x, point.y, 0, window_, nullptr);
      DestroyMenu(menu);
      if (command == kOpenCommand) OpenWindow();
      if (command == kExitCommand) {
        channel_->InvokeMethod("exitRequested", std::make_unique<Value>());
      }
    }
  }
  return true;
}

void DesktopChannel::Handle(const flutter::MethodCall<Value>& call,
                            std::unique_ptr<Result> result) {
  try {
    if (call.method_name() == "getStartupEnabled") {
      result->Success(Value(StartupEnabled()));
      return;
    }
    const auto* map = call.arguments()
                          ? std::get_if<flutter::EncodableMap>(call.arguments())
                          : nullptr;
    if (!map) {
      result->Error("INVALID_ARGUMENT", "Object arguments required.");
      return;
    }
    if (call.method_name() == "setStartupEnabled") {
      const auto value = map->find(Value("enabled"));
      const auto* enabled = value == map->end()
                                ? nullptr
                                : std::get_if<bool>(&value->second);
      if (!enabled) throw DesktopError("INVALID_ARGUMENT", "Boolean enabled is required.");
      SetStartupEnabled(*enabled);
      result->Success();
      return;
    }
    if (call.method_name() == "setTrayVisible") {
      const auto value = map->find(Value("visible"));
      const auto* visible = value == map->end()
                                ? nullptr
                                : std::get_if<bool>(&value->second);
      if (!visible) throw DesktopError("INVALID_ARGUMENT", "Boolean visible is required.");
      SetTrayVisible(*visible);
      result->Success();
      return;
    }
    if (call.method_name() == "showNotification") {
      const auto title_value = map->find(Value("title"));
      const auto body_value = map->find(Value("body"));
      const auto* title = title_value == map->end()
                              ? nullptr
                              : std::get_if<std::string>(&title_value->second);
      const auto* body = body_value == map->end()
                             ? nullptr
                             : std::get_if<std::string>(&body_value->second);
      if (!title || !body || title->empty() || body->empty()) {
        throw DesktopError("INVALID_ARGUMENT", "Notification title and body are required.");
      }
      ShowNotification(Wide(*title), Wide(*body));
      result->Success();
      return;
    }
    result->NotImplemented();
  } catch (const DesktopError& error) {
    result->Error(error.code, error.what());
  } catch (...) {
    result->Error("DESKTOP_FAILED", "Windows desktop integration failed.");
  }
}
