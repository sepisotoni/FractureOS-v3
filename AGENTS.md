# Repository guide

Use the existing project documentation before making changes:

- `README.md` is the user-facing install and feature guide.
- `docs/CODEBASE-ARCHITECTURE.md` is the high-level implementation map.
- `docs/IMPLEMENTATION.md` records implementation state and historical release notes.
- `docs/RELEASE-VALIDATION.md` records evidence and validation limits.
- `TASKS.md` tracks roadmap work and open acceptance gates.

Keep historical release evidence distinct from the current development state. The published v0.1.11 Windows installer used Inno Setup; Windows continues to use Inno Setup and the in-app updater.

For documentation follow-ups, edit the most relevant existing guide and preserve unrelated working-tree changes. Do not treat design documents as evidence of implemented behavior.

Use the original `tomtomos-v3` checkout for ordinary work and use branches to retain release history. If an additional worktree is needed, place it under `.worktree/` in the original checkout and manage it with `git worktree`.

Repository skills are in `skills/` and mirrored in `.claude/skills/`. Read `fracture-device-ops` for live device or hub operations, and `fracture-feature-integration` for changes spanning the device and companion apps. Keep mirrored skill files in sync.

## Releases and versions (mandatory for every agent)
Before bumping a version, tagging, packaging or publishing, follow `docs/RELEASE-PROTOCOL.md` (also available as the `release-prep` skill in `.claude/skills/` and `skills/`). Use `python3 tools/release.py bump|check` for versions. Never commit credentials. Report test results honestly, including what could not be tested.

## Visual review for TomTom changes

For any change that directly affects how FractureOS looks on the TomTom, walk through the full device menu tree on hardware, in a VM, or in a harness running the device renderer. Capture screenshots of the menus and changed states, then open and inspect them. Check labels, selection, scrolling, back navigation, and consistency with the rest of the device. Check whether related screens need the same change. Record the captures inspected and any screen or behavior the test setup could not exercise.
