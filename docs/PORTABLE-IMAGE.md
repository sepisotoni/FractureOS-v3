# Portable TomTom image development

For **mounted ONE v6 storage** rather than a raw FAT image, the [developer beta wizard](DEVELOPER-BETA.md#one-v6-storage-setup) distinguishes stock storage from a recognized FractureOS installation. Use an offline spare copy. A stock conversion needs your own compatible OpenTom build. It replaces the boot image on the copy and preserves a verified backup. Physical boot and power-loss recovery are unverified.

The Linux tool [make-portable-image.py](../tools/make-portable-image.py) creates a new raw FAT image from a user-supplied image of a working OpenTom card. It copies the source, preserves the owner's `ttsystem` and settings, installs the FractureOS application and assets, and saves the existing OpenTom startup for fallback. When the source already has an identifiable FractureOS slot with an executable, that slot is recorded as the previous slot. Its health is not verified by the image builder. If no suitable current slot is found, the builder removes any stale previous-slot pointer from the new image, allowing the boot supervisor to fall back to the saved OpenTom startup instead.

The source `ttsystem`, OpenTom application and the completed image can contain third-party and device-specific material. Keep them private. The tool does not download or redistribute them. The input is required to be a regular file and the output must not already exist. No block device is written. The builder requires Python 3.11 or newer, mtools, `fsck.fat` and a built FractureOS device package. It checks both source and output with a read-only FAT filesystem check and rejects failures.

In a source checkout, first run `sh tools/build-device.sh` using the project SDK. The Linux release archive already includes the built device package. From either package root, run:

```sh
python3 tools/make-portable-image.py /absolute/path/to/owner-card.img /absolute/path/to/private-fracture.img
```

For a development build, `--slot v<package-version>-portable-test` identifies the test slot separately from the released version. The package-version part must match the build's version.

The source must contain `ttsystem` in the examined two-section TTBL layout and `opentom/start.sh`. The tool checks the TTBL structure and section addresses. It rejects a source containing `system`, which is a bootloader update on the investigated ONE v6; its behavior across bootloader versions has not been established. The tool does not establish model compatibility, validate the kernel's signatures, or establish that the image boots. It does not modify bootloader flash. For the ONE v6 inspected here, the live card was a single FAT filesystem mounted from `/dev/mmcblk0`, with 501,760 KiB reported by the device. Other layouts and models require separate validation.

On a disposable 128 MiB FAT32 filesystem image, a private local `ttsystem` and OpenTom distribution were copied, then a new image was built and checked with `fsck.fat -vn`. The output contained 260 files and the filesystem check passed. Additional FAT16 fixtures check settings, startup preservation, missing/corrupt inputs and output non-overwrite. These fixtures are not a physical boot test. The original device card was not written.

On 2026-12-13, a raw copy of the ONE v6 internal storage was taken while the application and supervisor were paused, but the filesystem remained mounted read-write. The transfer and 16 sampled rereads passed, and the saved startup, settings, slot markers, boot script, `ttsystem`, `system`, and log matched independent file readbacks. However, a read-only `fsck.fat` reported numerous duplicate directory entries and other inconsistencies. The private copy is retained for investigation, not considered a verified recovery image. No filesystem repair was applied to the copy or device.

To complete acceptance, independently preserve the original card and verify the device can recover with it, then test the generated image on a separate suitable card. Verify boot, installed version, settings and each bundled app. A card copy does not recover damaged flash bootloader contents.
