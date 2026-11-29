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
