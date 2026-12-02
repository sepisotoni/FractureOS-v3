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

const dashboardSidebarWidth = 160

const (
	dashboardDevicePage = 6 + iota
	dashboardMediaPage
	dashboardNewsPage
	dashboardQuietPage
	dashboardAgendaPage
	dashboardAudioPage
	dashboardTimersPage
	dashboardExtensionPage
)

var dashboardNav = [...]string{"Overview", "Device", "Appearance", "Integrations", "System", "What's new"}
var dashboardNavPages = [...]int{0, dashboardDevicePage, 1, 3, 2, dashboardNewsPage}

func dashboardNavIndex(page int) int {
	switch page {
	case dashboardDevicePage, dashboardQuietPage, dashboardTimersPage:
		return 1
	case 1:
		return 2
	case 3, 4, dashboardMediaPage, dashboardAgendaPage, dashboardAudioPage, dashboardExtensionPage:
		return 3
	case 2, 5:
		return 4
	case dashboardNewsPage:
		return 5
	default:
		return 0
	}
}

func dashboardTabBounds(index, _ int) dashboardBounds {
	y := 126 + index*43
	if index >= 3 {
		y += 23
	}
	if index >= 4 {
		y += 23
	}
	return dashboardBounds{x: 12, y: y, width: dashboardSidebarWidth - 24, height: 38}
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
