package main

import "testing"

func TestDashboardResponsiveBoundsFitClient(t *testing.T) {
	for _, width := range []int{dashboardMinimumWidth, 906, 1200, 1600} {
		for i := 0; i < len(dashboardNav); i++ {
			tab := dashboardTabBounds(i, width)
			if tab.x < 0 || tab.width <= 0 || tab.x+tab.width > width {
				t.Fatalf("tab %d at width %d exceeds client: %+v", i, width, tab)
			}
			if i > 0 {
				previous := dashboardTabBounds(i-1, width)
				if tab.y < previous.y+previous.height || tab.x != previous.x || tab.width != previous.width {
					t.Fatalf("tabs overlap at width %d: %+v, %+v", width, previous, tab)
				}
			}
		}

		left, right := dashboardCardBounds(width)
		bottomRight := dashboardRightBottomCardBounds(width)
		if left.x+left.width > right.x || right.x+right.width > width {
			t.Fatalf("dashboard cards exceed client at width %d: %+v, %+v", width, left, right)
		}
		if bottomRight.x != right.x || bottomRight.width != right.width || bottomRight.y+bottomRight.height != left.y+left.height {
			t.Fatalf("right bottom card misaligned at width %d: left=%+v bottomRight=%+v", width, left, bottomRight)
		}
		if left.width < 320 {
			t.Fatalf("preview card too narrow at width %d: %+v", width, left)
		}
		full := dashboardFullCardBounds(width, 126, 250)
		if full.x+full.width > width || full.width < 700 {
			t.Fatalf("full card invalid at width %d: %+v", width, full)
		}

		control := dashboardControlBounds(650, 200, 210, 30, width)
		if control.x < 0 || control.width <= 0 || control.x+control.width > width {
			t.Fatalf("control exceeds client at width %d: %+v", width, control)
		}
	}
}

func TestDashboardNavigationAndPinnedPreview(t *testing.T) {
	for idx, d := range dashboardNav {
		if dashboardNavIndex(d.page) != idx || dashboardTabBounds(idx, 0).y+39 > 640 {
			t.Fatalf("invalid destination %v", d)
		}
	}
	for i := 0; i < appearanceRows; i++ {
		y := appearanceRowTop + i*appearanceRowHeight
		seen := false
		for offset := 0; offset <= appearanceRows-appearanceVisibleRows; offset++ {
			row, visible := appearanceBounds(y, offset)
			if visible {
				seen = true
				if row < appearanceRowTop || row+70 > 500 {
					t.Fatal("editor row outside viewport")
				}
			}
			if pinned, ok := appearanceBounds(584, offset); !ok || pinned != 584 {
				t.Fatal("Apply moved")
			}
		}
		if !seen {
			t.Fatalf("unreachable editor row %d", i)
		}
	}
}

func TestDashboardMenuFitsSmallMonitor(t *testing.T) {
	for _, width := range []int{465, 520, 624, 640} {
		if dashboardSidebar(width) != 0 || dashboardWorkspaceWidth(width) != width {
			t.Fatalf("small window wastes space on a sidebar at %d", width)
		}
		for i := range dashboardNav {
			b := dashboardMenuBounds(i, width)
			if b.x < 0 || b.x+b.width > width || b.width < 130 || b.y+b.height >= dashboardMenuHeight {
				t.Fatalf("section %d would be clipped at %d: %+v", i, width, b)
			}
		}
	}
	if dashboardSidebar(1140) != dashboardSidebarWidth {
		t.Fatal("desktop sidebar disappeared")
	}
}
