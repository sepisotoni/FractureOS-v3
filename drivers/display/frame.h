#pragma once

#include <stddef.h>
#include <stdint.h>

namespace fracture {

constexpr uint32_t desktopWidth = 640;
constexpr uint32_t desktopHeight = 480;
constexpr uint32_t panelWidth = desktopWidth / 2;
constexpr uint32_t panelHeight = desktopHeight / 2;
constexpr uint32_t panelStride = panelWidth * 4;
constexpr uint32_t frameVersion = 1;

// Win32 device interface {E6455143-9857-451F-859A-A7F72DA34545}.
// Buffered FILE_DEVICE_UNKNOWN requests, function numbers 0x800 through 0x802.
constexpr uint32_t enableDisplay = 0x222000;
constexpr uint32_t readDisplay = 0x222004;
constexpr uint32_t disableDisplay = 0x222008;

struct Frame {
    uint32_t version;
    uint32_t width;
    uint32_t height;
    uint32_t stride;
    uint64_t sequence;
    uint8_t pixels[panelHeight * panelStride];
};

static_assert(offsetof(Frame, sequence) == 16);
static_assert(offsetof(Frame, pixels) == 24);
static_assert(sizeof(Frame) == 307224);

// The source is top-down 640×480 BGRA, possibly with row padding from D3D.
inline bool ScaleDesktop(const uint8_t* source, size_t pitch, Frame& result)
{
    if (!source || pitch < desktopWidth * 4) {
        return false;
    }
    for (uint32_t y = 0; y < panelHeight; ++y) {
        const auto* top = source + (2 * y) * pitch;
        const auto* bottom = top + pitch;
        auto* destination = result.pixels + y * panelStride;
        for (uint32_t x = 0; x < panelWidth; ++x) {
            const auto* a = top + x * 8;
            const auto* b = bottom + x * 8;
            for (uint32_t channel = 0; channel < 3; ++channel) {
                destination[channel] = static_cast<uint8_t>(
                    (a[channel] + a[channel + 4] + b[channel] + b[channel + 4] + 2) / 4);
            }
            destination[3] = 255;
            destination += 4;
        }
    }
    return true;
}

} // namespace fracture
