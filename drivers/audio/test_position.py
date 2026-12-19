"""Run the prepared WaveRT driver's actual position accounting without a kernel."""
import argparse
import os
from pathlib import Path
import subprocess
import tempfile

HERE = Path(__file__).resolve().parent

# Stand in for the clock and WDK types. Test timestamps are already in 100 ns units.
PRELUDE = r"""
#include <algorithm>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
using std::min;
using ULONG = uint32_t;
using ULONGLONG = uint64_t;
using LONGLONG = int64_t;
using LARGE_INTEGER = int64_t;
#ifndef _In_
#define _In_
#endif
#define VOID void
#define TRUE true
#define KSCONVERT_PERFORMANCE_TIME(freq, time) (time)
struct CMiniportWaveRTStream {
    ULONGLONG m_ullDmaTimeStamp{}, m_hnsElapsedTimeCarryForward{};
    ULONGLONG m_ullWritePosition{}, m_ullPlayPosition{}, m_ullLinearPosition{}, m_ullPresentationPosition{};
    ULONG m_ulDmaMovementRate{192000}, m_ulDmaBufferSize{3840};
    ULONG m_byteDisplacementCarryForward{}, m_ulCurrentWritePosition{};
    bool m_bEoSReceived{}, m_bLastBufferRendered{};
    void UpdatePosition(LARGE_INTEGER);
};
"""
TESTS = r"""
int main() {
    int failures = 0;
    auto check = [&](const char* label, bool ok) {
        std::printf("%s %s\n", ok ? "PASS" : "FAIL", label);
        if (!ok) ++failures;
    };
    CMiniportWaveRTStream s;
    s.UpdatePosition(9500);
    s.UpdatePosition(10000);
    check("sub-millisecond carry", s.m_ullLinearPosition == 192);
    s.UpdatePosition(200000);
    check("20 ms buffer wrap", s.m_ullWritePosition == 0 && s.m_ullLinearPosition == 3840);
    for (int i=1; i<=10000; ++i) s.UpdatePosition(200000LL + i*100000LL);
    check("100 seconds of 10 ms ticks", s.m_ullLinearPosition == 19203840 &&
          s.m_ullPresentationPosition == 19203840 && s.m_ullWritePosition == 0);
    for (auto delay : {30LL, 600LL, 24000LL}) {
        CMiniportWaveRTStream delayed;
        delayed.UpdatePosition(delay*10000000);
        std::printf("%lld s: ", delay);
        check("delayed callback preserves 48 kHz stereo clock",
              delayed.m_ullLinearPosition == uint64_t(delay)*192000 &&
              delayed.m_ullPlayPosition == 0);
    }
    CMiniportWaveRTStream interrupted;
    interrupted.UpdatePosition(180000);
    interrupted.UpdatePosition(150000);
    check("old timestamp ignored", interrupted.m_ullLinearPosition == 3456 &&
          interrupted.m_ullDmaTimeStamp == 180000);
    interrupted.m_bEoSReceived = true;
    interrupted.m_ulCurrentWritePosition = 192;
    interrupted.UpdatePosition(1000000);
    check("end marker after wrap", interrupted.m_bLastBufferRendered &&
          interrupted.m_ullPlayPosition == 192 && interrupted.m_ullLinearPosition == 4032);
    interrupted.UpdatePosition(1100000);
    check("stays at end marker", interrupted.m_ullLinearPosition == 4032 &&
          interrupted.m_ullPresentationPosition == 21120);
    CMiniportWaveRTStream empty;
    empty.m_ulDmaBufferSize = 0;
    empty.UpdatePosition(100000);
    check("no movement without a buffer", empty.m_ullLinearPosition == 0);
    return failures ? EXIT_FAILURE : EXIT_SUCCESS;
}
"""


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--source", type=Path, default=HERE / "out" / "source")
    args = parser.parse_args()
    source = (args.source / "Source/Main/minwavertstream.cpp").read_text(encoding="utf-8")
    start = source.index("VOID CMiniportWaveRTStream::UpdatePosition")
    end = source.index("\n}", start) + 2
    with tempfile.TemporaryDirectory() as folder:
        cpp = Path(folder) / "position.cpp"
        exe = cpp.with_suffix(".exe")
        cpp.write_text(PRELUDE + source[start:end] + TESTS, encoding="utf-8")
        if os.name == "nt":
            cmd = ["cl.exe", "/nologo", "/std:c++17", "/EHsc", str(cpp), f"/Fe:{exe}"]
        else:
            cmd = [os.environ.get("CXX", "c++"), "-std=c++17", "-O2", str(cpp), "-o", str(exe)]
        subprocess.run(cmd, cwd=folder, check=True)
        raise SystemExit(subprocess.run([str(exe)], cwd=folder).returncode)


if __name__ == "__main__":
    main()
