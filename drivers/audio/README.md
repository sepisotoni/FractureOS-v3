# FractureOS TomTom Audio

This Windows 11 x64 driver candidate adds one playback endpoint named **FractureOS TomTom Audio**. Route an application to it in Windows **Settings → System → Sound → Volume mixer**, then use **Audio → Refresh outputs** and select the endpoint in the development companion. In v0.1.21.5 the controls are under **Integrations → Forwarding**. The INF excludes it from the Windows system-default playback and communications roles. The app-specific output choice and the companion's selected endpoint are independent. [Windows default-endpoint policy](https://learn.microsoft.com/en-us/windows-hardware/drivers/audio/pkey-audiodevice-neversetasdefaultendpoint)

The endpoint is a software destination for the Windows shared audio engine's mix. It has one WaveRT render stream and supports stereo 48 kHz, 16-bit PCM on its device pin. The driver advances the render clock and consumes the audio without playing it on the PC's speakers. The existing companion uses WASAPI software loopback to capture the actual mix. The driver exposes no KS hardware loopback pin, microphone, tone generator, file recording, or custom control interface. [WASAPI loopback behavior](https://learn.microsoft.com/en-us/windows/win32/coreaudio/loopback-recording) · [Microsoft Simple Audio Sample](https://github.com/microsoft/Windows-driver-samples/tree/bc620750290b6bd463a8168ade5e54255ab9cac7/audio/simpleaudiosample)

## Build for Windows x64

Use a Windows 11 x64 Developer Command Prompt from Visual Studio 2022 with Desktop development with C++, Spectre-mitigated x64 libraries, WDK integration, and matching 26100 SDK and WDK. Python 3.10 or later and Git are required to stage the source. The sample license is included in [LICENSE-MS-PL.txt](LICENSE-MS-PL.txt). [Microsoft WDK requirements](https://learn.microsoft.com/en-us/windows-hardware/drivers/download-the-wdk)

From the repository root, run the following in the Developer Command Prompt. The checkout and staged sources go under `out`. An existing Microsoft sample checkout can be passed directly to `prepare-source.py` if it contains the pinned commit. The preparation script exports the Git commit even if the sample working tree has local edits.

```bat
cd drivers\audio
git init out\wdk-samples
git -C out\wdk-samples fetch --depth 1 https://github.com/microsoft/Windows-driver-samples.git bc620750290b6bd463a8168ade5e54255ab9cac7
py -3 prepare-source.py out\wdk-samples
py -3 test_position.py
"%VSINSTALLDIR%MSBuild\Current\Bin\amd64\MSBuild.exe" FractureAudio.vcxproj /m /restore /p:Configuration=Release /p:Platform=x64 /p:SignMode=Off /p:EnableInf2cat=true
```

The [position test](test_position.py) compiles the prepared driver's actual UpdatePosition method with a simulated clock and stream fields. It checks sub-millisecond accumulation, ring wrapping, long gaps, stale timestamps, end markers and a missing buffer. It does not load a driver. If the preparation script detects an older patch, pass a fresh directory with `--output` and use that directory for both `test_position.py --source` and MSBuild's `/p:SampleSource=` property.

Check the WDK log for INF verification and catalog generation. The staged INF, `.sys`, and catalog belong to the same package under `out\x64`. A lab installation requires a package accepted by the test machine's existing driver trust policy. Public distribution requires a signed production package and Windows acceptance results. This component is separate from the companion installer. [Microsoft driver signing options](https://learn.microsoft.com/en-us/windows-hardware/drivers/dashboard/driver-signing-offerings)

## Windows acceptance

On an authorized Windows test system, create one device using WDK DevGen and install the trusted package from an elevated prompt. Save the DevGen instance ID and `oemNN.inf` name for removal. [Microsoft DevGen](https://learn.microsoft.com/en-us/windows-hardware/drivers/devtest/devgen-command-syntax) · [Microsoft PnPUtil](https://learn.microsoft.com/en-us/windows-hardware/drivers/devtest/pnputil-command-syntax)

```bat
DevGen.exe /add /bus ROOT /hardwareid Root\FractureOSAudio
pnputil /add-driver "<trusted-package-dir>\FractureAudio.inf" /install
pnputil /enum-devices /instanceid "<DevGen-instance-id>" /drivers /interfaces
```

Build the probe from the Developer Command Prompt in `drivers\audio`. Run it as a regular desktop user with the FractureOS endpoint active and unmuted. Leave other applications routed to their normal outputs during this check. The probe writes a known 750 Hz tone to the endpoint and checks that at least one second of returned WASAPI loopback samples contain that tone. Samples stay in memory. The probe never changes the default output or persistent routing.

```bat
if not exist out mkdir out
cl /nologo /std:c++17 /EHsc /W4 /Fo:out\probe.obj /Fe:out\FractureAudioProbe.exe probe.cpp ole32.lib uuid.lib
out\FractureAudioProbe.exe
```

1. Compare playback, capture and default endpoints before and after installation. Confirm one active FractureOS playback endpoint appears and the existing default playback, communications, and capture endpoints retain their selections.
2. Run the probe repeatedly. Then select the FractureOS endpoint in the companion and route one running app to it in Volume mixer. Confirm that the selected app reaches the TomTom while a second app on the normal device remains audible on the PC.
3. Stop and resume playback, switch the routed app's output back, restart the app and companion, and exercise sleep and wake. Check for audible discontinuities, mixed-in unrelated output, or endpoint loss. Confirm that volume and mute behave as intended and that removal during forwarding is reported by the companion.
4. Stop the probe and forwarding. Remove the device with `pnputil /remove-device "<DevGen-instance-id>"` and remove its package with `pnputil /delete-driver oemNN.inf`. Confirm the endpoint disappears and the normal audio device still works.

## Evidence

- The pinned Microsoft source was exported, patched, and built into x64 COFF objects on Linux with Clang 18, official WDK and SDK 26100.6584 headers, and MSVC 14.44 headers. The local Clang build used a temporary WDF header overlay to give an enum definition the same explicit underlying type as its declaration. The Windows project uses the official WDK headers directly.
- LLD linked a Windows x64 kernel `.sys` with Microsoft KMDF 1.33 and PortCls libraries. Its import table showed PortCls, WDF, and the kernel, with no file recording imports. The x64 WASAPI probe also compiled and linked.
- On 2026-12-12, Windows 11 Pro x64 with Visual Studio 2022 and WDK 10.0.26100.6584 built the driver and probe using native Microsoft tools. INF verification and catalog generation passed. A subsequent lab-only copy was test-signed. The catalog signature was valid, but SignTool's kernel policy check rejected the untrusted test root. The PC retained its original Secure Boot and trust settings. The probe returned 0x80070490 with no active FractureOS audio endpoint. Installation, preservation of default outputs, WASAPI loopback and physical playback remain unverified. Use an isolated Windows x64 test VM configured for driver development for the next run. [Microsoft guidance on test signing](https://learn.microsoft.com/en-us/windows-hardware/drivers/install/the-testsigning-boot-configuration-option)
- Ten position tests passed under GCC and MSVC after widening the clock calculations. Eight Windows companion audio tests passed, including a synthetic stereo-to-mono check and handling of partially consumed input blocks. See [audio validation](../../docs/RELEASE-VALIDATION.md#audio-driver-checks).
