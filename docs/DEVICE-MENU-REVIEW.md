# TomTom menu review

Use the [repository visual review rule](../AGENTS.md#visual-review-for-tomtom-changes) when changing on-device appearance. The renderer harness runs the TomTom's own C rendering code at 320×240 and writes PPM screenshots. Use a new output directory to keep its fixtures separate from other captures.

```sh
mkdir -p build/device-menu-review
gcc -std=gnu99 -O1 -idirafter /usr/include tests/device_menu_render.c -o build/device-menu-review/render
build/device-menu-review/render "$PWD/assets/faces" "$PWD/build/device-menu-review"
```

The developer menu prototype generated 52 screenshots. The review covered the launcher, clock and clock tools, theme and face previews, Quick settings, the full settings tree, brightness, power confirmation, media, lyrics, weather, agenda and GPS. It included paginated views and both states of the System menu with and without the developer marker. The new Developer menu was inspected in Ethernet, ready, starting, active, restoring and failed-restore states. The review led to brighter status text and a solid panel behind its instructions.

The harness exercises entry, the start and stop requests and return to System. The simulated USB controller additionally covers a trial waiting for selection, ending it early, the watchdog restoring Ethernet and displaying recovery when restoration fails. The ARM build and 21 renderer comparisons passed. The hub-dependent captures used offline states. Physical button timing, live provider content, USB module swaps and the LCD's displayed brightness were outside the renderer and simulated controller checks.

## Icon review for .6 development

The full 320×240 renderer walk produced 55 captures. All five contact sheets were opened and inspected. The review covered launcher tiles, both pages of scrolled lists, selection and Back, timer and alarm actions, the stopwatch before and after Start, quiet hours on and off, display and system settings, USB trial states, and the offline media, GPS, agenda and weather screens. The Windows C preview matched the device renderer pixel for pixel in 21 comparisons, including Settings over Horizon scenery. The physical panel and live provider views were outside this pass.
