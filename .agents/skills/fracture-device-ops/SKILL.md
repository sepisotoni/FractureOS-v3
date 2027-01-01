---
name: fracture-device-ops
description: Inspect, troubleshoot, deploy to, or recover the FractureOS TomTom and its Linux hub. Use for live device and hub operations.
---

# FractureOS device and hub operations

Read `docs/DEVICE-VALIDATION.md`, the relevant recent evidence in `docs/RELEASE-VALIDATION.md`, and the deployment tools before changing a live system. Historical addresses, settings, versions and results can be stale: inspect the actual target, active slot, running hub, service overrides and current settings first. Never print or commit credentials.

The owner's usual setup is a TomTom connected by USB to the Linux hub: device Telnet is `192.168.101.115` (root); the hub has historically used `192.168.101.105`. Verify routing and identity before acting; addresses can change. The device runs an old ARM/Linux environment with limited applets. Host Python and cross-compilers run on the host, not the TomTom.

For an authorized deployment, use the existing `fracture device` command or `tools/deploy-device.py` after inspecting their options and build inputs. Confirm which host binary and device slot will be installed: updating the Windows app, Linux hub and device are separate actions. Preserve user settings, pairing, shared assets and the existing recovery path. Keep the OpenTom startup chain and foreground boot supervisor intact; do not modify the bootloader or firmware as part of an app deployment. Capture backup and rollback information before activation. Avoid changing settings simply to match old evidence.

After an authorized change, check the active version/slot, running service, device status and the behavior affected. Record what was actually checked and what requires the owner's Windows session or physical interaction. A synthetic hub-to-device notification does not prove Windows toast capture or end-to-end latency. Runtime systemd overrides can disappear on reboot: inspect them and distinguish experimental builds from installed releases.
