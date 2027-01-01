# Local OpenTom kernel and boot image reference

These files are retained for research and recovery planning, not automatic installation. The source archive is the tracked tree at commit `cc70c3ea60f9bdf7a4625cab48a9d4c0789677a2` of [LeddaZ/opentom-kernel](https://github.com/LeddaZ/opentom-kernel), exported from `/home/sepisotoni/projects/LeddaZ-OpenTom/kernel`. It includes the upstream kernel licensing notices. `local-changes.patch` records the two uncommitted GPIO source/header changes present in that checkout; the archive does not include them. `kernel.config` is the checkout's local, untracked build configuration. Their relationship to the binary has not been independently reproduced.

`zImage` is the kernel section extracted from the local OpenTom build output. It matched the local `kernel/arch/arm/boot/zImage` and the kernel section of the owner's SD `ttsystem` readback byte-for-byte; this is not a reproducible-build result. It is not by itself an installable TomTom boot image.

The full `ttsystem` includes an initial filesystem in addition to the kernel. The local copy was verified against the owner's device but is deliberately Git-ignored: its complete component provenance and redistribution rights have not been established. It is not included in a fresh clone, is not a full SD-card image, and is not a confirmed stock image. The device-specific flash snapshots and experimental updater candidate are also private and ignored. Do not install any of these files without validating model-specific recovery.

SHA-256:

```text
bf72001e5bf0462b728907b69ce1cb749e174cfb95f7fd83dc7dbc01b4e5e204  linux-cc70c3ea.tar.gz
40940632a676a1487ffffeef050fa6e59103d7b9cd611f3eb5c31d6679b835d4  zImage
894601f7a39b53e00b8aaebe88dd232fb662d52edeeb03496e1792949d17560b  kernel.config
d00db09152f377d5b35c4324e0980bd29fe9d48d84e18f78895973e63646a344  local-changes.patch
```

For local comparison only, the Git-ignored full `ttsystem` has SHA-256 `3f7a560b6b1990e659104e8a53ba5ffabf2b427169b23df7c29b7ef35f5317b4`.

The configuration sets `CONFIG_USB_ETH=m` and leaves `CONFIG_USB_ETH_RNDIS` disabled. The source contains RNDIS support, but enabling it does not establish that the hardware controller, Windows driver binding, network configuration or recovery will work. See `TASKS.md` for the outstanding hardware gates.
