package main

// These line icons share the same 18-pixel grid as the sidebar controls.
var dashboardIconPaths = [...][][][2]int{
	{ // Overview
		{{1, 8}, {9, 1}, {17, 8}},
		{{3, 7}, {3, 17}, {7, 17}, {7, 12}, {11, 12}, {11, 17}, {15, 17}, {15, 7}},
	},
	{ // Device
		{{4, 1}, {14, 1}, {16, 3}, {16, 15}, {14, 17}, {4, 17}, {2, 15}, {2, 3}, {4, 1}},
		{{5, 5}, {13, 5}, {13, 11}, {5, 11}, {5, 5}},
		{{8, 14}, {10, 14}},
	},
	{ // Appearance
		{{3, 2}, {15, 2}, {16, 4}, {16, 14}, {14, 16}, {4, 16}, {2, 14}, {2, 4}, {3, 2}},
		{{4, 12}, {8, 8}, {10, 10}, {13, 7}, {15, 9}},
		{{6, 5}, {7, 5}},
	},
	{ // Integrations
		{{6, 3}, {1, 3}, {1, 8}, {6, 8}, {6, 3}},
		{{12, 10}, {17, 10}, {17, 15}, {12, 15}, {12, 10}},
		{{6, 5}, {10, 5}, {13, 8}, {13, 10}},
		{{12, 13}, {8, 13}, {5, 10}, {5, 8}},
	},
	{ // System
		{{4, 1}, {4, 17}}, {{9, 1}, {9, 17}}, {{14, 1}, {14, 17}},
		{{2, 6}, {6, 6}}, {{7, 12}, {11, 12}}, {{12, 5}, {16, 5}},
	},
	{ // What's new
		{{3, 5}, {6, 2}, {12, 2}, {16, 6}, {16, 12}, {12, 16}, {6, 16}, {2, 12}},
		{{3, 1}, {3, 6}, {8, 6}},
		{{9, 7}, {9, 11}, {13, 11}},
	},
	{ // Share screen
		{{1, 2}, {17, 2}, {17, 13}, {1, 13}, {1, 2}}, {{9, 13}, {9, 16}}, {{5, 16}, {13, 16}},
	},
	{ // Audio
		{{1, 7}, {4, 7}, {9, 3}, {9, 15}, {4, 11}, {1, 11}, {1, 7}}, {{12, 6}, {14, 9}, {12, 12}}, {{15, 3}, {17, 6}, {17, 12}, {15, 15}},
	},
	{ // Notifications
		{{2, 13}, {4, 10}, {4, 6}, {6, 3}, {9, 2}, {12, 3}, {14, 6}, {14, 10}, {16, 13}, {2, 13}}, {{7, 16}, {11, 16}},
	},
	{ // Weather
		{{6, 3}, {9, 2}, {12, 3}, {14, 6}, {14, 9}, {12, 12}, {9, 13}, {6, 12}, {4, 9}, {4, 6}, {6, 3}},
		{{9, 0}, {9, 1}}, {{1, 7}, {3, 7}}, {{15, 7}, {17, 7}}, {{9, 14}, {9, 17}}, {{2, 1}, {4, 3}}, {{14, 3}, {16, 1}}, {{2, 14}, {4, 12}}, {{14, 12}, {16, 14}},
	},
	{ // Calendar
		{{2, 4}, {16, 4}, {16, 16}, {2, 16}, {2, 4}}, {{2, 8}, {16, 8}}, {{5, 1}, {5, 6}}, {{13, 1}, {13, 6}}, {{5, 11}, {7, 11}}, {{9, 11}, {11, 11}}, {{5, 13}, {7, 13}},
	},
	{ // Music
		{{6, 14}, {6, 4}, {16, 2}, {16, 12}, {13, 11}, {11, 13}, {12, 15}, {15, 15}, {16, 12}}, {{6, 7}, {16, 5}}, {{6, 14}, {4, 13}, {1, 14}, {1, 16}, {4, 17}, {6, 16}, {6, 14}},
	},
	{ // CPU
		{{3, 3}, {15, 3}, {15, 15}, {3, 15}, {3, 3}}, {{6, 6}, {12, 6}, {12, 12}, {6, 12}, {6, 6}},
		{{6, 0}, {6, 3}}, {{12, 0}, {12, 3}}, {{6, 15}, {6, 18}}, {{12, 15}, {12, 18}}, {{0, 6}, {3, 6}}, {{0, 12}, {3, 12}}, {{15, 6}, {18, 6}}, {{15, 12}, {18, 12}},
	},
}

func drawDashboardIcon(dc, pen uintptr, index, x, y, scale int) {
	old, _, _ := gdi32.NewProc("SelectObject").Call(dc, pen)
	for _, path := range dashboardIconPaths[index] {
		gdi32.NewProc("MoveToEx").Call(dc, uintptr(x+path[0][0]*scale), uintptr(y+path[0][1]*scale), 0)
		for _, point := range path[1:] {
			gdi32.NewProc("LineTo").Call(dc, uintptr(x+point[0]*scale), uintptr(y+point[1]*scale))
		}
	}
	gdi32.NewProc("SelectObject").Call(dc, old)
}

// App badges are drawn locally and own no persistent resources.
func drawAppBadge(dc uintptr, app dashboardApp, x, y int) {
	colour := uintptr(app.colour)
	bg, _, _ := gdi32.NewProc("CreateSolidBrush").Call((colour >> 2) & 0x3f3f3f)
	pen, _, _ := gdi32.NewProc("CreatePen").Call(0, 2, colour)
	oldBrush, _, _ := gdi32.NewProc("SelectObject").Call(dc, bg)
	noPen, _, _ := gdi32.NewProc("GetStockObject").Call(8)
	oldPen, _, _ := gdi32.NewProc("SelectObject").Call(dc, noPen)
	gdi32.NewProc("RoundRect").Call(dc, uintptr(x), uintptr(y), uintptr(x+60), uintptr(y+60), 28, 28)
	drawDashboardIcon(dc, pen, app.icon, x+12, y+12, 2)
	gdi32.NewProc("SelectObject").Call(dc, oldPen)
	gdi32.NewProc("SelectObject").Call(dc, oldBrush)
	gdi32.NewProc("DeleteObject").Call(bg)
	gdi32.NewProc("DeleteObject").Call(pen)
}
