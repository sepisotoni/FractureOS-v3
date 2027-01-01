package main

// releaseNotes is compiled into the app, so the notes always match the installed
// version and arrive with every update. Nothing here is fetched over the network.
type releaseNote struct {
	Version string   `json:"version"`
	Status  string   `json:"status"`
	Changes []string `json:"changes"`
}

var releaseNotes = []releaseNote{
	{
		Version: "v0.1.22.7",
		Status:  "Manual beta, not yet tried on a physical TomTom",
		Changes: []string{
			"Installing the TomTom update from the Windows app now keeps Switch to WinUSB. v0.1.22.6 dropped it.",
			"The USB link can no longer hang if a request is cancelled while stream numbers are being recycled.",
			"One unreadable add-on no longer discards the other installed add-ons.",
			"Restore previous colours works with theme names containing an underscore.",
		},
	},
	{
		Version: "v0.1.22.6",
		Status:  "Manual beta, not yet tried on a physical TomTom",
		Changes: []string{
			"Fixed the \"raw USB stream limit reached\" error: busy requests wait and stream numbers recycle.",
			"Switch to WinUSB from the TomTom Developer menu, and keep it when updating the device from a developer package.",
			"The TomTom logs each startup stage and restarts itself if no screen appears within 25 seconds.",
			"Apps asks before replacing a running countdown, can restore previous colours and survives a damaged library file.",
			"Apps now matches the web dashboard and has its own sidebar entry.",
			"Easier-to-read TomTom text, and fixes for the overlapping date and cut-off messages.",
		},
	},
	{
		Version: "v0.1.22.5",
		Status:  "Manual Add-ons beta",
		Changes: []string{
			"Browse, import and manage add-ons inside the Windows dashboard.",
			"Cancel the TomTom countdown from a timer preset and review what continues after uninstalling.",
			"Open the Add-ons catalog and its preview from the web dashboard.",
		},
	},
	{
		Version: "v0.1.22.4",
		Status:  "Manual Add-ons beta",
		Changes: []string{
			"Browse, install and manage TomTom presets from Apps → Browse add-ons.",
			"Import a shared timer or palette package after reviewing its author and action.",
			"Try the redesigned TomTom app menu and Quick settings with the matching device update.",
		},
	},
	{
		Version: "v0.1.22.3",
		Status:  "Manual Horizon beta",
		Changes: []string{
			"Browse one section at a time on a small Windows display, with a back button that stays visible.",
			"Show advanced controls with Developer mode in Connection settings.",
			"Watch the sun and moon move across the Horizon clock as the day passes.",
		},
	},
	{
		Version: "v0.1.22.2",
		Status:  "Horizon dashboard follow-up",
		Changes: []string{
			"Both manual Windows editions can retrieve matching TomTom tools.",
			"Use Forwarding for screen, audio and browser sharing.",
			"Keep the same dashboard as you resize it to the virtual display.",
		},
	},
	{
		Version: "v0.1.22.1",
		Status:  "Horizon dashboard follow-up",
		Changes: []string{
			"Scroll the regular dashboard on smaller displays without switching views.",
			"Find Screen, Audio and Browser pairing together under Forwarding.",
			"Install the bundled Virtual Display Driver or VB-CABLE from Forwarding.",
			"The developer edition can connect to the timed WinUSB trial from Connection.",
		},
	},
	{
		Version: "v0.1.22",
		Status:  "Developer beta · manual install",
		Changes: []string{
			"Horizon reflects local sunrise, sunset and weather across the clock and menus.",
			"Resize the Windows dashboard for compact quick settings on a second screen.",
			"Run a Windows hub or try an explicit WinUSB session with a prepared test device.",
			"Prepare a ONE v6 installation or update offline with the separate developer kit.",
		},
	},
	{
		Version: "v0.1.21.7",
		Status:  "Prerelease",
		Changes: []string{
			"Explore the redesigned Windows dashboard with grouped apps, device controls and preview.",
			"Find Settings at the end of the TomTom app menu and use four quick tiles for brightness, mute, Bedside and Settings.",
			"Update the TomTom from Windows with progress and verified file transfers through the connected hub.",
			"Keep a previous device application slot available for recovery if a new application fails to start.",
		},
	},
	{
		Version: "v0.1.21.5",
		Status:  "Prerelease",
		Changes: []string{
			"Give Chrome and Edge pairing its own Windows settings page so forwarding controls and status stay readable.",
			"Show the replacement warning before requesting tab capture and keep delayed capture events from stopping a newer share.",
			"Resume video forwarding when the same page advances to another episode and the next player can be identified.",
			"Find a previously paired Linux hub on the local network using its saved certificate fingerprint.",
			"Report unexpected TomTom stream disconnects.",
		},
	},
	{
		Version: "v0.1.21.4",
		Status:  "Prerelease",
		Changes: []string{
			"Replace an active TomTom screen share from Windows or Chrome after confirming; canceling keeps the current share running.",
		},
	},
	{
		Version: "v0.1.21.3",
		Status:  "Prerelease",
		Changes: []string{
			"Fix Chrome screen/window capture selection and prevent duplicate or disconnected video shares from interrupting active capture.",
			"Add an optional setting to include website subtitles and overlays when sharing a video.",
		},
	},
	{
		Version: "v0.1.21.2",
		Status:  "Prerelease",
		Changes: []string{
			"Improve Chrome video sharing over the TomTom USB link with a compact color format on supported devices; Exact detail and older devices keep full-color RGB565 forwarding.",
		},
	},
	{
		Version: "v0.1.21.1",
		Status:  "Prerelease",
		Changes: []string{
			"Pair Chrome and Edge directly from the Windows Forwarding page with a five-minute, single-use code; no terminal command or separate server is needed.",
			"Refresh the Send to TomTom extension with FractureOS branding, clear connection and sharing errors, and simpler picture/performance settings.",
			"Document the manual update path for the unpacked extension; automatic browser-store updates are not available.",
		},
	},
	{
		Version: "v0.1.21",
		Status:  "Prerelease",
		Changes: []string{
			"Windows screen and window sharing now includes the mouse pointer.",
			"Chrome capture is capped at 640x480 before scaling to the TomTom display; the optional unpacked extension is available as a separate release download.",
		},
	},
	{
		Version: "v0.1.20.4",
		Status:  "Prerelease",
		Changes: []string{
			"Keep screen-forwarding delay bounded on slow links during longer sharing sessions.",
		},
	},
	{
		Version: "v0.1.20.3",
		Status:  "Release",
		Changes: []string{
			"Screen forwarding keeps up with the latest image when the TomTom is busy, reducing the backlog of older frames.",
		},
	},
	{
		Version: "v0.1.20.2",
		Status:  "Prerelease",
		Changes: []string{
			"Screen forwarding now targets up to 30 frames per second and reports the frames confirmed by your TomTom.",
			"Optional screen recordings stop at 100 MB per session.",
		},
	},
	{
		Version: "v0.1.20.1",
		Status:  "Prerelease",
		Changes: []string{
			"Start screen forwarding from Windows and choose a display, an app window or a region.",
			"Keep forwarding in the tray after closing the dashboard, with a saved close preference.",
			"See confirmed frame rates and optionally record captured frames and timestamps.",
			"Choose an installed Windows playback device for audio forwarding and route apps through a virtual cable.",
			"Refreshed the Windows navigation icons and grouped screen and audio forwarding.",
		},
	},
	{
		Version: "v0.1.20",
		Status:  "Prerelease",
		Changes: []string{
			"Windows and web settings share the same navigation. Edit notification app filters from compact summaries, and turn quiet hours off without losing the schedule.",
			"The TomTom caches five notification icons so repeat icons can appear with the text.",
			"Browse wallpaper previews on the TomTom and companions, including the current or last saved PC wallpaper and five recent custom images.",
			"Use the face and widget studio to arrange clock digits, dates and widgets, and transfer layouts as JSON.",
			"Open GPS to see location, UTC and fix age on supported TomToms. Add the last fix to a clock face.",
			"Adjust wallpaper style, lyrics lookup and notification chimes from the TomTom while connected to the hub.",
			"Improved lyric timing and added experimental Windows primary-screen or crop mirroring.",
		},
	},
	{
		Version: "v0.1.19",
		Status:  "Prerelease",
		Changes: []string{
			"Choose 12-hour, 24-hour, or face-default time. Existing hour-only and menu timeout preferences carry forward.",
			"Reorganized the Windows dashboard with a sidebar and fixed clipped labels on resize. The dashboard opens in the tray process.",
			"Use the Windows primary monitor wallpaper. Wallpaper controls include night dimming, menu glass strength, and clock contrast.",
			"Show notification text before artwork, with manual mute, optional chimes, and quiet hours.",
			"Added offline Bedside scheduling, Quick settings shortcuts, six-hour weather warnings, and opt-in calendar reminders.",
			"The installed Windows app verifies and downloads its matching device deployment tools when requested.",
		},
	},
	{
		Version: "v0.1.18.1",
		Status:  "Prerelease",
		Changes: []string{
			"Wallpaper now lives under Appearance (Clock & faces | Wallpaper). Choosing a wallpaper only previews it; nothing is sent to the TomTom until you press Apply to TomTom.",
			"Restore previous returns to your previous wallpaper selection. FractureOS does not back up the wallpaper file stored on the TomTom itself.",
			"A wallpaper chosen while the TomTom is unplugged, or lost if the TomTom is re-flashed, is applied automatically when it connects.",
			"A solid colour records the theme and face background it replaces and puts exactly those back when you pick something else; Legacy black changes no theme or face colours.",
			"Windows Setup waits for FractureOS processes in the selected install folder to close before replacing files.",
			"The native dashboard resizes and starts the tray when you use Direct USB.",
			"Choose a city or town for weather. The web Overview can capture the current TomTom screen on request.",
			"Control the hour-only clock display and menu timeout from the Windows dashboard.",
			"Fixed: \"hub: 404 page not found\" when the app is newer than the Linux hub; the message now says to update the hub or use Direct USB.",
			"Fixed: opening the dashboard on a specific page (?page=) showed an error.",
			"Updates now accept four-part versions such as 0.1.18.1.",
		},
	},
	{
		Version: "v0.1.18",
		Status:  "Prerelease",
		Changes: []string{
			"Added automatic PC wallpaper forwarding on Windows, solid-color legacy background option, TomTom ONE v6 preset pack, and a custom crop/zoom/pan studio with last-5 history.",
			"Added escalating frosted glassmorphism and background blur across TomTom menus so text and icons stay readable over wallpapers.",
			"Added top-right HH:MM clock across TomTom menus and Today agenda.",
			"Expanded media title ASCII transliteration with Cyrillic, Greek, fullwidth ASCII, and common symbol fallbacks.",
		},
	},
	{
		Version: "v0.1.17",
		Status:  "Release",
		Changes: []string{
			"Added Direct USB PC mode so Windows can host the TomTom directly without a separate Linux hub, alongside Remote Linux hub mode.",
			"Added native Windows CPU and RAM collection and relaxed device audio subnet validation for USB-connected PCs.",
			"Redesigned the web dashboard with dark frosted glassmorphism and an interactive 320x240 Home Preview.",
			"Reorganized the native Windows dashboard cards and consolidated Windows Start menu shortcuts to a single FractureOS entry.",
			"Fixed duplicate /api/audio route registration, duplicate audio-start dispatch, and framebuffer file descriptor leaks.",
		},
	},
	{
		Version: "v0.1.15",
		Status:  "Prerelease",
		Changes: []string{
			"Desktop dashboard rework with responsive sections and local icons.",
			"Expanded weather descriptions and a song-title fallback for text the device font cannot show.",
			"Optional Today agenda and notification controls (quiet hours, app allow/block lists, delivery diagnostics).",
			"Native dashboard resizing, TomTom face/layout/theme presets and this What's new view.",
		},
	},
	{
		Version: "v0.1.14",
		Status:  "Prerelease",
		Changes: []string{
			"Added opt-in Linux/Windows system-audio forwarding with adjustable TomTom output gain.",
			"Added host-to-device time synchronization and compact Quick settings.",
		},
	},
	{
		Version: "v0.1.11",
		Status:  "Stable",
		Changes: []string{
			"Added timed lyrics, grouped Clock tools and Quick settings.",
			"Added a locally rendered Windows home preview and adaptive information dock.",
		},
	},
}
