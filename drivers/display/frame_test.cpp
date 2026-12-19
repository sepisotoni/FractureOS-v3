#include "monitor.h"
#include <assert.h>
#include <string.h>

int main()
{
    constexpr size_t pitch = fracture::desktopWidth * 4 + 32;
    static uint8_t source[fracture::desktopHeight * pitch]{};
    static fracture::Frame frame{};
    assert(!fracture::ScaleDesktop(nullptr, pitch, frame));
    assert(!fracture::ScaleDesktop(source, fracture::desktopWidth * 4 - 1, frame));

    const uint8_t topLeft[] = {0, 0, 200, 1, 10, 100, 204, 2};
    const uint8_t lowerLeft[] = {20, 200, 208, 3, 32, 204, 212, 4};
    memcpy(source, topLeft, sizeof(topLeft));
    memcpy(source + pitch, lowerLeft, sizeof(lowerLeft));
    auto* lowerRight = source + (fracture::desktopHeight - 1) * pitch + (fracture::desktopWidth - 1) * 4;
    lowerRight[0] = 255;
    lowerRight[2] = 128;
    assert(fracture::ScaleDesktop(source, pitch, frame));
    const uint8_t expectedFirst[] = {16, 126, 206, 255};
    const uint8_t expectedLast[] = {64, 0, 32, 255};
    assert(memcmp(frame.pixels, expectedFirst, sizeof(expectedFirst)) == 0);
    assert(memcmp(frame.pixels + sizeof(frame.pixels) - sizeof(expectedLast), expectedLast, sizeof(expectedLast)) == 0);
    assert(frame.pixels[4] == 0 && frame.pixels[7] == 255);

    const auto& edid = fracture::monitorEdid.bytes;
    unsigned sum = 0;
    for (uint8_t byte : edid) {
        sum += byte;
    }
    assert(sum % 256 == 0);
    assert(edid[126] == 0);
    assert((unsigned(edid[54]) + unsigned(edid[55]) * 256) * 10000 == fracture::pixelRate);
    assert((unsigned(edid[56]) | (unsigned(edid[58]) & 0xf0) << 4) == fracture::desktopWidth);
    assert((unsigned(edid[59]) | (unsigned(edid[61]) & 0xf0) << 4) == fracture::desktopHeight);
    assert(edid[75] == 0xfc);
    assert(memcmp(edid + 77, "TomTom ONE v6", 13) == 0);
}
