#include "backend_channel.h"
#include <flutter/standard_method_codec.h>
#include <aclapi.h>
#include <sddl.h>
#include <shlobj.h>
#include <shellapi.h>
#include <algorithm>
#include <chrono>
#include <cwchar>
#include <stdexcept>

namespace {
constexpr UINT kComplete = WM_APP + 0x4a3;
constexpr DWORD kAccess = 0x00120083;
constexpr uint32_t kMax = 1048576;
struct Error : std::runtime_error {
  std::string code;
  Error(std::string c, std::string message) : std::runtime_error(message), code(c) {}
};
struct Handle {
  HANDLE h = INVALID_HANDLE_VALUE;
  explicit Handle(HANDLE value = INVALID_HANDLE_VALUE) : h(value) {}
  ~Handle() { if (h && h != INVALID_HANDLE_VALUE) CloseHandle(h); }
  Handle(const Handle&) = delete;
};
using Clock = std::chrono::steady_clock;
DWORD Remaining(Clock::time_point deadline) {
  const auto ms = std::chrono::duration_cast<std::chrono::milliseconds>(deadline-Clock::now()).count();
  if (ms <= 0) throw Error("TIMEOUT", "Backend request timed out. Inspect state before retrying a change.");
  return static_cast<DWORD>(ms);
}
void Exact(HANDLE pipe, uint8_t* data, DWORD bytes, bool write, HANDLE cancel, Clock::time_point deadline) {
  while (bytes) {
    Handle event(CreateEventW(nullptr, TRUE, FALSE, nullptr));
    if (!event.h) throw Error("IO_ERROR", "Cannot create bounded I/O event.");
    OVERLAPPED ov{}; ov.hEvent=event.h;
    DWORD moved=0;
    const BOOL ok=write ? WriteFile(pipe,data,bytes,&moved,&ov) : ReadFile(pipe,data,bytes,&moved,&ov);
    if (!ok && GetLastError()!=ERROR_IO_PENDING) throw Error("DISCONNECTED", "Backend pipe closed.");
    if (!ok) {
      HANDLE events[]={cancel,event.h};
      DWORD wait;
      try { wait=WaitForMultipleObjects(2,events,FALSE,Remaining(deadline)); }
      catch (...) { CancelIoEx(pipe,&ov);GetOverlappedResult(pipe,&ov,&moved,TRUE);throw; }
      if (wait!=WAIT_OBJECT_0+1) {
        CancelIoEx(pipe,&ov); GetOverlappedResult(pipe,&ov,&moved,TRUE);
        throw Error(wait==WAIT_OBJECT_0?"CANCELLED":"TIMEOUT", "Backend operation interrupted; refresh before retrying a change.");
      }
      if (!GetOverlappedResult(pipe,&ov,&moved,FALSE)) throw Error("DISCONNECTED", "Backend pipe closed.");
    }
    if (!moved || moved>bytes) throw Error("INVALID_RESPONSE", "Invalid backend byte count.");
    data+=moved;bytes-=moved;
  }
}
DWORD ServicePID() {
  SC_HANDLE manager=OpenSCManagerW(nullptr,nullptr,SC_MANAGER_CONNECT);
  if (!manager) throw Error("SERVICE_UNAVAILABLE", "Cannot query the installed AEGIS service.");
  SC_HANDLE service=OpenServiceW(manager,L"AEGIS",SERVICE_QUERY_STATUS);
  if (!service) {const DWORD code=GetLastError();CloseServiceHandle(manager);
    throw Error(code==ERROR_SERVICE_DOES_NOT_EXIST?"SERVICE_NOT_INSTALLED":"SERVICE_UNAVAILABLE", "The AEGIS service is not installed or cannot be queried.");}
  SERVICE_STATUS_PROCESS status{};DWORD needed=0;
  const BOOL ok=QueryServiceStatusEx(service,SC_STATUS_PROCESS_INFO,reinterpret_cast<BYTE*>(&status),sizeof(status),&needed);
  CloseServiceHandle(service);CloseServiceHandle(manager);
  if (!ok || status.dwCurrentState!=SERVICE_RUNNING || !status.dwProcessId)
    throw Error("SERVICE_UNAVAILABLE", "The installed AEGIS service is not running. Start it explicitly through authorized service management.");
  return status.dwProcessId;
}
std::vector<uint8_t> Exchange(std::vector<uint8_t> frame,DWORD timeout,HANDLE cancel) {
  if (frame.size()<5 || frame.size()>kMax+4) throw Error("MESSAGE_TOO_LARGE","Invalid request frame.");
  const uint32_t requestSize=(static_cast<uint32_t>(frame[0])<<24)|(static_cast<uint32_t>(frame[1])<<16)|(static_cast<uint32_t>(frame[2])<<8)|frame[3];
  if (!requestSize || requestSize!=frame.size()-4) throw Error("INVALID_ARGUMENT","Request length does not match frame.");
  const auto deadline=Clock::now()+std::chrono::milliseconds(timeout);
  const DWORD expected=ServicePID();
  HANDLE raw=INVALID_HANDLE_VALUE;
  while (raw==INVALID_HANDLE_VALUE) {
    if (WaitForSingleObject(cancel,0)==WAIT_OBJECT_0) throw Error("CANCELLED","Frontend closed its connection.");
    raw=CreateFileW(L"\\\\.\\pipe\\AEGIS.Control.v1",kAccess,0,nullptr,OPEN_EXISTING,
      FILE_FLAG_OVERLAPPED|SECURITY_SQOS_PRESENT|SECURITY_IDENTIFICATION,nullptr);
    if (raw!=INVALID_HANDLE_VALUE) break;
    if (GetLastError()!=ERROR_PIPE_BUSY) throw Error("SERVICE_UNAVAILABLE","Cannot open the authenticated AEGIS pipe.");
    WaitNamedPipeW(L"\\\\.\\pipe\\AEGIS.Control.v1",std::min<DWORD>(Remaining(deadline),100));
  }
  Handle pipe(raw);
  ULONG actual=0;
  if (!GetNamedPipeServerProcessId(pipe.h,&actual) || actual!=expected || ServicePID()!=actual)
    throw Error("SERVER_IDENTITY_MISMATCH","Pipe server does not match the running SCM service.");
  // CreateFile opens a byte-read client by default. The server uses byte mode;
  // do not request extra FILE_WRITE_ATTRIBUTES rights merely to set that default.
  Exact(pipe.h,frame.data(),static_cast<DWORD>(frame.size()),true,cancel,deadline);
  uint8_t prefix[4];Exact(pipe.h,prefix,4,false,cancel,deadline);
  const uint32_t n=(static_cast<uint32_t>(prefix[0])<<24)|(static_cast<uint32_t>(prefix[1])<<16)|(static_cast<uint32_t>(prefix[2])<<8)|prefix[3];
  if (!n || n>kMax) throw Error("MESSAGE_TOO_LARGE","Backend response exceeds protocol limits.");
  std::vector<uint8_t> response(n);Exact(pipe.h,response.data(),n,false,cancel,deadline);
  return response;
}
std::wstring Wide(const std::string& value) {
  const int n=MultiByteToWideChar(CP_UTF8,MB_ERR_INVALID_CHARS,value.data(),static_cast<int>(value.size()),nullptr,0);
  if (!n) throw Error("INVALID_ARGUMENT","Invalid command encoding.");
  std::wstring out(n,L'\0');MultiByteToWideChar(CP_UTF8,MB_ERR_INVALID_CHARS,value.data(),static_cast<int>(value.size()),out.data(),n);return out;
}
bool Trusted(PSID sid) {
  BYTE system[SECURITY_MAX_SID_SIZE],admin[SECURITY_MAX_SID_SIZE];DWORD a=sizeof(system),b=sizeof(admin);
  if (CreateWellKnownSid(WinLocalSystemSid,nullptr,system,&a)&&EqualSid(sid,system))return true;
  if (CreateWellKnownSid(WinBuiltinAdministratorsSid,nullptr,admin,&b)&&EqualSid(sid,admin))return true;
  BYTE installer[SECURITY_MAX_SID_SIZE];DWORD count=sizeof(installer),domainCount=256;wchar_t domain[256];SID_NAME_USE use;
  return LookupAccountNameW(nullptr,L"NT SERVICE\\TrustedInstaller",installer,&count,domain,&domainCount,&use)&&EqualSid(sid,installer);
}
void Protected(const std::wstring& path) {
  DWORD attrs=GetFileAttributesW(path.c_str());
  if (attrs==INVALID_FILE_ATTRIBUTES || (attrs&FILE_ATTRIBUTE_REPARSE_POINT))throw Error("UNTRUSTED_INSTALLATION","AEGIS CLI must be installed without reparse points in protected Program Files.");
  PSECURITY_DESCRIPTOR sd=nullptr;PSID owner=nullptr;PACL acl=nullptr;
  const DWORD code=GetNamedSecurityInfoW(path.c_str(),SE_FILE_OBJECT,OWNER_SECURITY_INFORMATION|DACL_SECURITY_INFORMATION,&owner,nullptr,&acl,nullptr,&sd);
  if(code!=ERROR_SUCCESS)throw Error("UNTRUSTED_INSTALLATION","Cannot inspect AEGIS installation security.");
  bool valid=owner && Trusted(owner) && acl;
  for(DWORD i=0;valid && i<acl->AceCount;i++) {
    void* raw=nullptr;if(!GetAce(acl,i,&raw)){valid=false;break;}
    const auto* header=static_cast<ACE_HEADER*>(raw);
    if(header->AceFlags&INHERIT_ONLY_ACE)continue;
    if(header->AceType==ACCESS_DENIED_ACE_TYPE)continue;
    if(header->AceType!=ACCESS_ALLOWED_ACE_TYPE){valid=false;break;}
    const auto* ace=static_cast<ACCESS_ALLOWED_ACE*>(raw);
    constexpr DWORD writes=GENERIC_ALL|GENERIC_WRITE|WRITE_DAC|WRITE_OWNER|DELETE|FILE_WRITE_DATA|FILE_APPEND_DATA|FILE_WRITE_EA|FILE_WRITE_ATTRIBUTES|FILE_DELETE_CHILD;
    if((ace->Mask&writes)&&!Trusted(reinterpret_cast<PSID>(const_cast<DWORD*>(&ace->SidStart))))valid=false;
  }
  LocalFree(sd);
  if(!valid)throw Error("UNTRUSTED_INSTALLATION","Untrusted write access to AEGIS CLI installation.");
}
bool Domain(const std::wstring& value) {
  return !value.empty()&&value.size()<=253&&value.find(L'.')!=std::wstring::npos&&
    std::none_of(value.begin(),value.end(),[](wchar_t c){return c<=32 || wcschr(L"\"\\/:*?#@",c)!=nullptr;});
}
bool Allowed(const std::vector<std::wstring>& a) {
  if(a.size()==2 && a[0]==L"commitment" && (a[1]==L"arm-partner"||a[1]==L"switch-partner"||a[1]==L"turn-off"||a[1]==L"cancel"))return true;
  if(a.size()==3 && a[0]==L"commitment") {
    if(a[1]==L"arm-cooldown"||a[1]==L"switch-cooldown")return a[2]==L"2"||a[2]==L"12"||a[2]==L"24"||a[2]==L"72";
    if(a[1]==L"request"||a[1]==L"approve")return a[2]==L"disable-adult"||a[2]==L"disable-safesearch"||
        a[2]==L"switch-to-cooldown"||a[2]==L"switch-to-partner"||a[2]==L"turn-off-guard";
  }
  if(a==std::vector<std::wstring>{L"protection",L"disable",L"adult",L"--confirm-approval"} ||
     a==std::vector<std::wstring>{L"safesearch",L"disable",L"--confirm-approval"})return true;
  if(a==std::vector<std::wstring>{L"--yes",L"network",L"activate",L"--resume-on-restart"})return true;
  if(a.size()==3&&a[0]==L"protection"&&(a[1]==L"enable"||a[1]==L"disable"))
    return a[2]==L"adult"||a[2]==L"gambling"||a[2]==L"malware"||a[2]==L"phishing";
  if(a==std::vector<std::wstring>{L"intelligence",L"update"} || a==std::vector<std::wstring>{L"safesearch",L"verify"} || a==std::vector<std::wstring>{L"safesearch",L"disable"} || a==std::vector<std::wstring>{L"safesearch",L"restore"})return true;
  if(a.size()>=3&&a.size()<=8&&a[0]==L"safesearch"&&a[1]==L"enable")return std::all_of(a.begin()+2,a.end(),[](const auto& p){return p==L"google"||p==L"bing"||p==L"duckduckgo"||p==L"brave"||p==L"ecosia"||p==L"youtube";});
  return a.size()==7&&a[0]==L"--scope"&&(a[1]==L"EXACT"||a[1]==L"SUBDOMAINS")&&a[2]==L"--action"&&(a[3]==L"BLOCK"||a[3]==L"ALLOW")&&a[4]==L"rules"&&a[5]==L"add"&&Domain(a[6]);
}
int Elevate(const std::vector<std::wstring>& args,HANDLE cancel) {
  struct Com { HRESULT initialized=CoInitializeEx(nullptr,COINIT_APARTMENTTHREADED|COINIT_DISABLE_OLE1DDE);
    ~Com(){if(SUCCEEDED(initialized))CoUninitialize();} } com;
  if(!Allowed(args))throw Error("UNSUPPORTED","This command is not supported by the reviewed elevation adapter.");
  PWSTR base=nullptr;
  if(FAILED(SHGetKnownFolderPath(FOLDERID_ProgramFiles,0,nullptr,&base)))throw Error("UNTRUSTED_INSTALLATION","Program Files cannot be located.");
  const std::wstring folder(base);CoTaskMemFree(base);
  const std::wstring install=folder+L"\\AEGIS",exe=install+L"\\aegisctl.exe";
  Protected(folder);Protected(install);Protected(exe);
  std::wstring parameters=L"--live ";
  for(const auto& arg:args)parameters+=L"\""+arg+L"\" ";
  SHELLEXECUTEINFOW info{};info.cbSize=sizeof(info);info.fMask=SEE_MASK_NOCLOSEPROCESS|SEE_MASK_NOASYNC;
  info.lpVerb=L"runas";info.lpFile=exe.c_str();info.lpParameters=parameters.c_str();info.lpDirectory=install.c_str();info.nShow=SW_SHOWNORMAL;
  if(!ShellExecuteExW(&info))throw Error(GetLastError()==ERROR_CANCELLED?"CONSENT_CANCELLED":"ADMIN_COMMAND_FAILED","Administrator authorization was not completed.");
  Handle process(info.hProcess);if(!process.h)throw Error("ADMIN_COMMAND_FAILED","Cannot observe the authorized CLI process.");
  HANDLE waits[]={cancel,process.h};
  if(WaitForMultipleObjects(2,waits,FALSE,95000)!=WAIT_OBJECT_0+1)
    throw Error("PERSISTENCE_UNCERTAIN","The CLI may still be completing. Refresh state before trying again; it was not terminated.");
  DWORD code=1;if(!GetExitCodeProcess(process.h,&code))throw Error("ADMIN_COMMAND_FAILED","Cannot read CLI completion.");
  return static_cast<int>(code);
}
}
BackendChannel::BackendChannel(flutter::FlutterEngine* engine,HWND window):window_(window),cancel_(CreateEventW(nullptr,TRUE,FALSE,nullptr)) {
  if(!cancel_)throw std::runtime_error("Cannot create frontend cancellation event");
  channel_=std::make_unique<flutter::MethodChannel<Value>>(engine->messenger(),"aegis/backend_v1",&flutter::StandardMethodCodec::GetInstance());
  channel_->SetMethodCallHandler([this](const auto& call,auto result){Handle(call,std::move(result));});
}
BackendChannel::~BackendChannel(){channel_->SetMethodCallHandler(nullptr);SetEvent(cancel_);if(worker_.joinable())worker_.join();CloseHandle(cancel_);}
void BackendChannel::Handle(const flutter::MethodCall<Value>& call,std::unique_ptr<Result> result) {
  if(call.method_name()=="cancel"){SetEvent(cancel_);result->Success();return;}
  const auto* map=call.arguments()?std::get_if<flutter::EncodableMap>(call.arguments()):nullptr;
  if(!map){result->Error("INVALID_ARGUMENT","Object arguments required.");return;}
  if(call.method_name()=="exchange") {
    const auto f=map->find(Value("frame")),t=map->find(Value("timeout_ms"));
    if(f==map->end()||t==map->end()){result->Error("INVALID_ARGUMENT","Frame and timeout required.");return;}
    const auto* frame=std::get_if<std::vector<uint8_t>>(&f->second);const auto* timeout=std::get_if<int32_t>(&t->second);
    if(!frame||!timeout||*timeout<1||*timeout>95000){result->Error("INVALID_ARGUMENT","Invalid bounded request.");return;}
    Begin(std::move(result),*frame,static_cast<DWORD>(*timeout));return;
  }
  if(call.method_name()=="elevateCli") {
    const auto value=map->find(Value("arguments"));
    const auto* list=value==map->end()?nullptr:std::get_if<flutter::EncodableList>(&value->second);
    if(!list||list->size()>8){result->Error("INVALID_ARGUMENT","Invalid CLI arguments.");return;}
    std::vector<std::wstring> args;
    try {for(const auto& v:*list){const auto* s=std::get_if<std::string>(&v);if(!s)throw Error("INVALID_ARGUMENT","String arguments required.");args.push_back(Wide(*s));}}
    catch(const Error& e){result->Error(e.code,e.what());return;}
    Begin(std::move(result),{},95000,std::move(args));return;
  }
  result->NotImplemented();
}
void BackendChannel::Begin(std::unique_ptr<Result> result,std::vector<uint8_t> request,DWORD timeout,std::vector<std::wstring> args) {
  if(busy_.exchange(true)){result->Error("BUSY","A local request is already in progress.");return;}
  if(worker_.joinable())worker_.join();ResetEvent(cancel_);
  worker_=std::thread([this,result=std::move(result),request=std::move(request),timeout,args=std::move(args)]()mutable{
    auto completion=std::make_unique<Completion>();completion->result=std::move(result);
    try {completion->value=args.empty()?Value(Exchange(std::move(request),timeout,cancel_)):Value(Elevate(args,cancel_));}
    catch(const Error& e){completion->code=e.code;completion->message=e.what();}
    catch(...){completion->code="IO_ERROR";completion->message="Local operation failed.";}
    {std::lock_guard<std::mutex> guard(mutex_);completion_=std::move(completion);}
    PostMessageW(window_,kComplete,0,0);
  });
}
bool BackendChannel::HandleWindowMessage(UINT message) {
  if(message!=kComplete)return false;
  { std::lock_guard<std::mutex> guard(mutex_); if(!completion_)return true; }
  if(worker_.joinable())worker_.join();
  std::unique_ptr<Completion> completion;{std::lock_guard<std::mutex> guard(mutex_);completion=std::move(completion_);}
  busy_=false;
  if(completion){if(completion->code.empty())completion->result->Success(completion->value);else completion->result->Error(completion->code,completion->message);}
  return true;
}
