package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

//go:embed addons.html
var addonPage string

const (
	addonTimer = "timer-preset"
	addonTheme = "palette-preset"
)

type addonPackage struct {
	SchemaVersion int    `json:"schema_version"`
	ID            string `json:"id"`
	Name          string `json:"name"`
	Author        string `json:"author"`
	Version       string `json:"version"`
	Description   string `json:"description"`
	Kind          string `json:"kind"`
	Focus         int    `json:"focus_minutes,omitempty"`
	Break         int    `json:"break_minutes,omitempty"`
	Palette       string `json:"palette,omitempty"`
}

type installedAddon struct {
	Package addonPackage `json:"package"`
	Enabled bool         `json:"enabled"`
	// Colours in use before this palette was applied, so it can be undone.
	PreviousTheme string `json:"previous_theme,omitempty"`
}

var bundledAddons = []addonPackage{
	{SchemaVersion: 1, ID: "fracture.focus-timer", Name: "Focus Timer", Author: "FractureOS", Version: "1.0.0",
		Description: "Start a focus session or a short break on the TomTom.", Kind: addonTimer, Focus: 25, Break: 5},
	{SchemaVersion: 1, ID: "fracture.dusk-palette", Name: "Dusk Palette", Author: "FractureOS", Version: "1.0.0",
		Description: "Apply the TomTom’s warm amber menu colours.", Kind: addonTheme, Palette: "amber"},
}

var exampleAddon = addonPackage{
	SchemaVersion: 1, ID: "example.reading-timer", Name: "Reading Timer", Author: "Example", Version: "1.0.0",
	Description: "A 40-minute reading preset with a 10-minute break.", Kind: addonTimer, Focus: 40, Break: 10,
}

var addonID = regexp.MustCompile(`^[a-z][a-z0-9-]*(\.[a-z][a-z0-9-]*)+$`)
var addonVersion = regexp.MustCompile(`^[0-9]{1,6}(\.[0-9]{1,6}){2}$`)

func addonLabel(s string, max int) bool {
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > max || strings.TrimSpace(s) != s || s == "" {
		return false
	}
	return strings.IndexFunc(s, unicode.IsControl) == -1
}

func (a addonPackage) validate() error {
	if a.SchemaVersion != 1 || len(a.ID) > 64 || !addonID.MatchString(a.ID) || !addonVersion.MatchString(a.Version) {
		return errors.New("use schema_version 1, a qualified add-on ID, and a version such as 1.0.0")
	}
	if !addonLabel(a.Name, 36) || !addonLabel(a.Author, 48) || !addonLabel(a.Description, 200) {
		return errors.New("provide a short name, author and description")
	}
	switch a.Kind {
	case addonTimer:
		if a.Focus < 1 || a.Focus > 120 || a.Break < 1 || a.Break > 60 || a.Palette != "" {
			return errors.New("use 1–120 focus minutes and 1–60 break minutes")
		}
	case addonTheme:
		switch a.Palette {
		case "amber", "blue", "midnight", "teal":
		default:
			return errors.New("choose the amber, blue, midnight or teal palette")
		}
		if a.Focus != 0 || a.Break != 0 {
			return errors.New("palette presets have no timer durations")
		}
	default:
		return errors.New("supported add-ons are timer-preset and palette-preset")
	}
	return nil
}

func decodeAddonJSON(input io.Reader, value any) error {
	decoder := json.NewDecoder(input)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		return err
	}
	if decoder.Decode(new(any)) != io.EOF {
		return errors.New("expected one JSON object")
	}
	return nil
}

func loadAddons(dir string) (map[string]installedAddon, error) {
	state := map[string]installedAddon{}
	data, err := readConfigFile(filepath.Join(dir, "addons.json"))
	if errors.Is(err, os.ErrNotExist) {
		return state, nil
	}
	if err != nil {
		return nil, err
	}
	// One bad entry (a newer version's add-on, a half-written file) must not
	// lock the whole library. Keep what is valid and set the original aside.
	var entries map[string]json.RawMessage
	damaged := len(data) > 256*1024 || json.Unmarshal(data, &entries) != nil || entries == nil || len(entries) > 100
	if !damaged {
		// Decode one at a time so one wrong field type cannot discard the rest.
		for id, raw := range entries {
			var item installedAddon
			if json.Unmarshal(raw, &item) != nil {
				damaged = true
				continue
			}
			state[id] = item
		}
	}
	if damaged {
		state = map[string]installedAddon{}
	}
	for id, item := range state {
		if id != item.Package.ID || item.Package.validate() != nil {
			delete(state, id)
			damaged = true
		}
	}
	for _, bundled := range bundledAddons {
		if item, ok := state[bundled.ID]; ok && item.Package.Version != bundled.Version && item.Package.Kind == bundled.Kind {
			focus, pause := item.Package.Focus, item.Package.Break
			item.Package = bundled
			if bundled.Kind == addonTimer {
				item.Package.Focus, item.Package.Break = focus, pause
			}
			state[bundled.ID] = item
		}
	}
	if damaged {
		if err := os.WriteFile(filepath.Join(dir, "addons.json.bad"), data, 0600); err != nil {
			return nil, errors.New("the installed add-ons file is invalid and could not be backed up")
		}
	}
	return state, nil
}

func saveAddons(dir string, state map[string]installedAddon) error {
	temp, err := os.CreateTemp(dir, "addons-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	defer temp.Close()
	if err := json.NewEncoder(temp).Encode(state); err != nil {
		return err
	}
	if err := temp.Sync(); err != nil {
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	return replaceFile(temp.Name(), filepath.Join(dir, "addons.json"))
}

type addonRequest struct {
	Action  string        `json:"action"`
	ID      string        `json:"id,omitempty"`
	Package *addonPackage `json:"package,omitempty"`
	Enabled *bool         `json:"enabled,omitempty"`
	Focus   int           `json:"focus_minutes,omitempty"`
	Break   int           `json:"break_minutes,omitempty"`
	Run     string        `json:"run,omitempty"`
	// Replace confirms that a countdown already running may be overwritten.
	Replace bool `json:"replace,omitempty"`
}

func updateAddons(state map[string]installedAddon, request addonRequest) error {
	item, exists := state[request.ID]
	switch request.Action {
	case "install", "import":
		var candidate addonPackage
		if request.Action == "import" {
			if request.Package == nil {
				return errors.New("choose an add-on JSON file")
			}
			candidate = *request.Package
			if strings.HasPrefix(candidate.ID, "fracture.") {
				return errors.New("the fracture namespace is reserved for bundled add-ons")
			}
		} else {
			for _, pkg := range bundledAddons {
				if pkg.ID == request.ID {
					candidate = pkg
					break
				}
			}
			if candidate.ID == "" {
				return errors.New("this add-on is not in the bundled catalog")
			}
		}
		if err := candidate.validate(); err != nil {
			return err
		}
		if _, present := state[candidate.ID]; present {
			return errors.New("that ID is already installed")
		}
		if len(state) >= 100 {
			return errors.New("the add-on library is full")
		}
		state[candidate.ID] = installedAddon{Package: candidate, Enabled: true}
	case "enable":
		if !exists || request.Enabled == nil {
			return errors.New("choose an installed add-on and an enabled state")
		}
		item.Enabled = *request.Enabled
		state[request.ID] = item
	case "settings":
		if !exists || item.Package.Kind != addonTimer {
			return errors.New("choose an installed timer preset")
		}
		item.Package.Focus, item.Package.Break = request.Focus, request.Break
		if err := item.Package.validate(); err != nil {
			return err
		}
		state[request.ID] = item
	case "uninstall":
		if !exists {
			return errors.New("choose an installed add-on")
		}
		delete(state, request.ID)
	default:
		return errors.New("unknown add-on action")
	}
	return nil
}

func addonCommand(item installedAddon, action string) (string, error) {
	if item.Package.Kind == addonTimer && action == "cancel" {
		return "timer 0", nil
	}
	if item.Package.Kind == addonTheme && action == "revert" {
		if !themeName.MatchString(item.PreviousTheme) {
			return "", errors.New("there are no earlier colours to restore")
		}
		return "theme " + item.PreviousTheme, nil
	}
	if !item.Enabled {
		return "", errors.New("enable this add-on first")
	}
	switch item.Package.Kind {
	case addonTimer:
		switch action {
		case "focus":
			return fmt.Sprintf("timer %d", item.Package.Focus*60), nil
		case "break":
			return fmt.Sprintf("timer %d", item.Package.Break*60), nil
		}
	case addonTheme:
		if action == "apply" {
			return "theme " + item.Package.Palette, nil
		}
	}
	return "", errors.New("this add-on does not have that action")
}

func sortedAddons(state map[string]installedAddon) []installedAddon {
	items := make([]installedAddon, 0, len(state))
	for _, item := range state {
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Package.ID < items[j].Package.ID })
	return items
}

func writeAddonLibrary(w http.ResponseWriter, state map[string]installedAddon) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(struct {
		Catalog   []addonPackage   `json:"catalog"`
		Installed []installedAddon `json:"installed"`
	}{bundledAddons, sortedAddons(state)})
}

func changeAddonLibrary(ctx context.Context, dir string, request addonRequest) (map[string]installedAddon, int, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, http.StatusInternalServerError, errors.New("could not create add-on settings")
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	unlock, err := lockAddonLibrary(ctx, filepath.Join(dir, "addons.lock"))
	if err != nil {
		return nil, http.StatusServiceUnavailable, errors.New("the add-on library is busy or unavailable")
	}
	defer unlock()
	state, err := loadAddons(dir)
	if err != nil {
		return nil, http.StatusInternalServerError, fmt.Errorf("could not read add-ons: %w", err)
	}
	if err = updateAddons(state, request); err != nil {
		return nil, http.StatusBadRequest, err
	}
	if err = saveAddons(dir, state); err != nil {
		return nil, http.StatusInternalServerError, fmt.Errorf("could not save add-ons: %w", err)
	}
	return state, http.StatusOK, nil
}

// themeName limits what may be echoed back into a device command.
var themeName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,30}$`)

type countdownRunning int

func (c countdownRunning) Error() string {
	return fmt.Sprintf("A countdown is already running (%d:%02d left)", int(c)/60, int(c)%60)
}

func runAddon(ctx context.Context, dir string, c Config, item installedAddon, request addonRequest) error {
	command, err := addonCommand(item, request.Run)
	if err != nil {
		return err
	}
	starts := request.Run == "focus" || request.Run == "break"
	var before struct {
		Theme string `json:"theme"`
		Timer int    `json:"timer_seconds"`
	}
	if (starts && !request.Replace) || request.Run == "apply" {
		raw, err := hubCallContext(ctx, c, "status")
		if err != nil {
			return fmt.Errorf("TomTom: %w", err)
		}
		// An unreadable reply only loses the extra safety, not the action.
		_ = json.Unmarshal([]byte(strings.TrimSpace(raw)), &before)
	}
	if starts && !request.Replace && before.Timer > 0 {
		return countdownRunning(before.Timer)
	}
	if _, err = hubCallContext(ctx, c, command); err != nil {
		return fmt.Errorf("TomTom: %w", err)
	}
	switch {
	case request.Run == "apply" && before.Theme != item.Package.Palette && themeName.MatchString(before.Theme):
		return setPreviousTheme(ctx, dir, item.Package.ID, before.Theme)
	case request.Run == "revert":
		return setPreviousTheme(ctx, dir, item.Package.ID, "")
	}
	return nil
}

func setPreviousTheme(ctx context.Context, dir, id, theme string) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	unlock, err := lockAddonLibrary(ctx, filepath.Join(dir, "addons.lock"))
	if err != nil {
		return errors.New("the add-on library is busy or unavailable")
	}
	defer unlock()
	state, err := loadAddons(dir)
	if err != nil {
		return err
	}
	item, ok := state[id]
	if !ok {
		return nil
	}
	item.PreviousTheme = theme
	state[id] = item
	return saveAddons(dir, state)
}

func addonAPIRoute(w http.ResponseWriter, r *http.Request, c Config) {
	dir := configDir()
	if r.Method == "GET" {
		state, err := loadAddons(dir)
		if err != nil {
			http.Error(w, "Could not read add-ons: "+err.Error(), http.StatusInternalServerError)
			return
		}
		writeAddonLibrary(w, state)
		return
	}
	if r.Method != "POST" {
		http.Error(w, "GET or POST required", http.StatusMethodNotAllowed)
		return
	}
	var request addonRequest
	if err := decodeAddonJSON(http.MaxBytesReader(w, r.Body, 16*1024), &request); err != nil {
		http.Error(w, "Invalid add-on request: "+err.Error(), http.StatusBadRequest)
		return
	}
	if request.Action == "run" {
		state, err := loadAddons(dir)
		if err != nil {
			http.Error(w, "Could not read add-ons: "+err.Error(), http.StatusInternalServerError)
			return
		}
		item, ok := state[request.ID]
		if !ok {
			http.Error(w, "Choose an installed add-on", http.StatusBadRequest)
			return
		}
		if _, err = addonCommand(item, request.Run); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err = runAddon(r.Context(), dir, c, item, request); err != nil {
			status := http.StatusBadGateway
			var busy countdownRunning
			if errors.As(err, &busy) {
				status = http.StatusConflict
			}
			http.Error(w, err.Error(), status)
			return
		}
		// Read again so a concurrent install or removal is visible after a slow command.
		state, err = loadAddons(dir)
		if err != nil {
			http.Error(w, "Could not read add-ons: "+err.Error(), http.StatusInternalServerError)
			return
		}
		writeAddonLibrary(w, state)
		return
	}
	state, status, err := changeAddonLibrary(r.Context(), dir, request)
	if err != nil {
		http.Error(w, err.Error(), status)
		return
	}
	writeAddonLibrary(w, state)
}
