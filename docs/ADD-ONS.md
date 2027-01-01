# Add-ons

Open **Apps → Browse add-ons…** in the Windows companion. The catalog comes with Focus Timer and Dusk Palette. Choose **Try preview** to use the controls with a temporary library and simulated countdown and palette. In the web dashboard, open **Integrations → Add-ons** and choose **Open preview**.

## Install and use

- Choose **Install** for a catalog preset or **Import add-on…** for a downloaded package. Review the file’s declared author and TomTom action before confirming.
- Choose **Open** under **Installed add-ons** to start a countdown or apply a palette through your connected hub. Use **App settings** to edit the timer durations. Built-in app settings remain in their respective companion views.
- **Disable** keeps settings and prevents starting new actions. You can still cancel the shared countdown from the disabled timer's settings. **Uninstall** removes the preset and its settings. A countdown you already started and a palette you already applied continue on the device. Cancel a countdown from **My TomTom → Timers & alarm**, or change the palette using the normal TomTom controls.

The companion stores the library on this PC in `%APPDATA%\fracture-v3\addons.json`. Both Windows editions include Add-ons. The live actions use the existing hub connection.

## Create and share

1. Download [Reading Timer](../addons/examples/reading-timer.fracture-addon.json) or [Lakeside](../addons/examples/lakeside.fracture-addon.json) and open it in a text editor.
2. Use your own ID such as `yourname.reading-timer`. Keep the same ID across versions. Use lowercase letters, digits and hyphens in the segments and start each segment with a letter. The `fracture.` namespace is reserved for the bundled catalog.
3. Set your name, author, description and version. A `timer-preset` sets `focus_minutes` from 1 to 120 and `break_minutes` from 1 to 60. A `palette-preset` chooses `amber`, `blue`, `midnight` or `teal`. Validate with the [package schema](../addons/package.schema.json) and try importing it yourself.
4. Publish the JSON as a release asset on your repository or offer it as a file download on your site. Share the download link and tell people to use **Import add-on…**. To install a newer file with the same ID in this beta, remove the earlier version first and reapply any custom timer settings.

The beta uses a bundled catalog and manual file imports. It has no public submissions, remote catalog or automatic add-on updates. Imported authors are self-declared. The companion accepts bounded data with one of two fixed actions. It grants no script execution, binary loading, file paths or arbitrary device commands. Packages configure existing TomTom features and appear in the companion library.

## Design for future app packages

The separate [draft app manifest](../addons/manifest.schema.json) sketches a contract for plugins with device, Windows or hub components. Its examples include [Focus Timer](../addons/examples/focus-timer.json), [Calendar Glance](../addons/examples/calendar-glance.json) and [Dusk Palette](../addons/examples/dusk-palette.json). This manifest describes proposed integrations and is separate from the import format.

| Declaration | Proposed location |
|---|---|
| TomTom everyday setting with `location: app` | Inside the TomTom app and the companion’s App settings |
| TomTom setting with `location: app-settings` | Companion App settings, saved on the connected TomTom |
| Windows-owned setting | Companion App settings, saved on the PC |
| Hub-owned setting | Companion App settings, saved on the paired hub |
| `visibility: developer` | Advanced App settings while Developer mode is on |

A future installer would verify catalog provenance, check supported capabilities and stage updates before activation. Each owner would track installed components under a shared add-on ID. Every owner must be a declared target, setting keys must be unique, and defaults must fit their declared bounds or choices. Disabled apps would release their subscriptions and stop their workers while retaining preferences.
