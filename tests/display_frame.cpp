// Produce one driver frame containing a 2x2 red square at desktop coordinate (32,32).
#include "../drivers/display/frame.h"
#include <cstdio>

int main() {
    using namespace fracture;
    static uint8_t desktop[desktopHeight][desktopWidth][4]{};
    static Frame frame{frameVersion, panelWidth, panelHeight, panelStride, 1, {}};
    for (int y = 32; y < 34; ++y)
        for (int x = 32; x < 34; ++x)
            desktop[y][x][2] = 255;
    if (!ScaleDesktop(&desktop[0][0][0], sizeof desktop[0], frame)) return 1;
    return std::fwrite(&frame, sizeof frame, 1, stdout) == 1 ? 0 : 1;
}
