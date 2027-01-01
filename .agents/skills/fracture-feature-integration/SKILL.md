---
name: fracture-feature-integration
description: Implement or troubleshoot FractureOS features spanning the TomTom, Linux hub, Windows companion, web dashboard, or home preview.
---

# FractureOS feature integration

Start with `docs/CODEBASE-ARCHITECTURE.md`, then inspect the current implementation and relevant sections of `TASKS.md` and `docs/RELEASE-VALIDATION.md`. Historical notes and designs do not establish present behavior. Trace a change from its producer through transport and persistence to every affected device, web and Windows control before declaring it complete.

- Device commands or status fields affect the C parser, host validation and consumers; preserve compatibility with existing deployed versions when changing the protocol.
- Home rendering, layout, face settings and assets also affect the shared C preview and its Windows renderer DLL. Check preview behavior against the device for the changed state.
- Settings and updates must preserve existing preferences, including clock format, hour-only behavior, menu timeout, enabled integrations and pairing. Consider upgrades from the previous release.
- Optional workers should follow actual demand and release resources when disabled or hidden. Measure resource use before claiming an improvement.
- Native Windows and web views may expose different controls; provide a working direct link when an advanced action belongs in the web dashboard. Validate Windows-specific UI and integrations on Windows before claiming runtime acceptance.
- For notifications, separate Windows capture, transport, device display and asynchronous artwork when diagnosing latency; preserve mute, exclusions and user privacy.

For TomTom appearance changes, follow the full device-menu screenshot and inspection rule in `AGENTS.md`.

Use `docs/E2E-CHECKLIST.md` where applicable. Report actual checks and platform limitations. For versioning, packaging or publishing, follow `docs/RELEASE-PROTOCOL.md` and the `release-prep` skill.
