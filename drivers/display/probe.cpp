#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <setupapi.h>
#include <stdio.h>
#include <string.h>
#include <vector>
#include "frame.h"

namespace {

constexpr GUID displayInterface = {0xe6455143, 0x9857, 0x451f, {0x85, 0x9a, 0xa7, 0xf7, 0x2d, 0xa3, 0x45, 0x45}};

HANDLE OpenDisplay()
{
    HDEVINFO devices = SetupDiGetClassDevsW(&displayInterface, nullptr, nullptr, DIGCF_PRESENT | DIGCF_DEVICEINTERFACE);
    if (devices == INVALID_HANDLE_VALUE) {
        return INVALID_HANDLE_VALUE;
    }
    HANDLE file = INVALID_HANDLE_VALUE;
    SP_DEVICE_INTERFACE_DATA entry{};
    entry.cbSize = sizeof(entry);
    if (SetupDiEnumDeviceInterfaces(devices, nullptr, &displayInterface, 0, &entry)) {
        DWORD needed = 0;
        SetupDiGetDeviceInterfaceDetailW(devices, &entry, nullptr, 0, &needed, nullptr);
        if (needed >= sizeof(SP_DEVICE_INTERFACE_DETAIL_DATA_W)) {
            std::vector<uint8_t> buffer(needed);
            auto* detail = reinterpret_cast<SP_DEVICE_INTERFACE_DETAIL_DATA_W*>(buffer.data());
            detail->cbSize = sizeof(*detail);
            if (SetupDiGetDeviceInterfaceDetailW(devices, &entry, detail, needed, nullptr, nullptr)) {
                file = CreateFileW(detail->DevicePath, GENERIC_READ | GENERIC_WRITE, FILE_SHARE_READ | FILE_SHARE_WRITE,
                                   nullptr, OPEN_EXISTING, FILE_ATTRIBUTE_NORMAL | SECURITY_SQOS_PRESENT |
                                   SECURITY_IDENTIFICATION, nullptr);
            }
        }
    }
    const DWORD lastError = GetLastError();
    SetupDiDestroyDeviceInfoList(devices);
    SetLastError(lastError);
    return file;
}

bool Control(HANDLE display, DWORD code)
{
    DWORD written = 0;
    return DeviceIoControl(display, code, nullptr, 0, nullptr, 0, &written, nullptr) != FALSE;
}

bool ReadFrames(HANDLE display)
{
    static fracture::Frame frame;
    uint64_t sequence = 0;
    uint32_t lastFingerprint = 0;
    unsigned changes = 0;
    for (unsigned i = 0; i < 300; ++i) {
        DWORD written = 0;
        if (!DeviceIoControl(display, fracture::readDisplay, nullptr, 0, &frame, sizeof(frame), &written, nullptr)) {
            const DWORD error = GetLastError();
            if (error != ERROR_NOT_READY && error != ERROR_NO_DATA) {
                fprintf(stderr, "Reading the frame failed (Win32 %lu).\n", error);
                return false;
            }
        } else {
            if (written != sizeof(frame) || frame.version != fracture::frameVersion ||
                frame.width != fracture::panelWidth || frame.height != fracture::panelHeight ||
                frame.stride != fracture::panelStride || frame.sequence == 0 || frame.sequence < sequence) {
                fputs("The returned frame violates ABI version 1.\n", stderr);
                return false;
            }
            if (frame.sequence != sequence) {
                uint32_t fingerprint = 2166136261u;
                for (uint8_t byte : frame.pixels) {
                    fingerprint = (fingerprint ^ byte) * 16777619u;
                }
                if (!sequence || fingerprint != lastFingerprint) {
                    ++changes;
                    printf("Frame %llu changed the 320 x 240 image.\n", static_cast<unsigned long long>(frame.sequence));
                }
                sequence = frame.sequence;
                lastFingerprint = fingerprint;
                if (changes >= 2) {
                    return true;
                }
            }
        }
        Sleep(100);
    }
    fputs("Expected two distinct images in 30 seconds. Check the display topology and move a window onto TomTom.\n", stderr);
    return false;
}

} // namespace

int main(int argc, char** argv)
{
    if (argc > 2 || (argc == 2 && strcmp(argv[1], "--close-only") != 0)) {
        fputs("Usage: FractureDisplayProbe.exe [--close-only]\n", stderr);
        return 2;
    }
    const bool closeOnly = argc == 2;
    HANDLE display = OpenDisplay();
    if (display == INVALID_HANDLE_VALUE) {
        fprintf(stderr, "Cannot open the FractureOS display interface (Win32 %lu).\n", GetLastError());
        return 1;
    }
    bool enabled = false;
    DWORD error = ERROR_NOT_READY;
    for (int i = 0; i < 20 && error == ERROR_NOT_READY; ++i) {
        if (Control(display, fracture::enableDisplay)) {
            enabled = true;
            break;
        }
        error = GetLastError();
        Sleep(100);
    }
    if (!enabled) {
        fprintf(stderr, "Cannot enable the FractureOS display (Win32 %lu).\n", error);
        CloseHandle(display);
        return 1;
    }

    HANDLE second = OpenDisplay();
    bool rejectedSecondOwner = false;
    if (second != INVALID_HANDLE_VALUE) {
        rejectedSecondOwner = !Control(second, fracture::enableDisplay) && GetLastError() == ERROR_SHARING_VIOLATION;
        CloseHandle(second);
    }
    if (!rejectedSecondOwner) {
        fputs("A second file handle did not receive ERROR_SHARING_VIOLATION.\n", stderr);
        CloseHandle(display);
        return 1;
    }
    puts("In Windows Display settings, extend to TomTom ONE v6 and move a window on that display.");
    const bool receivedFrames = ReadFrames(display);
    const bool disabled = closeOnly || Control(display, fracture::disableDisplay);
    if (!disabled) {
        fprintf(stderr, "Explicitly disabling the display failed (Win32 %lu).\n", GetLastError());
    }
    CloseHandle(display);
    puts("Check that Windows removed the TomTom ONE v6 monitor.");
    return receivedFrames && disabled ? 0 : 1;
}
