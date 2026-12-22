# Add-ons and App settings

**Design draft.** Add-ons is the Windows companion’s place to browse and manage optional tools, appearances and integrations. The TomTom’s **Apps** menu shows the apps that can run on the device. The companion’s **App settings** lists every installed add-on and the built-in apps, including integrations that live entirely on a PC or hub.

## First experience

1. **Browse Add-ons** shows the publisher, purpose, supported platforms and any permissions before you install. Show clear reasons for incompatible items.
2. **My add-ons** lists the version, enabled state and where each add-on runs. Open, change settings, disable, or uninstall from this list. Built-in apps can expose settings and their existing enable controls.
3. **App settings** offers one list of installed and built-in apps. Group settings under TomTom, This PC, or Hub according to ownership. A device app can offer its own shortcut to everyday settings. Both entry points edit the same saved values.
4. **Developer mode** reveals declared technical settings. A simpler view keeps those values intact.

Use **Add-ons** as the umbrella name. Labels such as **Tool**, **Theme** and **Integration** tell people what each add-on does.

## What an add-on declares

The [draft manifest schema](../addons/manifest.schema.json) describes an add-on’s identity, version, platforms, capabilities and optional settings. See the sample [Focus Timer](../addons/examples/focus-timer.json), [Calendar Glance](../addons/examples/calendar-glance.json), and [Dusk Palette](../addons/examples/dusk-palette.json). The examples describe the proposed contract. Their implementations and assets are separate work.

| Declaration | Location or behavior |
|---|---|
| Device-owned, everyday setting with `location: app` | Available inside the device app and through the companion’s App settings |
| Device-owned setting with `location: app-settings` | Companion App settings edits the value on the connected TomTom |
| Windows-owned setting | App settings on the PC writes the Windows companion configuration |
| Hub-owned setting | Companion App settings submits a typed update to the paired hub. The hub retains the value. |
| `visibility: developer` | Available in the advanced section of App settings while Developer mode is enabled |
| Missing `settings` | Show the add-on’s status and lifecycle actions without an empty settings screen |

The validator also needs semantic checks beyond JSON Schema. Setting keys are unique within an add-on. Every owner is a declared target, integer bounds include the default, and choice defaults are in the declared list. Only registered capabilities can activate. Reject settings a target cannot render. A future schema can add separately consented actions or secret references stored on the host.

## Installation and removal

Keep a versioned inventory per owner, anchored to the same add-on ID. Verify and stage a package before changing the active record. Asset-only imports in the first implementation can reuse the existing face and theme parsers. Apply limits to package size and asset dimensions, and allow only declared files. Catalog packages should have verifiable provenance. First-party integrations use built-in registrations or trusted release packages through the existing worker model.

Disable releases subscriptions and stops the optional worker. Keep the installed version and preferences so enabling again feels predictable. Uninstall removes the registration and its files after checking dependencies. Offer to keep or erase preferences. A disabled or removed appearance that was active falls back to an available face or theme. A failed update leaves the preceding version usable.

The device keeps a small registry of declared pages and settings. Windows handles catalog browsing and package validation. The hub carries bounded configuration updates when needed. The device asks for an explicit user action before adopting any new display or timer behavior. The first implementation should avoid generic script or binary execution on the legacy TomTom.

## First implementation to test

Import and manage one declarative theme package and one first-party timer preset. Verify the catalog can explain compatibility, the timer settings appear in the right place, disabling removes its launcher entry, and re-enabling preserves preferences. Test unknown capabilities, duplicate settings, disconnected owners, failed installation, cold boot and reverting an active theme. Add host integrations after the ownership and rollback paths pass.
