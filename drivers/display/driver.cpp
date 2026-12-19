#ifndef WIN32_LEAN_AND_MEAN
#define WIN32_LEAN_AND_MEAN
#endif
#define NOMINMAX
#define WIN32_NO_STATUS
#include <windows.h>
#undef WIN32_NO_STATUS
#include <ntstatus.h>
#include <wdf.h>
#include <IddCx.h>
#include <d3d11.h>
#include <dxgi1_4.h>
#include <wrl/client.h>
#include "monitor.h"

namespace fracture::display {

using Microsoft::WRL::ComPtr;
using fracture::Frame;

constexpr GUID displayInterface = {0xe6455143, 0x9857, 0x451f, {0x85, 0x9a, 0xa7, 0xf7, 0x2d, 0xa3, 0x45, 0x45}};
constexpr GUID monitorContainer = {0x32da50a5, 0xeed4, 0x4698, {0xb1, 0xfa, 0xd2, 0x2d, 0x2a, 0x56, 0xad, 0x49}};
SRWLOCK adapterInitLock = SRWLOCK_INIT;

static_assert(fracture::enableDisplay == CTL_CODE(FILE_DEVICE_UNKNOWN, 0x800, METHOD_BUFFERED, FILE_ANY_ACCESS));
static_assert(fracture::readDisplay == CTL_CODE(FILE_DEVICE_UNKNOWN, 0x801, METHOD_BUFFERED, FILE_ANY_ACCESS));
static_assert(fracture::disableDisplay == CTL_CODE(FILE_DEVICE_UNKNOWN, 0x802, METHOD_BUFFERED, FILE_ANY_ACCESS));

class ScopedLock {
public:
    explicit ScopedLock(SRWLOCK& lock) : lock_(lock) { AcquireSRWLockExclusive(&lock_); }
    ~ScopedLock() { ReleaseSRWLockExclusive(&lock_); }
    ScopedLock(const ScopedLock&) = delete;
    ScopedLock& operator=(const ScopedLock&) = delete;
private:
    SRWLOCK& lock_;
};

struct DeviceState {
    SRWLOCK lifecycleLock;
    IDDCX_ADAPTER adapter;
    IDDCX_MONITOR monitor;
    WDFFILEOBJECT owner;
    ULONG ownerProcessId;
    bool powered;
    bool ready;
};

struct AdapterState {
    DeviceState* device;
};

struct SwapChainWorker;

struct MonitorState {
    SwapChainWorker* worker;
    SRWLOCK frameLock;
    uint64_t sequence;
    Frame* latest;
};

WDF_DECLARE_CONTEXT_TYPE_WITH_NAME(DeviceState, GetDeviceState);
WDF_DECLARE_CONTEXT_TYPE_WITH_NAME(AdapterState, GetAdapterState);
WDF_DECLARE_CONTEXT_TYPE_WITH_NAME(MonitorState, GetMonitorState);

struct SwapChainWorker {
    IDDCX_SWAPCHAIN swapChain;
    MonitorState* monitor;
    LUID adapterLuid;
    HANDLE newFrame;
    HANDLE stop;
    HANDLE thread;
};

void ClearFrame(MonitorState& monitor)
{
    ScopedLock lock(monitor.frameLock);
    if (monitor.latest) {
        SecureZeroMemory(monitor.latest, sizeof(Frame));
        HeapFree(GetProcessHeap(), 0, monitor.latest);
        monitor.latest = nullptr;
    }
}

bool PublishFrame(MonitorState& monitor, const D3D11_MAPPED_SUBRESOURCE& mapping)
{
    ScopedLock lock(monitor.frameLock);
    if (!monitor.latest) {
        monitor.latest = static_cast<Frame*>(HeapAlloc(GetProcessHeap(), HEAP_ZERO_MEMORY, sizeof(Frame)));
        if (!monitor.latest) {
            return false;
        }
    }
    auto& frame = *monitor.latest;
    if (!fracture::ScaleDesktop(static_cast<const uint8_t*>(mapping.pData), mapping.RowPitch, frame)) {
        return false;
    }
    frame.version = fracture::frameVersion;
    frame.width = fracture::panelWidth;
    frame.height = fracture::panelHeight;
    frame.stride = fracture::panelStride;
    frame.sequence = ++monitor.sequence;
    return true;
}

void ProcessSwapChain(SwapChainWorker& worker)
{
    ComPtr<IDXGIFactory4> factory;
    ComPtr<IDXGIAdapter> adapter;
    if (FAILED(CreateDXGIFactory2(0, IID_PPV_ARGS(&factory))) ||
        FAILED(factory->EnumAdapterByLuid(worker.adapterLuid, IID_PPV_ARGS(&adapter)))) {
        return;
    }

    ComPtr<ID3D11Device> device;
    ComPtr<ID3D11DeviceContext> context;
    if (FAILED(D3D11CreateDevice(adapter.Get(), D3D_DRIVER_TYPE_UNKNOWN, nullptr, D3D11_CREATE_DEVICE_BGRA_SUPPORT,
                                nullptr, 0, D3D11_SDK_VERSION, &device, nullptr, &context))) {
        return;
    }
    ComPtr<IDXGIDevice> dxgi;
    if (FAILED(device.As(&dxgi))) {
        return;
    }
    IDARG_IN_SWAPCHAINSETDEVICE setDevice = {dxgi.Get()};
    if (FAILED(IddCxSwapChainSetDevice(worker.swapChain, &setDevice))) {
        return;
    }

    ComPtr<ID3D11Texture2D> staging;
    bool pendingCopy = false;
    HANDLE waits[] = {worker.stop, worker.newFrame};
    while (WaitForSingleObject(worker.stop, 0) == WAIT_TIMEOUT) {
        if (pendingCopy) {
            D3D11_MAPPED_SUBRESOURCE mapping{};
            HRESULT mapped = context->Map(staging.Get(), 0, D3D11_MAP_READ, D3D11_MAP_FLAG_DO_NOT_WAIT, &mapping);
            if (mapped == DXGI_ERROR_WAS_STILL_DRAWING) {
                if (WaitForSingleObject(worker.stop, 2) == WAIT_TIMEOUT) {
                    continue;
                }
                return;
            }
            if (FAILED(mapped)) {
                return;
            }
            const bool published = PublishFrame(*worker.monitor, mapping);
            context->Unmap(staging.Get(), 0);
            if (!published) {
                return;
            }
            pendingCopy = false;
        }

        IDARG_OUT_RELEASEANDACQUIREBUFFER acquired{};
        const HRESULT status = IddCxSwapChainReleaseAndAcquireBuffer(worker.swapChain, &acquired);
        if (status == E_PENDING) {
            const DWORD waited = WaitForMultipleObjects(ARRAYSIZE(waits), waits, FALSE, 16);
            if (waited == WAIT_OBJECT_0 + 1 || waited == WAIT_TIMEOUT) {
                continue;
            }
            return;
        }
        if (FAILED(status)) {
            return;
        }

        ComPtr<IDXGIResource> surface;
        surface.Attach(acquired.MetaData.pSurface);
        if (acquired.MetaData.HwProtectedSurface) {
            ClearFrame(*worker.monitor);
        } else {
            ComPtr<ID3D11Texture2D> texture;
            if (!surface || FAILED(surface.As(&texture))) {
                return;
            }
            D3D11_TEXTURE2D_DESC description{};
            texture->GetDesc(&description);
            if (description.Width != fracture::desktopWidth || description.Height != fracture::desktopHeight ||
                description.Format != DXGI_FORMAT_B8G8R8A8_UNORM || description.SampleDesc.Count != 1 ||
                description.MipLevels != 1 || description.ArraySize != 1) {
                ClearFrame(*worker.monitor);
            } else {
                if (!staging) {
                    description.Usage = D3D11_USAGE_STAGING;
                    description.BindFlags = 0;
                    description.CPUAccessFlags = D3D11_CPU_ACCESS_READ;
                    description.MiscFlags = 0;
                    if (FAILED(device->CreateTexture2D(&description, nullptr, &staging))) {
                        return;
                    }
                }
                context->CopyResource(staging.Get(), texture.Get());
                pendingCopy = true;
            }
        }
        surface.Reset();
        if (FAILED(IddCxSwapChainFinishedProcessingFrame(worker.swapChain))) {
            return;
        }
    }
}

DWORD WINAPI RunSwapChain(void* argument)
{
    auto& worker = *static_cast<SwapChainWorker*>(argument);
    ProcessSwapChain(worker);
    ClearFrame(*worker.monitor);
    // IddCx can assign a replacement after an adapter or swap-chain failure.
    WdfObjectDelete(worker.swapChain);
    return 0;
}

void StopSwapChain(MonitorState& monitor)
{
    auto* worker = monitor.worker;
    if (worker) {
        SetEvent(worker->stop);
        WaitForSingleObject(worker->thread, INFINITE);
        CloseHandle(worker->thread);
        CloseHandle(worker->stop);
        HeapFree(GetProcessHeap(), 0, worker);
        monitor.worker = nullptr;
    }
    ClearFrame(monitor);
}

EVT_WDF_DRIVER_DEVICE_ADD DeviceAdd;
EVT_WDF_DEVICE_D0_ENTRY DevicePowerOn;
EVT_WDF_DEVICE_D0_EXIT DevicePowerOff;
EVT_WDF_FILE_CLEANUP ClientCleanup;
EVT_IDD_CX_DEVICE_IO_CONTROL ClientControl;
EVT_IDD_CX_ADAPTER_INIT_FINISHED AdapterReady;
EVT_IDD_CX_ADAPTER_COMMIT_MODES CommitModes;
EVT_IDD_CX_PARSE_MONITOR_DESCRIPTION ParseDescription;
EVT_IDD_CX_MONITOR_GET_DEFAULT_DESCRIPTION_MODES DefaultModes;
EVT_IDD_CX_MONITOR_QUERY_TARGET_MODES TargetModes;
EVT_IDD_CX_MONITOR_ASSIGN_SWAPCHAIN AssignSwapChain;
EVT_IDD_CX_MONITOR_UNASSIGN_SWAPCHAIN UnassignSwapChain;

void FillSignal(DISPLAYCONFIG_VIDEO_SIGNAL_INFO& signal, bool targetMode)
{
    signal.activeSize = {fracture::desktopWidth, fracture::desktopHeight};
    signal.totalSize = {fracture::totalWidth, fracture::totalHeight};
    signal.vSyncFreq = {fracture::refreshHz, 1};
    signal.hSyncFreq = {fracture::refreshHz * fracture::totalHeight, 1};
    signal.pixelRate = fracture::pixelRate;
    signal.AdditionalSignalInfo.videoStandard = 255;
    signal.AdditionalSignalInfo.vSyncFreqDivider = targetMode ? 1 : 0;
    signal.scanLineOrdering = DISPLAYCONFIG_SCANLINE_ORDERING_PROGRESSIVE;
}

NTSTATUS StartMonitor(DeviceState& state)
{
    WDF_OBJECT_ATTRIBUTES attributes;
    WDF_OBJECT_ATTRIBUTES_INIT_CONTEXT_TYPE(&attributes, MonitorState);
    attributes.EvtCleanupCallback = [](WDFOBJECT object) {
        StopSwapChain(*GetMonitorState(object));
    };

    IDDCX_MONITOR_INFO monitor{};
    monitor.Size = sizeof(monitor);
    monitor.MonitorType = DISPLAYCONFIG_OUTPUT_TECHNOLOGY_INDIRECT_WIRED;
    monitor.MonitorDescription.Size = sizeof(monitor.MonitorDescription);
    monitor.MonitorDescription.Type = IDDCX_MONITOR_DESCRIPTION_TYPE_EDID;
    monitor.MonitorDescription.DataSize = sizeof(fracture::monitorEdid.bytes);
    monitor.MonitorDescription.pData = const_cast<uint8_t*>(fracture::monitorEdid.bytes);
    monitor.MonitorContainerId = monitorContainer;
    IDARG_IN_MONITORCREATE input = {&attributes, &monitor};
    IDARG_OUT_MONITORCREATE output{};
    NTSTATUS status = IddCxMonitorCreate(state.adapter, &input, &output);
    if (!NT_SUCCESS(status)) {
        return status;
    }
    IDARG_OUT_MONITORARRIVAL arrival{};
    status = IddCxMonitorArrival(output.MonitorObject, &arrival);
    if (!NT_SUCCESS(status)) {
        WdfObjectDelete(output.MonitorObject);
        return status;
    }
    state.monitor = output.MonitorObject;
    return STATUS_SUCCESS;
}

NTSTATUS StopMonitor(DeviceState& state)
{
    state.owner = nullptr;
    state.ownerProcessId = 0;
    if (!state.monitor) {
        return STATUS_SUCCESS;
    }
    const NTSTATUS status = IddCxMonitorDeparture(state.monitor);
    if (NT_SUCCESS(status)) {
        state.monitor = nullptr;
    }
    return status;
}

_Use_decl_annotations_
NTSTATUS DeviceAdd(WDFDRIVER, PWDFDEVICE_INIT init)
{
    WDF_PNPPOWER_EVENT_CALLBACKS power;
    WDF_PNPPOWER_EVENT_CALLBACKS_INIT(&power);
    power.EvtDeviceD0Entry = DevicePowerOn;
    power.EvtDeviceD0Exit = DevicePowerOff;
    WdfDeviceInitSetPnpPowerEventCallbacks(init, &power);

    WDF_FILEOBJECT_CONFIG files;
    WDF_FILEOBJECT_CONFIG_INIT(&files, nullptr, nullptr, ClientCleanup);
    files.FileObjectClass = static_cast<WDF_FILEOBJECT_CLASS>(
        WdfFileObjectWdfCannotUseFsContexts | WdfFileObjectCanBeOptional);
    WdfDeviceInitSetFileObjectConfig(init, &files, WDF_NO_OBJECT_ATTRIBUTES);

    IDD_CX_CLIENT_CONFIG idd;
    IDD_CX_CLIENT_CONFIG_INIT(&idd);
    idd.EvtIddCxDeviceIoControl = ClientControl;
    idd.EvtIddCxAdapterInitFinished = AdapterReady;
    idd.EvtIddCxAdapterCommitModes = CommitModes;
    idd.EvtIddCxParseMonitorDescription = ParseDescription;
    idd.EvtIddCxMonitorGetDefaultDescriptionModes = DefaultModes;
    idd.EvtIddCxMonitorQueryTargetModes = TargetModes;
    idd.EvtIddCxMonitorAssignSwapChain = AssignSwapChain;
    idd.EvtIddCxMonitorUnassignSwapChain = UnassignSwapChain;
    NTSTATUS status = IddCxDeviceInitConfig(init, &idd);
    if (!NT_SUCCESS(status)) {
        return status;
    }

    WDF_OBJECT_ATTRIBUTES attributes;
    WDF_OBJECT_ATTRIBUTES_INIT_CONTEXT_TYPE(&attributes, DeviceState);
    WDFDEVICE device;
    status = WdfDeviceCreate(&init, &attributes, &device);
    if (!NT_SUCCESS(status)) {
        return status;
    }
    status = IddCxDeviceInitialize(device);
    if (!NT_SUCCESS(status)) {
        return status;
    }
    return WdfDeviceCreateDeviceInterface(device, &displayInterface, nullptr);
}

_Use_decl_annotations_
NTSTATUS DevicePowerOn(WDFDEVICE device, WDF_POWER_DEVICE_STATE)
{
    auto& state = *GetDeviceState(device);
    ScopedLock lock(state.lifecycleLock);
    state.powered = true;
    if (state.adapter) {
        return STATUS_SUCCESS;
    }

    IDDCX_ENDPOINT_VERSION version{};
    version.Size = sizeof(version);
    version.MajorVer = 1;
    IDDCX_ADAPTER_CAPS caps{};
    caps.Size = sizeof(caps);
    caps.MaxMonitorsSupported = 1;
    caps.EndPointDiagnostics.Size = sizeof(caps.EndPointDiagnostics);
    caps.EndPointDiagnostics.GammaSupport = IDDCX_FEATURE_IMPLEMENTATION_NONE;
    caps.EndPointDiagnostics.TransmissionType = IDDCX_TRANSMISSION_TYPE_WIRED_OTHER;
    caps.EndPointDiagnostics.pEndPointFriendlyName = L"FractureOS TomTom";
    caps.EndPointDiagnostics.pEndPointManufacturerName = L"FractureOS";
    caps.EndPointDiagnostics.pEndPointModelName = L"TomTom ONE v6";
    caps.EndPointDiagnostics.pFirmwareVersion = &version;
    caps.EndPointDiagnostics.pHardwareVersion = &version;

    WDF_OBJECT_ATTRIBUTES attributes;
    WDF_OBJECT_ATTRIBUTES_INIT_CONTEXT_TYPE(&attributes, AdapterState);
    IDARG_IN_ADAPTER_INIT input = {device, &caps, &attributes};
    IDARG_OUT_ADAPTER_INIT output{};
    ScopedLock initialization(adapterInitLock);
    NTSTATUS status = IddCxAdapterInitAsync(&input, &output);
    if (NT_SUCCESS(status)) {
        state.adapter = output.AdapterObject;
        GetAdapterState(state.adapter)->device = &state;
    } else {
        state.powered = false;
    }
    return status;
}

_Use_decl_annotations_
NTSTATUS DevicePowerOff(WDFDEVICE device, WDF_POWER_DEVICE_STATE)
{
    auto& state = *GetDeviceState(device);
    ScopedLock lock(state.lifecycleLock);
    state.powered = false;
    return StopMonitor(state);
}

_Use_decl_annotations_
NTSTATUS AdapterReady(IDDCX_ADAPTER adapter, const IDARG_IN_ADAPTER_INIT_FINISHED* input)
{
    DeviceState* state;
    {
        ScopedLock initialization(adapterInitLock);
        state = GetAdapterState(adapter)->device;
    }
    ScopedLock lock(state->lifecycleLock);
    state->ready = NT_SUCCESS(input->AdapterInitStatus);
    return input->AdapterInitStatus;
}

_Use_decl_annotations_
NTSTATUS CommitModes(IDDCX_ADAPTER, const IDARG_IN_COMMITMODES*)
{
    // The monitor has one mode. IddCx drives frame delivery via swap-chain assignment.
    return STATUS_SUCCESS;
}

void FillMonitorMode(IDDCX_MONITOR_MODE& mode, IDDCX_MONITOR_MODE_ORIGIN origin)
{
    mode = {};
    mode.Size = sizeof(mode);
    mode.Origin = origin;
    FillSignal(mode.MonitorVideoSignalInfo, false);
}

_Use_decl_annotations_
NTSTATUS DefaultModes(IDDCX_MONITOR, const IDARG_IN_GETDEFAULTDESCRIPTIONMODES* input,
                      IDARG_OUT_GETDEFAULTDESCRIPTIONMODES* output)
{
    output->DefaultMonitorModeBufferOutputCount = 1;
    output->PreferredMonitorModeIdx = 0;
    if (input->DefaultMonitorModeBufferInputCount && input->pDefaultMonitorModes) {
        FillMonitorMode(input->pDefaultMonitorModes[0], IDDCX_MONITOR_MODE_ORIGIN_DRIVER);
    }
    return STATUS_SUCCESS;
}

_Use_decl_annotations_
NTSTATUS ParseDescription(const IDARG_IN_PARSEMONITORDESCRIPTION* input, IDARG_OUT_PARSEMONITORDESCRIPTION* output)
{
    if (input->MonitorDescription.DataSize != sizeof(fracture::monitorEdid.bytes) ||
        !input->MonitorDescription.pData ||
        memcmp(input->MonitorDescription.pData, fracture::monitorEdid.bytes, sizeof(fracture::monitorEdid.bytes))) {
        return STATUS_INVALID_PARAMETER;
    }
    output->MonitorModeBufferOutputCount = 1;
    output->PreferredMonitorModeIdx = 0;
    if (input->MonitorModeBufferInputCount && input->pMonitorModes) {
        FillMonitorMode(input->pMonitorModes[0], IDDCX_MONITOR_MODE_ORIGIN_MONITORDESCRIPTOR);
    }
    return STATUS_SUCCESS;
}

_Use_decl_annotations_
NTSTATUS TargetModes(IDDCX_MONITOR, const IDARG_IN_QUERYTARGETMODES* input, IDARG_OUT_QUERYTARGETMODES* output)
{
    output->TargetModeBufferOutputCount = 1;
    if (input->TargetModeBufferInputCount) {
        auto& mode = input->pTargetModes[0];
        mode = {};
        mode.Size = sizeof(mode);
        FillSignal(mode.TargetVideoSignalInfo.targetVideoSignalInfo, true);
    }
    return STATUS_SUCCESS;
}

_Use_decl_annotations_
NTSTATUS AssignSwapChain(IDDCX_MONITOR monitor, const IDARG_IN_SETSWAPCHAIN* input)
{
    auto& state = *GetMonitorState(monitor);
    StopSwapChain(state);
    auto* worker = static_cast<SwapChainWorker*>(HeapAlloc(GetProcessHeap(), HEAP_ZERO_MEMORY, sizeof(SwapChainWorker)));
    if (!worker) {
        return STATUS_GRAPHICS_INDIRECT_DISPLAY_ABANDON_SWAPCHAIN;
    }
    worker->swapChain = input->hSwapChain;
    worker->monitor = &state;
    worker->adapterLuid = input->RenderAdapterLuid;
    worker->newFrame = input->hNextSurfaceAvailable;
    worker->stop = CreateEventW(nullptr, TRUE, FALSE, nullptr);
    if (!worker->stop) {
        HeapFree(GetProcessHeap(), 0, worker);
        return STATUS_GRAPHICS_INDIRECT_DISPLAY_ABANDON_SWAPCHAIN;
    }
    worker->thread = CreateThread(nullptr, 0, RunSwapChain, worker, 0, nullptr);
    if (!worker->thread) {
        CloseHandle(worker->stop);
        HeapFree(GetProcessHeap(), 0, worker);
        return STATUS_GRAPHICS_INDIRECT_DISPLAY_ABANDON_SWAPCHAIN;
    }
    state.worker = worker;
    return STATUS_SUCCESS;
}

_Use_decl_annotations_
NTSTATUS UnassignSwapChain(IDDCX_MONITOR monitor)
{
    StopSwapChain(*GetMonitorState(monitor));
    return STATUS_SUCCESS;
}

EVT_WDF_REQUEST_IMPERSONATE GetClientSession;

_Use_decl_annotations_
void GetClientSession(WDFREQUEST, void* context)
{
    HANDLE token;
    if (OpenThreadToken(GetCurrentThread(), TOKEN_QUERY, TRUE, &token)) {
        DWORD returned = 0;
        DWORD session = 0;
        if (GetTokenInformation(token, TokenSessionId, &session, sizeof(session), &returned)) {
            *static_cast<DWORD*>(context) = session;
        }
        CloseHandle(token);
    }
}

NTSTATUS HandleControl(DeviceState& state, WDFREQUEST request, ULONG code, size_t& transferred)
{
    const ULONG processId = WdfRequestGetRequestorProcessId(request);
    const auto file = WdfRequestGetFileObject(request);
    DWORD session = 0;
    if (!file || !processId ||
        !NT_SUCCESS(WdfRequestImpersonate(request, SecurityIdentification, GetClientSession, &session)) || !session ||
        session != WTSGetActiveConsoleSessionId()) {
        return STATUS_ACCESS_DENIED;
    }

    ScopedLock lock(state.lifecycleLock);
    if (!state.powered || !state.ready) {
        return STATUS_DEVICE_NOT_READY;
    }
    if (code == fracture::enableDisplay) {
        if (state.owner) {
            return state.owner == file && state.ownerProcessId == processId ? STATUS_SUCCESS : STATUS_SHARING_VIOLATION;
        }
        // A failed departure can be retried before a new lease is granted.
        NTSTATUS status = StopMonitor(state);
        if (!NT_SUCCESS(status)) {
            return status;
        }
        status = StartMonitor(state);
        if (NT_SUCCESS(status)) {
            state.owner = file;
            state.ownerProcessId = processId;
        }
        return status;
    }
    if (state.owner != file || state.ownerProcessId != processId) {
        return STATUS_ACCESS_DENIED;
    }
    if (code == fracture::disableDisplay) {
        return StopMonitor(state);
    }

    void* output = nullptr;
    const NTSTATUS status = WdfRequestRetrieveOutputBuffer(request, sizeof(Frame), &output, nullptr);
    if (!NT_SUCCESS(status)) {
        return status;
    }
    auto& monitor = *GetMonitorState(state.monitor);
    ScopedLock frameLock(monitor.frameLock);
    if (!monitor.latest) {
        return STATUS_DEVICE_NOT_READY;
    }
    memcpy(output, monitor.latest, sizeof(Frame));
    transferred = sizeof(Frame);
    return STATUS_SUCCESS;
}

_Use_decl_annotations_
void ClientControl(WDFDEVICE device, WDFREQUEST request, size_t outputSize, size_t inputSize, ULONG code)
{
    size_t transferred = 0;
    NTSTATUS status = STATUS_INVALID_DEVICE_REQUEST;
    if (code == fracture::enableDisplay || code == fracture::readDisplay || code == fracture::disableDisplay) {
        if (inputSize || (code != fracture::readDisplay && outputSize)) {
            status = STATUS_INVALID_PARAMETER;
        } else {
            status = HandleControl(*GetDeviceState(device), request, code, transferred);
        }
    }
    WdfRequestCompleteWithInformation(request, status, transferred);
}

_Use_decl_annotations_
void ClientCleanup(WDFFILEOBJECT file)
{
    auto& state = *GetDeviceState(WdfFileObjectGetDevice(file));
    ScopedLock lock(state.lifecycleLock);
    if (state.owner == file) {
        StopMonitor(state);
    }
}

} // namespace fracture::display

extern "C" DRIVER_INITIALIZE DriverEntry;

_Use_decl_annotations_
extern "C" NTSTATUS DriverEntry(PDRIVER_OBJECT driver, PUNICODE_STRING registryPath)
{
    WDF_DRIVER_CONFIG configuration;
    WDF_DRIVER_CONFIG_INIT(&configuration, fracture::display::DeviceAdd);
    return WdfDriverCreate(driver, registryPath, WDF_NO_OBJECT_ATTRIBUTES, &configuration, WDF_NO_HANDLE);
}
