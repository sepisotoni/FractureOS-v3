package main

import (
	"errors"
	"strconv"
	"strings"
)

type dashboardApp struct {
	page                    int
	name, description, hint string
	icon                    int
	colour                  uint32 // Windows COLORREF
}

var dashboardApps = []dashboardApp{
	{3, "Weather", "Local forecasts and storm alerts", "Choose your location and when the forecast appears.", 9, 0x64cbff},
	{dashboardAgendaPage, "Agenda", "Calendar events and reminders", "Connect a calendar and choose how much to show.", 10, 0xfdabbd},
	{dashboardMediaPage, "Music", "Spotify controls and synced lyrics", "Show what’s playing on this PC and follow the lyrics.", 11, 0xb7df6c},
	{dashboardSensorsPage, "PC temperature", "CPU temperature in Desk mode", "Show readings from this Windows PC on the clock.", 12, 0x8a99ff},
}

func (a dashboardApp) status(c Config, q IntegrationSettings, loaded bool) string {
	enabled := false
	switch a.page {
	case 3:
		if !loaded {
			return "Offline"
		}
		enabled = q.Weather.Enabled
	case dashboardAgendaPage:
		if !loaded {
			return "Offline"
		}
		if q.Agenda == nil {
			return "Unavailable"
		}
		enabled = q.Agenda.Enabled
	case dashboardMediaPage:
		enabled = c.MediaEnabled
	case dashboardSensorsPage:
		enabled = c.WindowsTemperature
	}
	if enabled {
		return "Enabled"
	}
	return "Off"
}

func appCatalogue(c Config, q IntegrationSettings, loaded, onlyEnabled bool) []dashboardApp {
	list := make([]dashboardApp, 0, len(dashboardApps))
	for _, app := range dashboardApps {
		if !onlyEnabled || app.status(c, q, loaded) == "Enabled" {
			list = append(list, app)
		}
	}
	return list
}

func appTile(i int, developer bool) dashboardBounds {
	if developer {
		return dashboardBounds{x: 25 + i%2*439, y: 142 + i/2*222, width: 417, height: 205}
	}
	return dashboardBounds{x: 25 + i%2*439, y: 132 + i/2*130, width: 417, height: 116}
}

func agendaFromEditor(previous AgendaConfig, enabled, locations bool, feed, count, days, reminder string) (AgendaConfig, error) {
	a := previous
	a.Enabled, a.ShowLocation = enabled, locations
	if feed = strings.TrimSpace(feed); feed != "" {
		a.FeedURL = feed
	}
	for _, v := range []struct {
		raw      string
		dst      *int
		max, min int
	}{
		{count, &a.MaxEvents, 8, 1}, {days, &a.Days, 7, 1}, {reminder, &a.ReminderMinutes, 60, 0},
	} {
		n, e := strconv.Atoi(strings.TrimSpace(v.raw))
		if e != nil || n < v.min || n > v.max {
			return previous, errors.New("Check the number of events, days and reminder minutes")
		}
		*v.dst = n
	}
	if err := validateAgenda(a); err != nil {
		return previous, err
	}
	return a, nil
}
