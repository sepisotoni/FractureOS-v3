package main

const (
	dashboardLayoutBaseWidth = 906
	dashboardMinimumWidth    = 760
)

type dashboardBounds struct {
	x, y, width, height int
}

func dashboardControlBounds(x, y, width, height, clientWidth int) dashboardBounds {
	if clientWidth < dashboardMinimumWidth {
		clientWidth = dashboardMinimumWidth
	}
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
)

type dashboardDestination struct {
	title, hint string
	page, icon  int
}

var dashboardNav = [...]dashboardDestination{
	{"Home", "See your TomTom and choose what to do next.", 0, 0},
	{"My TomTom", "Adjust brightness, set quiet hours or start a timer.", dashboardDevicePage, 1},
	{"Personalise", "Try changes here first. Apply them when you're ready.", 1, 2},
	{"Share screen", "Show a display, a window or part of your desktop on the TomTom.", dashboardScreenPage, 6},
	{"Audio", "Play computer audio through your TomTom speaker.", dashboardAudioPage, 7},
	{"Notifications", "Choose which Windows alerts appear on your TomTom.", 4, 8},
	{"Apps", "Browse built-in apps and choose what appears on your TomTom.", dashboardAppsPage, 3},
	{"Connection", "Connect directly by USB or through a Windows or Linux hub.", 2, 4},
	{"Updates", "Update the Windows app or TomTom and read about recent changes.", 5, 5},
}

func dashboardNavIndex(page int) int {
	switch page {
	case dashboardQuietPage, dashboardTimersPage:
		page = dashboardDevicePage
	case 3, dashboardMediaPage, dashboardAgendaPage, dashboardSensorsPage, dashboardEnabledPage:
		page = dashboardAppsPage
	case dashboardExtensionPage:
		page = dashboardScreenPage
	case dashboardNewsPage:
		page = 5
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
	if index >= 7 {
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

func dashboardWorkspaceWidth(clientWidth int) int {
	return max(dashboardMinimumWidth, clientWidth-dashboardSidebarWidth)
}

func dashboardCardBounds(clientWidth int) (dashboardBounds, dashboardBounds) {
	if clientWidth < dashboardMinimumWidth {
		clientWidth = dashboardMinimumWidth
	}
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
	if clientWidth < dashboardMinimumWidth {
		clientWidth = dashboardMinimumWidth
	}
	return dashboardBounds{
		x:      25,
		y:      y,
		width:  clientWidth - 50,
		height: height,
	}
}

// The extended monitor advertises 640x480. Leave space for the taskbar
// and resize border, and keep the editor controls alive while tucked away.
func dashboardCompact(w, h int) bool {
	return w < dashboardMinimumWidth+dashboardSidebarWidth || h < 670
}

func quickBounds(index, width int) dashboardBounds {
	col := (width - 44) / 2
	return dashboardBounds{16 + (index%2)*(col+12), 84 + (index/2)*52, col, 42}
}
