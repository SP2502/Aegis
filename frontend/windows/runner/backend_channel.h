#ifndef AEGIS_BACKEND_CHANNEL_H_
#define AEGIS_BACKEND_CHANNEL_H_
#include <flutter/flutter_engine.h>
#include <flutter/method_channel.h>
#include <flutter/encodable_value.h>
#include <windows.h>
#include <atomic>
#include <memory>
#include <mutex>
#include <string>
#include <thread>
#include <vector>

// Local IPC only. No backend lifecycle or network settings operations.
class BackendChannel {
 public:
  BackendChannel(flutter::FlutterEngine* engine, HWND window);
  ~BackendChannel();
  bool HandleWindowMessage(UINT message);
 private:
  using Value = flutter::EncodableValue;
  using Result = flutter::MethodResult<Value>;
  struct Completion { std::unique_ptr<Result> result; Value value;
    std::string code; std::string message; };
  void Handle(const flutter::MethodCall<Value>& call, std::unique_ptr<Result> result);
  void Begin(std::unique_ptr<Result> result, std::vector<uint8_t> request, DWORD timeout,
             std::vector<std::wstring> arguments = {});
  std::unique_ptr<flutter::MethodChannel<Value>> channel_;
  HWND window_;
  HANDLE cancel_;
  std::atomic<bool> busy_{false};
  std::thread worker_;
  std::mutex mutex_;
  std::unique_ptr<Completion> completion_;
};
#endif
