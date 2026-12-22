package main

import "testing"

func TestAppCatalogue(t *testing.T) {
	c := Config{MediaEnabled: true}
	q := IntegrationSettings{Weather: WeatherConfig{Enabled: true}, Agenda: &AgendaConfig{}}
	all := appCatalogue(c, q, true, false)
	seen := map[int]bool{}
	for i, app := range all {
		if seen[app.page] || dashboardNavIndex(app.page) != dashboardNavIndex(dashboardAppsPage) {
			t.Fatalf("invalid app destination %v", app)
		}
		seen[app.page] = true
		tile := appTile(i%4, false)
		for _, width := range []int{dashboardMinimumWidth, 906, 1280} {
			b := dashboardControlBounds(tile.x, tile.y, tile.width, tile.height, width)
			if b.x < 0 || b.x+b.width > width || b.y < 130 || b.y+b.height > dashboardPageHeight(dashboardAppsPage, false, false, 0)-48 {
				t.Fatalf("app tile %v outside content area", b)
			}
		}
	}
	for _, page := range []int{3, dashboardAgendaPage, dashboardMediaPage, dashboardSensorsPage} {
		if !seen[page] {
			t.Fatalf("missing page %d", page)
		}
	}
	if enabled := appCatalogue(c, q, true, true); len(enabled) != 2 || enabled[0].page != 3 || enabled[1].page != dashboardMediaPage {
		t.Fatalf("incorrect enabled apps %v", enabled)
	}
	if enabled := appCatalogue(c, q, false, true); len(enabled) != 1 || enabled[0].page != dashboardMediaPage {
		t.Fatalf("stale hub data %v", enabled)
	}
	if (dashboardApp{page: dashboardAgendaPage}).status(c, IntegrationSettings{}, true) != "Unavailable" {
		t.Fatal("hub without Agenda should not report it as turned off")
	}
}

func TestAgendaEditor(t *testing.T) {
	old := AgendaConfig{Enabled: true, FeedURL: "https://example.invalid/private.ics", MaxEvents: 5}
	updated, err := agendaFromEditor(old, true, true, " ", "6", "7", "0")
	if err != nil || updated.FeedURL != old.FeedURL || !updated.ShowLocation || updated.Days != 7 || updated.MaxEvents != 6 || updated.ReminderMinutes != 0 {
		t.Fatalf("blank link should preserve saved calendar: %v", err)
	}
	for _, args := range [][4]string{{"http://example.invalid", "5", "3", "0"}, {"", "9", "3", "1"}, {"", "5", "0", "0"}, {"", "4", "3", "61"}, {"", "4", "3", "bad"}} {
		if a, err := agendaFromEditor(old, true, false, args[0], args[1], args[2], args[3]); err == nil || a != old {
			t.Fatal("invalid settings must preserve prior calendar")
		}
	}
}

func TestPlaybackChoices(t *testing.T) {
	devices := []AudioDevice{{Name: "System default"}, {ID: "cable"}, {ID: "speakers"}}
	for _, want := range []int{1, 2} {
		list, i := playbackChoices(devices, "cable")
		if i != want || list[i].ID != "cable" {
			t.Fatal("selection followed the list index")
		}
		devices[1], devices[2] = devices[2], devices[1]
	}
	list, i := playbackChoices(devices[:1], "cable")
	if i != 1 || list[i].ID != "cable" {
		t.Fatal("unplug switched to default output")
	}
	list, i = playbackChoices(nil, "")
	if i != 0 || len(list) != 1 || list[i].ID != "" {
		t.Fatal("missing default output")
	}
}
