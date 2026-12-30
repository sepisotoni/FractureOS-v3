package main

const (
	dashboardLayoutBaseWidth = 906
	dashboardMinimumWidth    = 760
	dashboardCanvasHeight    = 692
	dashboardHeaderHeight    = 54
	dashboardMenuHeight      = 338
	dashboardBackID          = 4090
)

type dashboardBounds struct {
	x, y, width, height int
}

func dashboardControlBounds(x, y, width, height, clientWidth int) dashboardBounds {
	return dashboardBounds{
		x:      x * clientWidth / dashboardLayoutBaseWidth,
		y:      y,
		width:  max(1, width*clientWidth/dashboardLayoutBaseWidth),
		height: height,
	}
}

const dashboardSidebarWidth = 192

const (
	dashboardDevicePage = 6 + iota
	dashboardMediaPage
	dashboardNewsPage
	dashboardQuietPage
	dashboardAgendaPage
	dashboardAudioPage
	dashboardTimersPage
	dashboardExtensionPage
	dashboardScreenPage
	dashboardAppsPage
	dashboardSensorsPage
	dashboardEnabledPage
	dashboardDeveloperPage
	dashboardAddonsPage
	dashboardInstalledAddonsPage
	dashboardAddonSettingsPage
)

type dashboardDestination struct {
	title, hint string
	page, icon  int
}

var dashboardNav = [...]dashboardDestination{
	{"Home", "See your TomTom and choose what to do next.", 0, 0},
	{"My TomTom", "Adjust brightness, set quiet hours or start a timer.", dashboardDevicePage, 1},
	{"Personalise", "Try changes here first. Apply them when you're ready.", 1, 2},
	{"Forwarding", "Share your screen, browser or PC audio with the TomTom.", dashboardScreenPage, 6},
	{"Notifications", "Choose which Windows alerts appear on your TomTom.", 4, 8},
	{"Apps", "Browse built-in apps and choose what appears on your TomTom.", dashboardAppsPage, 3},
	{"Connection", "Connect directly by USB or through a Windows or Linux hub.", 2, 4},
	{"Updates", "Update the Windows app or TomTom and read about recent changes.", 5, 5},
}

func dashboardNavIndex(page int) int {
	switch page {
	case dashboardQuietPage, dashboardTimersPage:
		page = dashboardDevicePage
	case 3, dashboardMediaPage, dashboardAgendaPage, dashboardSensorsPage, dashboardEnabledPage, dashboardAddonsPage, dashboardInstalledAddonsPage, dashboardAddonSettingsPage:
		page = dashboardAppsPage
	case dashboardExtensionPage, dashboardAudioPage:
		page = dashboardScreenPage
	case dashboardNewsPage:
		page = 5
	case dashboardDeveloperPage:
		page = 2
	}
	for i, d := range dashboardNav {
		if page == d.page {
			return i
		}
	}
	return 0
}

func dashboardTabBounds(index, _ int) dashboardBounds {
	y := 116 + index*45
	if index >= 3 {
		y += 38
	}
	if index >= 6 {
		y += 38
	}
	return dashboardBounds{x: 12, y: y, width: dashboardSidebarWidth - 24, height: 39}
}

// Only complete editor rows scroll. The preview, tabs and Apply stay anchored.
const (
	appearanceRowHeight   = 86
	appearanceRowTop      = 147
	appearanceRows        = 5
	appearanceVisibleRows = 4
)

func appearanceBounds(y, scroll int) (int, bool) {
	if y < appearanceRowTop || y >= appearanceRowTop+appearanceRows*appearanceRowHeight {
		return y, true
	}
	y -= scroll * appearanceRowHeight
	return y, y >= appearanceRowTop && y < appearanceRowTop+appearanceVisibleRows*appearanceRowHeight
}

func dashboardSidebar(clientWidth int) int {
	if clientWidth < dashboardMinimumWidth+dashboardSidebarWidth {
		return 0
	}
	return dashboardSidebarWidth
}

func dashboardWorkspaceWidth(clientWidth int) int {
	return max(1, clientWidth-dashboardSidebar(clientWidth))
}

func dashboardMenuBounds(index, width int) dashboardBounds {
	group, column, columns := index/3, index%3, 3
	if group == 2 {
		columns = 2
	}
	const margin, gap = 16, 10
	cellWidth := (width - 2*margin - (columns-1)*gap) / columns
	return dashboardBounds{margin + column*(cellWidth+gap), 105 + group*87, cellWidth, 47}
}

func dashboardCardBounds(clientWidth int) (dashboardBounds, dashboardBounds) {
	const margin, gap = 25, 20
	width := (clientWidth - 2*margin - gap) / 2
	return dashboardBounds{
			x: margin, y: 126, width: width, height: 422,
		}, dashboardBounds{
			x: margin + width + gap, y: 126, width: width, height: 244,
		}
}

func dashboardRightBottomCardBounds(clientWidth int) dashboardBounds {
	_, rightTop := dashboardCardBounds(clientWidth)
	return dashboardBounds{
		x:      rightTop.x,
		y:      rightTop.y + rightTop.height + 16,
		width:  rightTop.width,
		height: 162,
	}
}

func dashboardFullCardBounds(clientWidth, y, height int) dashboardBounds {
	return dashboardBounds{
		x:      25,
		y:      y,
		width:  clientWidth - 50,
		height: height,
	}
}

// Extents include room for the status line below the last controls.
func dashboardPageHeight(page int, developer, wallpaper bool, connectionHeight int) int {
	switch page {
	case dashboardDeveloperPage:
		if developer {
			return 478
		}
		return 374
	case 2:
		return connectionHeight
	case 3:
		if !developer {
			return 461
		}
	case dashboardScreenPage:
		if !developer {
			return 505
		}
	case dashboardAudioPage:
		if !developer {
			return 510
		}
		return 562
	case dashboardExtensionPage, dashboardNewsPage:
		return 562
	case dashboardMediaPage, dashboardAgendaPage:
		return 563
	case dashboardSensorsPage:
		if !developer {
			return 454
		}
	case dashboardDevicePage:
		if !developer {
			return 508
		}
	case dashboardAppsPage, dashboardEnabledPage:
		if !developer {
			return 434
		}
	case dashboardAddonsPage, dashboardInstalledAddonsPage, dashboardAddonSettingsPage:
		return 570
	case dashboardTimersPage:
		return 388
	case dashboardQuietPage, 5:
		return 528
	case 1:
		if wallpaper {
			return 610
		}
	}
	return dashboardCanvasHeight
}
