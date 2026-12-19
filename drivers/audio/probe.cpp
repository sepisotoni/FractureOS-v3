#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <audioclient.h>
#include <mmdeviceapi.h>
#include <mmreg.h>
#include <propsys.h>
#include <wrl/client.h>
#include <cmath>
#include <cstdint>
#include <cstdio>
#include <cwchar>
#include <memory>

namespace {

using Microsoft::WRL::ComPtr;

constexpr PROPERTYKEY friendlyName = {{0xa45c254e, 0xdf1c, 0x4efd, {0x80, 0x20, 0x67, 0xd1, 0x46, 0xa8, 0x50, 0xe0}}, 14};
constexpr GUID pcm = {1, 0, 0x0010, {0x80, 0, 0, 0xaa, 0, 0x38, 0x9b, 0x71}};
constexpr GUID ieeeFloat = {3, 0, 0x0010, {0x80, 0, 0, 0xaa, 0, 0x38, 0x9b, 0x71}};
constexpr double toneHz = 750.0;
constexpr double tau = 6.2831853071795864769;

HRESULT FindOutput(ComPtr<IMMDevice>& output)
{
    ComPtr<IMMDeviceEnumerator> enumerator;
    HRESULT result = CoCreateInstance(__uuidof(MMDeviceEnumerator), nullptr, CLSCTX_INPROC_SERVER, IID_PPV_ARGS(&enumerator));
    if (FAILED(result)) return result;
    ComPtr<IMMDeviceCollection> devices;
    result = enumerator->EnumAudioEndpoints(eRender, DEVICE_STATE_ACTIVE, &devices);
    if (FAILED(result)) return result;
    UINT count = 0;
    result = devices->GetCount(&count);
    if (FAILED(result)) return result;
    for (UINT i = 0; i < count; ++i) {
        ComPtr<IMMDevice> candidate;
        ComPtr<IPropertyStore> properties;
        if (FAILED(devices->Item(i, &candidate)) || FAILED(candidate->OpenPropertyStore(STGM_READ, &properties))) continue;
        PROPVARIANT name{};
        const bool matched = SUCCEEDED(properties->GetValue(friendlyName, &name)) && name.vt == VT_LPWSTR &&
            name.pwszVal && wcsstr(name.pwszVal, L"FractureOS TomTom Audio");
        if (matched) printf("Testing %ls\n", name.pwszVal);
        PropVariantClear(&name);
        if (matched) {
            output = candidate;
            return S_OK;
        }
    }
    return HRESULT_FROM_WIN32(ERROR_NOT_FOUND);
}

HRESULT Activate(IMMDevice* device, ComPtr<IAudioClient>& client)
{
    return device->Activate(__uuidof(IAudioClient), CLSCTX_ALL, nullptr, reinterpret_cast<void**>(client.GetAddressOf()));
}

struct ToneMeasurement {
    uint64_t count{};
    double sine{};
    double cosine{};
    double energy{};

    void Add(double sample, double radiansPerFrame)
    {
        const double phase = radiansPerFrame * static_cast<double>(count++);
        sine += sample * std::sin(phase);
        cosine += sample * std::cos(phase);
        energy += sample * sample;
    }
};

HRESULT VerifyLoopback(IMMDevice* device)
{
    ComPtr<IAudioClient> playback;
    ComPtr<IAudioClient> loopback;
    HRESULT result = Activate(device, playback);
    if (FAILED(result)) return result;
    result = Activate(device, loopback);
    if (FAILED(result)) return result;
    WAVEFORMATEX* rawFormat = nullptr;
    result = playback->GetMixFormat(&rawFormat);
    if (FAILED(result)) return result;
    const std::unique_ptr<WAVEFORMATEX, decltype(&CoTaskMemFree)> format(rawFormat, CoTaskMemFree);
    bool floating = format->wFormatTag == WAVE_FORMAT_IEEE_FLOAT;
    bool integer = format->wFormatTag == WAVE_FORMAT_PCM;
    if (format->wFormatTag == WAVE_FORMAT_EXTENSIBLE && format->cbSize >= sizeof(WAVEFORMATEXTENSIBLE) - sizeof(WAVEFORMATEX)) {
        const auto* extended = reinterpret_cast<const WAVEFORMATEXTENSIBLE*>(format.get());
        floating = !!IsEqualGUID(extended->SubFormat, ieeeFloat);
        integer = !!IsEqualGUID(extended->SubFormat, pcm);
    }
    if (!format->nChannels || format->nSamplesPerSec < 8000 ||
        format->nBlockAlign != format->nChannels * format->wBitsPerSample / 8 ||
        !((floating && format->wBitsPerSample == 32) || (integer && format->wBitsPerSample == 16))) {
        return AUDCLNT_E_UNSUPPORTED_FORMAT;
    }

    result = playback->Initialize(AUDCLNT_SHAREMODE_SHARED, 0, 1000000, 0, format.get(), nullptr);
    if (FAILED(result)) return result;
    result = loopback->Initialize(AUDCLNT_SHAREMODE_SHARED, AUDCLNT_STREAMFLAGS_LOOPBACK, 1000000, 0, format.get(), nullptr);
    if (FAILED(result)) return result;
    ComPtr<IAudioRenderClient> render;
    ComPtr<IAudioCaptureClient> capture;
    result = playback->GetService(IID_PPV_ARGS(&render));
    if (FAILED(result)) return result;
    result = loopback->GetService(IID_PPV_ARGS(&capture));
    if (FAILED(result)) return result;
    UINT32 capacity = 0;
    result = playback->GetBufferSize(&capacity);
    if (FAILED(result)) return result;

    const auto radiansPerFrame = tau * toneHz / format->nSamplesPerSec;
    uint64_t written = 0;
    auto enqueue = [&](UINT32 frames) -> HRESULT {
        BYTE* data = nullptr;
        HRESULT status = render->GetBuffer(frames, &data);
        if (FAILED(status)) return status;
        for (UINT32 i = 0; i < frames; ++i) {
            const double value = 0.25 * std::sin(radiansPerFrame * static_cast<double>(written++));
            for (WORD channel = 0; channel < format->nChannels; ++channel) {
                const auto offset = static_cast<size_t>(i) * format->nChannels + channel;
                if (floating) reinterpret_cast<float*>(data)[offset] = static_cast<float>(value);
                else reinterpret_cast<int16_t*>(data)[offset] = static_cast<int16_t>(32767.0 * value);
            }
        }
        return render->ReleaseBuffer(frames, 0);
    };
    result = enqueue(capacity);
    if (FAILED(result)) return result;
    result = loopback->Start();
    if (FAILED(result)) return result;
    result = playback->Start();
    if (FAILED(result)) return result;

    ToneMeasurement tone;
    const ULONGLONG deadline = GetTickCount64() + 2500;
    const ULONGLONG settle = GetTickCount64() + 300;
    while (GetTickCount64() < deadline) {
        UINT32 padding = 0;
        result = playback->GetCurrentPadding(&padding);
        if (FAILED(result)) return result;
        if (padding < capacity) {
            result = enqueue(capacity - padding);
            if (FAILED(result)) return result;
        }
        for (;;) {
            UINT32 frames = 0;
            result = capture->GetNextPacketSize(&frames);
            if (FAILED(result)) return result;
            if (!frames) break;
            BYTE* data = nullptr;
            DWORD flags = 0;
            result = capture->GetBuffer(&data, &frames, &flags, nullptr, nullptr);
            if (FAILED(result)) return result;
            if (GetTickCount64() >= settle) {
                for (UINT32 i = 0; i < frames; ++i) {
                    double sample = 0.;
                    if (!(flags & AUDCLNT_BUFFERFLAGS_SILENT)) {
                        const size_t offset = static_cast<size_t>(i) * format->nChannels;
                        sample = floating ? reinterpret_cast<const float*>(data)[offset] :
                            reinterpret_cast<const int16_t*>(data)[offset] / 32768.0;
                    }
                    tone.Add(sample, radiansPerFrame);
                }
            }
            result = capture->ReleaseBuffer(frames);
            if (FAILED(result)) return result;
        }
        Sleep(5);
    }
    playback->Stop();
    loopback->Stop();
    if (tone.count < format->nSamplesPerSec || tone.energy <= 0.) return E_FAIL;
    const double fraction = 2. * (tone.cosine * tone.cosine + tone.sine * tone.sine) / (tone.energy * tone.count);
    printf("Captured %llu frames at %lu Hz. 750 Hz power fraction %.3f.\n",
        static_cast<unsigned long long>(tone.count), format->nSamplesPerSec, fraction);
    return fraction > 0.75 ? S_OK : E_FAIL;
}

HRESULT Run()
{
    ComPtr<IMMDevice> output;
    const HRESULT found = FindOutput(output);
    if (FAILED(found)) {
        fputs("No active FractureOS TomTom Audio playback endpoint was found.\n", stderr);
        return found;
    }
    return VerifyLoopback(output.Get());
}

} // namespace

int main()
{
    HRESULT status = CoInitializeEx(nullptr, COINIT_MULTITHREADED);
    if (SUCCEEDED(status)) {
        status = Run();
        CoUninitialize();
    }
    if (FAILED(status)) {
        fprintf(stderr, "The TomTom WASAPI render-to-loopback check failed (0x%08lx).\n", static_cast<unsigned long>(status));
        return 1;
    }
    puts("The virtual endpoint returned the audio sent by the probe.");
    return 0;
}
