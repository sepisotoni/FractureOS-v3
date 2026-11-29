package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

// fakeTomTom models the device-side wallpaper contract: upload + "wallpaper
// load" sets wallpaper_hash, "wallpaper clear" zeroes it. The hash function
// differs from the real device on purpose: the host must not depend on it.
type fakeTomTom struct {
	online     bool
	legacy     bool // firmware < 0.1.11: no home-state
	hash       uint32
	staged     []byte
	uploads    int
	clears     int
	batches    [][]string
	failLoad   bool
	themeBG    string
	faceBG     string
	resetCalls int
}

func (f *fakeTomTom) wpConnected() bool { return true }
func (f *fakeTomTom) wpUpload(d []byte) error {
	if !f.online {
		return errors.New("offline")
	}
	f.uploads++
	f.staged = append([]byte(nil), d...)
	return nil
}
func (f *fakeTomTom) batch(c []string) error {
	if !f.online {
		return errors.New("offline")
	}
	f.batches = append(f.batches, c)
	for _, cmd := range c {
		switch {
		case strings.HasPrefix(cmd, "theme-set background "):
			f.themeBG = strings.TrimPrefix(cmd, "theme-set background ")
		case strings.HasPrefix(cmd, "face-set background "):
			f.faceBG = strings.TrimPrefix(cmd, "face-set background ")
		case strings.Contains(cmd, "reset"):
			f.resetCalls++
		}
	}
	return nil
}
func (f *fakeTomTom) call(cmd string) (string, error) {
	if !f.online {
		return "", errors.New("offline")
	}
	switch cmd {
	case "theme-reset", "face-reset":
		f.resetCalls++
		return "OK", nil
	case "theme-get":
		return fmt.Sprintf(`{"background":"%s","foreground":"ffffff"}`, f.bg(f.themeBG, "101820")), nil
	case "face-get":
		return fmt.Sprintf(`{"atlas":"x","background":"%s"}`, f.bg(f.faceBG, "0a0a0a")), nil
	case "wallpaper load":
		if f.failLoad {
			return "", errors.New("ERR")
		}
		h := fnv.New32a()
		h.Write(f.staged)
		f.hash = h.Sum32() | 1
		return "OK", nil
	case "wallpaper clear":
		f.clears++
		f.hash = 0
		return "OK", nil
	case "home-state":
		if f.legacy {
			return "", errors.New("unknown command")
		}
		return fmt.Sprintf("FPR1\nface=aqua\nwallpaper_hash=%d\nEND\n", f.hash), nil
	case "status":
		return fmt.Sprintf(`{"wallpaper_active":%v}`, f.hash != 0), nil
	}
	return "", errors.New("unexpected command " + cmd)
}

func (f *fakeTomTom) bg(v, def string) string {
	if v == "" {
		return def
	}
	return v
}

// offlineTomTom is a Broker-like device that is not connected at all.
type offlineTomTom struct{ fakeTomTom }

func (o *offlineTomTom) wpConnected() bool { return false }

func wpEnv(t *testing.T) {
	t.Helper()
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)
	t.Setenv("APPDATA", tmp)
	orig, _ := os.Getwd()
	if err := os.Chdir(".."); err != nil { // repo root so assets/ presets resolve
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chdir(orig) })
	c, err := readConfig() // real defaults, as the app starts
	if err != nil {
		t.Fatal(err)
	}
	c.Wallpaper = WallpaperConfig{Mode: "color", Color: "000000"}
	if err := saveConfig(c); err != nil {
		t.Fatal(err)
	}
}

func presetSel(name string) WallpaperConfig { return WallpaperConfig{Mode: "preset", Preset: name} }

const presetA = "01-purple-blue-ribbon-flow.jpg"
const presetB = "02-midnight-sweep.jpg"

func mustApply(t *testing.T, d wallpaperDevice, w WallpaperConfig) wallpaperApplyResult {
	t.Helper()
	r, err := applyWallpaper(d, w, nil, wallpaperApplyOptions{})
	if err != nil {
		t.Fatalf("apply %+v: %v", w, err)
	}
	return r
}

func TestOfflineApplyThenPlugInSyncsOnceAndIsIdempotent(t *testing.T) {
	wpEnv(t)
	res := mustApply(t, &offlineTomTom{}, presetSel(presetA))
	if res.DeviceApplied || !strings.Contains(res.Warning, "when it connects") {
		t.Fatalf("offline apply should save with a warning, got %+v", res)
	}
	c, _ := readConfig()
	if c.Wallpaper.Preset != presetA || c.Wallpaper.Mode != "preset" {
		t.Fatalf("selection not persisted: %+v", c.Wallpaper)
	}
	dev := &fakeTomTom{online: true}
	if pushed, err := syncWallpaper(dev); err != nil || !pushed || dev.uploads != 1 || dev.hash == 0 {
		t.Fatalf("plug-in sync: pushed=%v err=%v uploads=%d hash=%d", pushed, err, dev.uploads, dev.hash)
	}
	if pushed, err := syncWallpaper(dev); err != nil || pushed || dev.uploads != 1 {
		t.Fatalf("second sync must be a no-op: pushed=%v err=%v uploads=%d", pushed, err, dev.uploads)
	}
}

func TestStaleDeviceWallpaperIsReplacedAfterOfflineChange(t *testing.T) {
	// Regression: the old supervisor only checked "wallpaper_active", so a device
	// still holding wallpaper A never received the newly chosen wallpaper B.
	wpEnv(t)
	dev := &fakeTomTom{online: true}
	mustApply(t, dev, presetSel(presetA))
	hashA := dev.hash
	mustApply(t, &offlineTomTom{}, presetSel(presetB))
	if pushed, err := syncWallpaper(dev); err != nil || !pushed {
		t.Fatalf("expected B to be pushed: pushed=%v err=%v", pushed, err)
	}
	if dev.hash == hashA || dev.uploads != 2 {
		t.Fatalf("device still has old wallpaper (hash %d, uploads %d)", dev.hash, dev.uploads)
	}
}

func TestDeviceReflashRestoresWallpaper(t *testing.T) {
	wpEnv(t)
	dev := &fakeTomTom{online: true}
	mustApply(t, dev, presetSel(presetA))
	dev.hash = 0 // device lost its wallpaper (reflash / file wiped)
	if pushed, err := syncWallpaper(dev); err != nil || !pushed || dev.hash == 0 {
		t.Fatalf("wallpaper not restored: pushed=%v err=%v hash=%d", pushed, err, dev.hash)
	}
}

func TestSolidColourAppliesAndResyncs(t *testing.T) {
	wpEnv(t)
	dev := &fakeTomTom{online: true}
	mustApply(t, dev, presetSel(presetA)) // device has a wallpaper
	mustApply(t, &offlineTomTom{}, WallpaperConfig{Mode: "color", Color: "112233"})
	if pushed, err := syncWallpaper(dev); err != nil || !pushed {
		t.Fatalf("colour resync: pushed=%v err=%v", pushed, err)
	}
	if dev.hash != 0 || dev.clears != 1 || len(dev.batches) != 1 ||
		dev.batches[0][0] != "face-set background 112233" || dev.batches[0][1] != "theme-set background 112233" {
		t.Fatalf("colour not applied: hash=%d clears=%d batches=%v", dev.hash, dev.clears, dev.batches)
	}
	if pushed, _ := syncWallpaper(dev); pushed {
		t.Fatal("colour sync must be idempotent")
	}
}

func TestLegacyFirmwareFallsBackToStatus(t *testing.T) {
	wpEnv(t)
	dev := &fakeTomTom{online: true, legacy: true}
	mustApply(t, dev, presetSel(presetA))
	if pushed, _ := syncWallpaper(dev); pushed {
		t.Fatal("legacy device with wallpaper loaded must not be re-pushed")
	}
	dev.hash = 0
	if pushed, err := syncWallpaper(dev); err != nil || !pushed {
		t.Fatalf("legacy device missing wallpaper must be re-pushed: %v %v", pushed, err)
	}
}

func TestUnconfirmedLoadIsReportedAndRetried(t *testing.T) {
	wpEnv(t)
	dev := &fakeTomTom{online: true, failLoad: true}
	res := mustApply(t, dev, presetSel(presetA))
	if res.DeviceApplied || res.Warning == "" {
		t.Fatalf("failed load must warn, got %+v", res)
	}
	dev.failLoad = false
	if pushed, err := syncWallpaper(dev); err != nil || !pushed {
		t.Fatalf("retry after failure: %v %v", pushed, err)
	}
}

func TestDryRunChangesNothing(t *testing.T) {
	wpEnv(t)
	dev := &fakeTomTom{online: true}
	img := image.NewRGBA(image.Rect(0, 0, 64, 48))
	img.SetRGBA(1, 1, color.RGBA{200, 10, 10, 255})
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	res, err := applyWallpaper(dev, WallpaperConfig{Mode: "custom"}, buf.Bytes(), wallpaperApplyOptions{DryRun: true, Name: "x"})
	if err != nil || !res.DryRun || len(res.PNG) == 0 {
		t.Fatalf("dry run: %v %+v", err, res)
	}
	c, _ := readConfig()
	if c.Wallpaper.Mode != "color" {
		t.Fatalf("dry run saved config: %+v", c.Wallpaper)
	}
	if len(readWallpaperHistory(false)) != 0 || dev.uploads != 0 || dev.clears != 0 || dev.hash != 0 {
		t.Fatal("dry run touched history or device")
	}
	if _, err := readPreviousWallpaper(); err == nil {
		t.Fatal("dry run recorded a restore point")
	}
}

func TestRestorePreviousSelection(t *testing.T) {
	wpEnv(t)
	dev := &fakeTomTom{online: true}
	mustApply(t, dev, presetSel(presetA))
	mustApply(t, dev, presetSel(presetB))
	prev, err := readPreviousWallpaper()
	if err != nil || prev.Preset != presetA {
		t.Fatalf("restore point wrong: %v %+v", err, prev)
	}
	mustApply(t, dev, prev)
	c, _ := readConfig()
	if c.Wallpaper.Preset != presetA || dev.uploads != 3 {
		t.Fatalf("restore failed: %+v uploads=%d", c.Wallpaper, dev.uploads)
	}
}

func TestInvalidSelectionLeavesConfigUntouched(t *testing.T) {
	wpEnv(t)
	for _, w := range []WallpaperConfig{
		{Mode: "preset", Preset: "../../etc/passwd"},
		{Mode: "preset", Preset: "nope.jpg"},
		{Mode: "custom", CustomID: "missing-id-1234"},
		{Mode: "color", Color: "zzzzzz"},
		{Mode: "bogus"},
	} {
		if _, err := applyWallpaper(&fakeTomTom{online: true}, w, nil, wallpaperApplyOptions{}); err == nil {
			t.Fatalf("expected error for %+v", w)
		}
	}
	c, _ := readConfig()
	if c.Wallpaper.Mode != "color" {
		t.Fatalf("config changed by invalid request: %+v", c.Wallpaper)
	}
}

func TestTruncateRunesKeepsUTF8Valid(t *testing.T) {
	got := truncateRunes(strings.Repeat("é", 60), 48)
	if len([]rune(got)) != 48 || !strings.HasPrefix(got, "éé") {
		t.Fatalf("bad truncation: %q", got)
	}
}

func TestHTTPDryRunRestoreAndDeleteGuard(t *testing.T) {
	wpEnv(t)
	mux := http.NewServeMux()
	b := &Broker{}
	registerWallpaper(mux, b, "tok")
	srv := httptest.NewServer(mux)
	defer srv.Close()
	do := func(method, body string) (int, map[string]any) {
		req, _ := http.NewRequest(method, srv.URL+"/api/wallpaper", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer tok")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(res.Body).Decode(&out)
		return res.StatusCode, out
	}
	img := image.NewRGBA(image.Rect(0, 0, 32, 24))
	img.SetRGBA(3, 3, color.RGBA{9, 99, 199, 255})
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	b64 := base64.StdEncoding.EncodeToString(buf.Bytes())

	// dry run: preview but no history, config unchanged
	code, out := do("POST", `{"mode":"custom","image_base64":"`+b64+`","dry_run":true}`)
	if code != 200 || out["dry_run"] != true || out["active_preview"] == "" {
		t.Fatalf("dry run response: %d %v", code, out)
	}
	if len(out["history"].([]any)) != 0 {
		t.Fatal("dry run stored history")
	}
	// real apply
	code, out = do("POST", `{"mode":"custom","name":"n","image_base64":"`+b64+`"}`)
	if code != 200 {
		t.Fatalf("apply: %d %v", code, out)
	}
	id := out["config"].(map[string]any)["custom_id"].(string)
	// deleting the applied wallpaper is refused
	if code, _ = do("POST", `{"operation":"delete","delete_id":"`+id+`"}`); code != 409 {
		t.Fatalf("delete of applied wallpaper = %d, want 409", code)
	}
	// switch away, then delete succeeds
	do("POST", `{"mode":"color","color":"000000"}`)
	if code, _ = do("POST", `{"operation":"delete","delete_id":"`+id+`"}`); code != 200 {
		t.Fatalf("delete after switching = %d", code)
	}
	// unauthorised
	req, _ := http.NewRequest("GET", srv.URL+"/api/wallpaper", nil)
	if res, _ := http.DefaultClient.Do(req); res.StatusCode != 401 {
		t.Fatalf("unauthenticated GET = %d", res.StatusCode)
	}
}

func TestLegacyBlackOverridesNothing(t *testing.T) {
	wpEnv(t)
	dev := &fakeTomTom{online: true}
	mustApply(t, dev, presetSel(presetA))
	mustApply(t, dev, WallpaperConfig{Mode: "color", Color: "000000"})
	if dev.hash != 0 || dev.clears != 1 || len(dev.batches) != 0 || dev.resetCalls != 0 {
		t.Fatalf("legacy black must only clear the wallpaper: hash=%d clears=%d batches=%v resets=%d", dev.hash, dev.clears, dev.batches, dev.resetCalls)
	}
}

func TestColourOverridesAreRecordedAndExactlyRestored(t *testing.T) {
	wpEnv(t)
	dev := &fakeTomTom{online: true, themeBG: "123456", faceBG: "abcdef"}
	mustApply(t, dev, WallpaperConfig{Mode: "color", Color: "ff0000"})
	if dev.themeBG != "ff0000" || dev.faceBG != "ff0000" {
		t.Fatalf("override not applied: %s %s", dev.themeBG, dev.faceBG)
	}
	c, _ := readConfig()
	if c.Wallpaper.Overrides["theme.background"] != "123456" || c.Wallpaper.Overrides["face.background"] != "abcdef" {
		t.Fatalf("originals not recorded: %v", c.Wallpaper.Overrides)
	}
	// a second colour must not overwrite the recorded originals
	mustApply(t, dev, WallpaperConfig{Mode: "color", Color: "00ff00"})
	c, _ = readConfig()
	if c.Wallpaper.Overrides["theme.background"] != "123456" {
		t.Fatalf("originals overwritten: %v", c.Wallpaper.Overrides)
	}
	// moving to a preset gives back exactly the originals, nothing else
	mustApply(t, dev, presetSel(presetA))
	if dev.themeBG != "123456" || dev.faceBG != "abcdef" || dev.resetCalls != 0 {
		t.Fatalf("not restored exactly: theme=%s face=%s resets=%d", dev.themeBG, dev.faceBG, dev.resetCalls)
	}
	c, _ = readConfig()
	if len(c.Wallpaper.Overrides) != 0 {
		t.Fatalf("override record not cleared: %v", c.Wallpaper.Overrides)
	}
}

func TestPendingRestoreCompletesWhenDeviceReturns(t *testing.T) {
	wpEnv(t)
	dev := &fakeTomTom{online: true, themeBG: "123456", faceBG: "abcdef"}
	mustApply(t, dev, WallpaperConfig{Mode: "color", Color: "ff0000"})
	mustApply(t, &offlineTomTom{}, presetSel(presetA)) // chosen while unplugged
	c, _ := readConfig()
	if len(c.Wallpaper.Overrides) != 2 {
		t.Fatalf("record must persist while restore is pending: %v", c.Wallpaper.Overrides)
	}
	if pushed, err := syncWallpaper(dev); err != nil || !pushed {
		t.Fatalf("sync: %v %v", pushed, err)
	}
	if dev.themeBG != "123456" || dev.faceBG != "abcdef" || dev.hash == 0 {
		t.Fatalf("after sync theme=%s face=%s hash=%d", dev.themeBG, dev.faceBG, dev.hash)
	}
	c, _ = readConfig()
	if len(c.Wallpaper.Overrides) != 0 {
		t.Fatal("record not cleared after restore")
	}
}

type pickerTomTom struct {
	fakeTomTom
	options string
	result  string
	gallery []byte
}

func (p *pickerTomTom) wpGallery(data []byte) error {
	p.gallery = data
	return nil
}

func (p *pickerTomTom) call(cmd string) (string, error) {
	if err := validateCommand(cmd); err != nil {
		return "", err
	}
	switch {
	case strings.HasPrefix(cmd, "wallpaper-options "):
		p.options = strings.TrimPrefix(cmd, "wallpaper-options ")
	case strings.HasPrefix(cmd, "wallpaper-gallery 7 "):
		p.options = strings.TrimPrefix(cmd, "wallpaper-gallery 7 ")
	case strings.HasPrefix(cmd, "wallpaper-result "):
		p.result = cmd
	default:
		return p.fakeTomTom.call(cmd)
	}
	return "OK", nil
}

func TestDeviceWallpaperPicker(t *testing.T) {
	wpEnv(t)
	dev := &pickerTomTom{fakeTomTom: fakeTomTom{online: true}}
	for i := 0; i < 6; i++ {
		img := image.NewRGBA(image.Rect(0, 0, 4, 4))
		img.SetRGBA(0, 0, color.RGBA{R: byte(i), A: 255})
		var data bytes.Buffer
		if err := png.Encode(&data, img); err != nil {
			t.Fatal(err)
		}
		if _, err := addCustomWallpaperToHistory(strings.Repeat("…", 19), data.Bytes()); err != nil {
			t.Fatal(err)
		}
	}
	serviceWallpaperPicker(dev, `{"wallpaper_picker":true}`)
	fields := strings.Split(dev.options, ",")
	if len(fields) != 10 || !validWallpaperOptions(dev.options) {
		t.Fatalf("picker should receive five options with valid labels, got %q", dev.options)
	}
	if dev.gallery != nil {
		t.Fatal("legacy picker must receive only the list")
	}
	serviceWallpaperPicker(dev, `{"wallpaper_picker":true,"wallpaper_gallery":7}`)
	if len(dev.gallery) != 2+(4+maxCustomWallpapers)*wallpaperThumbSize ||
		dev.gallery[0]&0xfe != 0xfe || dev.gallery[1]&1 == 0 {
		t.Fatal("gallery must include all three presets, five recent images and their availability mask")
	}
	if !validWallpaperOptions(dev.options) {
		t.Fatal("gallery must keep the matching custom catalog")
	}
	for i, preset := range deviceWallpaperPresets {
		serviceWallpaperPicker(dev, fmt.Sprintf(`{"wallpaper_request":"%d","wallpaper_seq":%d}`, i+1, i+1))
		config, _ := readConfig()
		if config.Wallpaper.Preset != preset || !strings.HasPrefix(dev.result, fmt.Sprintf("wallpaper-result %d ", i+1)) {
			t.Fatalf("preset %d was not saved or acknowledged: %+v, %s", i+1, config.Wallpaper, dev.result)
		}
	}
	serviceWallpaperPicker(dev, fmt.Sprintf(`{"wallpaper_request":"%s","wallpaper_seq":4}`, fields[8]))
	config, _ := readConfig()
	if config.Wallpaper.CustomID != fields[8] || dev.uploads != 4 {
		t.Fatalf("expected older custom image to apply: %+v, uploads=%d", config.Wallpaper, dev.uploads)
	}
}

func TestRemotePCWallpaperCacheSurvivesChangingSelection(t *testing.T) {
	wpEnv(t)
	dev := &fakeTomTom{online: true}
	next := WallpaperConfig{Mode: "pc", RemotePC: true, DimPercent: 89, BlurLevel: 22}
	res, err := applyWallpaper(dev, next, nil, wallpaperApplyOptions{AllowPendingPC: true})
	if err != nil || res.Warning != "Waiting for PC wallpaper" || dev.uploads != 0 {
		t.Fatalf("waiting for the first PC image: %+v, %v", res, err)
	}
	first, err := resolveWallpaper(presetSel(presetA), nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := resolveWallpaper(presetSel(presetB), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := refreshRemotePCWallpaper(dev, first.PNG); err != nil || !bytes.Equal(dev.staged, first.RGB) {
		t.Fatalf("first PC wallpaper should apply immediately: %v", err)
	}
	mustApply(t, dev, presetSel(presetB))
	if err := refreshRemotePCWallpaper(dev, second.PNG); err != nil {
		t.Fatal(err)
	}
	next.PCRequestedAt = time.Now().UnixMilli()
	res, err = applyWallpaper(dev, next, nil, wallpaperApplyOptions{AllowPendingPC: true})
	if err != nil || res.DeviceApplied {
		t.Fatalf("expected to give the running companion a chance to send a fresh image: %+v, %v", res, err)
	}
	if pushed, err := syncWallpaper(dev); err != nil || pushed || !bytes.Equal(dev.staged, second.RGB) {
		t.Fatalf("cached wallpaper should wait for the fresh image request: pushed=%v, err=%v", pushed, err)
	}
	config, err := readConfig()
	if err != nil {
		t.Fatal(err)
	}
	config.Wallpaper.PCRequestedAt = time.Now().Add(-time.Minute).UnixMilli()
	if err := saveConfig(config); err != nil {
		t.Fatal(err)
	}
	if pushed, err := syncWallpaper(dev); err != nil || !pushed || !bytes.Equal(dev.staged, first.RGB) {
		t.Fatalf("after the request expires, the saved image should apply: pushed=%v, err=%v", pushed, err)
	}
	if config.Wallpaper.DimPercent != 89 || config.Wallpaper.BlurLevel != 22 {
		t.Fatal("PC selection should restore the saved image and preserve style")
	}
	if err := refreshRemotePCWallpaper(dev, second.PNG); err != nil || !bytes.Equal(dev.staged, second.RGB) {
		t.Fatalf("new desktop image should replace the cached one: %v", err)
	}
}

func TestColourRefusedWhenOriginalsUnreadable(t *testing.T) {
	wpEnv(t)
	dev := &fakeTomTom{online: true}
	dev2 := &noGetTomTom{fakeTomTom: dev}
	res := mustApply(t, dev2, WallpaperConfig{Mode: "color", Color: "ff0000"})
	if res.DeviceApplied || res.Warning == "" || len(dev.batches) != 0 {
		t.Fatalf("must not override blindly: %+v batches=%v", res, dev.batches)
	}
}

type noGetTomTom struct{ *fakeTomTom }

func (n *noGetTomTom) call(cmd string) (string, error) {
	if cmd == "theme-get" || cmd == "face-get" {
		return "", errors.New("unsupported")
	}
	return n.fakeTomTom.call(cmd)
}
