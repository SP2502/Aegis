#include <flutter/dart_project.h>
#include <flutter/flutter_view_controller.h>
#include <windows.h>

#include <algorithm>

#include "flutter_window.h"
#include "utils.h"

namespace {
struct SetupSlot {
  HANDLE handle = nullptr;
  bool owned = false;
  ~SetupSlot() {
    if (owned) ::ReleaseMutex(handle);
    if (handle) ::CloseHandle(handle);
  }

  bool Acquire(bool handoff) {
    handle = ::CreateMutexExW(nullptr, L"Local\\AEGIS.SetupWindow.v1", 0,
                             SYNCHRONIZE | MUTEX_MODIFY_STATE);
    if (!handle) return false;
    const DWORD result = ::WaitForSingleObject(handle, handoff ? 5000 : 0);
    owned = result == WAIT_OBJECT_0 || result == WAIT_ABANDONED;
    return owned;
  }
};
}  // namespace

int APIENTRY wWinMain(_In_ HINSTANCE instance, _In_opt_ HINSTANCE prev,
                      _In_ wchar_t *command_line, _In_ int show_command) {
  // Attach to console when present (e.g., 'flutter run') or create a
  // new console when running with a debugger.
  if (!::AttachConsole(ATTACH_PARENT_PROCESS) && ::IsDebuggerPresent()) {
    CreateAndAttachConsole();
  }

  // Initialize COM, so that it is available for use in the library and/or
  // plugins.
  ::CoInitializeEx(nullptr, COINIT_APARTMENTTHREADED);

  flutter::DartProject project(L"data");
  // Impeller prepares its shaders before the first frame. On Intel HD 5500 that
  // took 3.4 s of a 4 s start and doubled memory; Skia starts in about 0.15 s.
  project.set_impeller_switch(flutter::ImpellerSwitch::Disabled);

  std::vector<std::string> command_line_arguments =
      GetCommandLineArguments();

  const auto has_arg = [&](const char* arg) {
    return std::find(command_line_arguments.begin(), command_line_arguments.end(),
                     arg) != command_line_arguments.end();
  };
  wchar_t module[MAX_PATH];
  const DWORD length = ::GetModuleFileNameW(nullptr, module, MAX_PATH);
  std::wstring filename;
  if (length && length < MAX_PATH) {
    filename.assign(module, length);
    const auto slash = filename.find_last_of(L"\\/");
    if (slash != std::wstring::npos) filename.erase(0, slash + 1);
  }
  SetupSlot setup;
  const bool installer =
      _wcsicmp(filename.c_str(), L"AegisUninstaller.exe") != 0 &&
      !has_arg("--uninstaller") &&
      (_wcsicmp(filename.c_str(), L"AegisInstaller.exe") == 0 ||
       has_arg("--installer"));
  if (installer) {
    // Older packages did not take the setup slot. Match their window as well.
    if (!setup.Acquire(has_arg("--wait-for-setup-handoff")) ||
        ::FindWindowW(L"FLUTTER_RUNNER_WIN32_WINDOW", L"AEGIS Desktop Setup")) {
      if (setup.owned) {
        ::ReleaseMutex(setup.handle);
        setup.owned = false;
      }
      command_line_arguments.emplace_back("--setup-already-open");
    }
  }

  project.set_dart_entrypoint_arguments(std::move(command_line_arguments));

  FlutterWindow window(project);
  Win32Window::Point origin(10, 10);
  Win32Window::Size size(1280, 720);
  if (!window.Create(L"AEGIS", origin, size)) {
    return EXIT_FAILURE;
  }
  window.SetQuitOnClose(true);

  ::MSG msg;
  while (::GetMessage(&msg, nullptr, 0, 0)) {
    ::TranslateMessage(&msg);
    ::DispatchMessage(&msg);
  }

  ::CoUninitialize();
  return EXIT_SUCCESS;
}
