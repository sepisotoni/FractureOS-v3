package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const version = "0.1.22.5"

//go:embed ui.html
var page string

type Config struct {
	DeveloperMode        bool               `json:"developer_mode,omitempty"`
	RawUSBVendor         uint16             `json:"raw_usb_vendor,omitempty"`
	RawUSBProduct        uint16             `json:"raw_usb_product,omitempty"`
	ConnectionMode       string             `json:"connection_mode,omitempty"`
	LyricsEnabled        bool               `json:"lyrics_enabled"`
	WindowsTemperature   bool               `json:"windows_temperature"`
	Device               string             `json:"device"`
	Hub                  string             `json:"hub"`
	Listen               string             `json:"listen"`
	Token                string             `json:"token"`
	Fingerprint          string             `json:"fingerprint"`
	HubMetrics           bool               `json:"hub_metrics"`
	MetricsDisk          string             `json:"metrics_disk"`
	MetricsInterface     string             `json:"metrics_interface"`
	MediaEnabled         bool               `json:"media_enabled"`
	MediaStatus          bool               `json:"media_status"`
	WindowsNotifications bool               `json:"windows_notifications"`
	WindowsAudioEndpoint string             `json:"windows_audio_endpoint,omitempty"`
	MirrorCloseAction    string             `json:"mirror_close_action,omitempty"`
	Audio                AudioConfig        `json:"audio"`
	Weather              WeatherConfig      `json:"weather"`
	Agenda               AgendaConfig       `json:"agenda"`
	Notifications        NotificationConfig `json:"notifications"`
	Wallpaper            WallpaperConfig    `json:"wallpaper"`
}

func effectiveConnectionMode(c Config) string {
	if c.ConnectionMode == "direct" {
		return "direct"
	}
	if c.ConnectionMode == "hub" {
		return "hub"
	}
	if runtime.GOOS == "windows" && (c.Hub == "" || strings.HasPrefix(c.Hub, "https://127.0.0.1:")) {
		return "direct"
	}
	return "hub"
}

func configureDirectConnection(c *Config) {
	listen := "127.0.0.1:47831"
	if hub, err := url.Parse(c.Hub); err == nil && hub.Scheme == "https" && hub.Hostname() == "127.0.0.1" && hub.User == nil && hub.Path == "" && hub.RawQuery == "" && hub.Fragment == "" {
		if port, err := strconv.Atoi(hub.Port()); err == nil && port > 0 && port <= 65535 {
			listen = net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
		}
	}
	c.Listen, c.Hub = listen, "https://"+listen
}

func configDir() string {
	p, err := os.UserConfigDir()
	if err != nil {
		fatal(err)
	}
	if executableRole == "hub" {
		return filepath.Join(p, "fracture-v3-hub")
	}
	return filepath.Join(p, "fracture-v3")
}
func readConfig() (Config, error) {
	c := Config{Device: "192.168.101.115", Hub: "https://127.0.0.1:47831", Listen: "127.0.0.1:47831", Weather: defaultWeather(), Agenda: defaultAgenda(), LyricsEnabled: true, Audio: defaultAudioConfig(), Wallpaper: defaultWallpaper()}
	if executableRole == "hub" {
		c.ConnectionMode = "hub"
		c.Listen = "127.0.0.1:47841"
		c.Hub = "https://" + c.Listen
	}
	b, e := readConfigFile(filepath.Join(configDir(), "config.json"))
	if errors.Is(e, os.ErrNotExist) {
		return c, nil
	}
	if e != nil {
		return c, e
	}
	e = json.Unmarshal(b, &c)
	if e == nil {
		if c.Audio.Source == "" {
			c.Audio = defaultAudioConfig()
		} else if c.Audio.Volume == 0 {
			c.Audio.Volume = defaultAudioConfig().Volume
		}
		if c.Agenda.MaxEvents == 0 {
			c.Agenda.MaxEvents = defaultAgenda().MaxEvents
		}
		if c.Wallpaper.Mode == "" {
			c.Wallpaper = defaultWallpaper()
		}
	}
	return c, e
}

var configWriteMu sync.Mutex

func saveConfig(c Config) error {
	configWriteMu.Lock()
	defer configWriteMu.Unlock()
	return writeConfig(c)
}

func updateConfig(change func(*Config)) (Config, error) {
	configWriteMu.Lock()
	defer configWriteMu.Unlock()
	c, err := readConfig()
	if err != nil {
		return c, err
	}
	change(&c)
	return c, writeConfig(c)
}

func writeConfig(c Config) error {
	if len(c.WindowsAudioEndpoint) > 512 || strings.ContainsRune(c.WindowsAudioEndpoint, 0) {
		return errors.New("invalid Windows audio output")
	}
	if c.MirrorCloseAction != "" && c.MirrorCloseAction != "keep" && c.MirrorCloseAction != "stop" {
		return errors.New("invalid screen forwarding close preference")
	}
	if c.ConnectionMode != "" && c.ConnectionMode != "hub" && c.ConnectionMode != "direct" {
		return errors.New("connection mode must be direct or hub")
	}
	if e := validateIntegrations(c.Weather, c.Notifications); e != nil {
		return e
	}
	if e := validateAgenda(c.Agenda); e != nil {
		return e
	}
	if e := validateAudio(c.Audio); e != nil {
		return e
	}
	if c.MetricsDisk != "" && (!filepath.IsAbs(c.MetricsDisk) || len(c.MetricsDisk) > 512) {
		return errors.New("metrics disk must be an absolute mount path")
	}
	if len(c.MetricsInterface) > 32 || (c.MetricsInterface != "" && !regexp.MustCompile(`^[a-zA-Z0-9_.:-]+$`).MatchString(c.MetricsInterface)) {
		return errors.New("invalid network interface")
	}
	if net.ParseIP(c.Device) == nil {
		return errors.New("device must be an IP address")
	}
	if !strings.HasPrefix(c.Hub, "https://") {
		return errors.New("hub requires https://")
	}
	if _, _, e := net.SplitHostPort(c.Listen); e != nil {
		return e
	}
	if c.Fingerprint != "" {
		b, e := hex.DecodeString(c.Fingerprint)
		if e != nil || len(b) != 32 {
			return errors.New("fingerprint must be 64 hex characters")
		}
	}
	if e := os.MkdirAll(configDir(), 0700); e != nil {
		return e
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	path := filepath.Join(configDir(), "config.json")
	tmp, e := os.CreateTemp(configDir(), "settings-*.tmp")
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	if _, e = tmp.Write(b); e != nil {
		tmp.Close()
		return e
	}
	if e = tmp.Sync(); e != nil {
		tmp.Close()
		return e
	}
	if e = tmp.Close(); e != nil {
		return e
	}
	return replaceFile(tmp.Name(), path)
}
func randomToken() (string, error) {
	b := make([]byte, 32)
	_, e := rand.Read(b)
	return hex.EncodeToString(b), e
}
func fatal(e error) { fmt.Fprintln(os.Stderr, "FractureOS:", e); os.Exit(1) }
func validateCommand(cmd string) error {
	a := strings.Fields(cmd)
	if len(a) == 0 || len(cmd) > 550 || (len(cmd) > 240 && a[0] != "notice-push" && a[0] != "wallpaper-options" && a[0] != "wallpaper-gallery") {
		return errors.New("invalid command")
	}
	n := func(i, lo, hi int) bool {
		if i >= len(a) {
			return false
		}
		v, e := strconv.Atoi(a[i])
		return e == nil && v >= lo && v <= hi
	}
	switch a[0] {
	case "forecast-reload", "weather-clear", "media-clear", "lyrics-clear", "audio-stop", "status", "face-get", "face-reset", "theme-get", "theme-reset", "agenda-clear":
		if len(a) == 1 {
			return nil
		}
	case "agenda-remind":
		if len(a) == 3 && len(a[1]) == 16 && mediaTextValid(a[2]) {
			id, idErr := hex.DecodeString(a[1])
			title, _ := hex.DecodeString(a[2])
			if idErr == nil && len(id) == 8 && len(title) > 0 && len(title) <= 48 {
				return nil
			}
		}
	case "clock-format":
		if len(a) == 2 && (a[1] == "0" || a[1] == "12" || a[1] == "24") {
			return nil
		}
	case "mute", "dynamic-brightness", "wallpaper-contrast":
		if len(a) == 2 && n(1, 0, 1) {
			return nil
		}
	case "quiet-hours":
		if len(a) == 2 {
			parts := strings.Split(a[1], ",")
			if len(parts) == 4 || len(parts) == 5 {
				var values [5]int
				if settingNumbers(a[1], values[:len(parts)]) {
					mode, start, end, level, action := values[0], values[1], values[2], values[3], values[4]
					if mode <= 2 && start < 1440 && end < 1440 && start != end && level >= 1 && level <= 100 &&
						(len(parts) == 4 || (action >= 1 && action <= 2 && (mode == 0 || mode == action))) {
						return nil
					}
				}
			}
		}
	case "weather-warning":
		if len(a) == 2 {
			var reason, ahead int
			if count, err := fmt.Sscanf(a[1], "%d,%d", &reason, &ahead); count == 2 && err == nil && reason >= 0 && reason <= 6 && ahead >= 0 && ahead <= 1 && fmt.Sprintf("%d,%d", reason, ahead) == a[1] {
				return nil
			}
		}
	case "agenda-item":
		if len(a) == 2 && len(cmd) <= 240 {
			parts := strings.Split(a[1], ",")
			if len(parts) == 4 && nAgendaIndex(parts[0]) && mediaTextValid(parts[1]) && mediaTextValid(parts[2]) && mediaTextValid(parts[3]) {
				timeText, _ := hex.DecodeString(parts[1])
				title, _ := hex.DecodeString(parts[2])
				location, _ := hex.DecodeString(parts[3])
				if len(timeText) > 0 && len(timeText) <= 11 && len(title) > 0 && len(title) <= 48 && len(location) <= 32 {
					return nil
				}
			}
		}
	case "audio-start":
		if (len(a) == 2 || len(a) == 3 && a[2] == "raw") && regexp.MustCompile(`^[a-f0-9]{32}$`).MatchString(a[1]) {
			return nil
		}
	case "face", "theme", "theme-save":
		if len(a) == 2 && len(a[1]) <= 31 && regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`).MatchString(a[1]) {
			return nil
		}
	case "face-set", "theme-set":
		if len(a) == 3 && regexp.MustCompile(`^[a-z][a-z0-9_]*$`).MatchString(a[1]) && regexp.MustCompile(`^[a-z0-9,._-]+$`).MatchString(a[2]) && !strings.Contains(a[2], "..") {
			return nil
		}
	case "face-layout":
		if len(a) == 3 && faceIDPattern.MatchString(a[1]) && validFaceLayout(a[2]) {
			return nil
		}
	case "hub-settings":
		if len(a) == 2 && validHubSettings(a[1]) {
			return nil
		}
	case "ui-timeout":
		if len(a) == 3 && ((a[1] == "menu" && n(2, 0, 600)) || (a[1] == "notification" && n(2, 1, 120))) {
			return nil
		}
	case "notice-text":
		if len(a) == 3 && (a[1] == "app" || a[1] == "title" || a[1] == "body") && mediaTextValid(a[2]) {
			return nil
		}
	case "notice-push":
		if len(a) == 3 && validNoticePush(a[1], a[2]) {
			return nil
		}
	case "notice-art":
		if (len(a) == 2 && (a[1] == "load" || a[1] == "clear")) ||
			(len(a) == 3 && a[1] == "load" && validNoticeID(a[2])) {
			return nil
		}
		if len(a) == 3 && a[1] == "store" && len(a[2]) == 33 && a[2][16] == ',' &&
			validNoticeID(a[2][:16]) && validNoticeID(a[2][17:]) {
			return nil
		}
	case "notice-show":
		if (len(a) == 2 || len(a) == 3 && validNoticeID(a[2])) && n(1, 0, 120) {
			return nil
		}
	case "media-lyrics":
		if len(a) == 3 && (a[1] == "previous" || a[1] == "current" || a[1] == "next" || a[1] == "message") && mediaTextValid(a[2]) {
			return nil
		}
	case "lyrics-state":
		if len(a) == 2 && n(1, 0, 1) {
			return nil
		}
	case "media-text":
		if len(a) == 3 && (a[1] == "title" || a[1] == "artist" || a[1] == "message") && mediaTextValid(a[2]) {
			return nil
		}
	case "notice":
		if len(a) == 2 && mediaTextValid(a[1]) {
			return nil
		}
	case "lyrics-begin":
		if len(a) == 2 && regexp.MustCompile(`^(?:[1-9]|1[0-2]),[0-9]{1,10}$`).MatchString(a[1]) {
			return nil
		}
	case "preview-asset":
		if len(a) == 3 && (a[1] == "atlas" || a[1] == "font" || a[1] == "notice") && n(2, 0, 170000) {
			return nil
		}
	case "lyrics-line":
		if len(a) == 3 && n(1, 0, 86400000) && mediaTextValid(a[2]) {
			return nil
		}
	case "lyrics-commit", "home-state":
		if len(a) == 1 {
			return nil
		}
	case "media-clock":
		if len(a) == 2 {
			var at int64
			var playing int
			if count, e := fmt.Sscanf(a[1], "%d,%d", &at, &playing); e == nil && count == 2 && at >= 0 && at <= 86400000 && (playing == 0 || playing == 1) && fmt.Sprintf("%d,%d", at, playing) == a[1] {
				return nil
			}
		}
	case "stats-bundle":
		if len(a) == 3 && (a[2] == "hub" || a[2] == "pc") {
			var cpu, ram, temp, down, up int
			if count, e := fmt.Sscanf(a[1], "%d,%d,%d,%d,%d", &cpu, &ram, &temp, &down, &up); e == nil && count == 5 && cpu >= 0 && cpu <= 100 && ram >= 0 && ram <= 100 && temp >= -1000 && temp <= 1500 && down >= -1 && up >= -1 && fmt.Sprintf("%d,%d,%d,%d,%d", cpu, ram, temp, down, up) == a[1] {
				return nil
			}
		}
	case "media-state":
		if len(a) == 2 && regexp.MustCompile(`^[0-9,-]{1,80}$`).MatchString(a[1]) {
			return nil
		}
	case "media-art":
		if len(a) == 2 && (a[1] == "load" || a[1] == "clear") {
			return nil
		}
	case "wallpaper":
		if len(a) == 2 && (a[1] == "load" || a[1] == "clear") {
			return nil
		}
	case "wallpaper-options":
		if len(a) == 2 && validWallpaperOptions(a[1]) {
			return nil
		}
	case "wallpaper-gallery":
		if len(a) == 3 && validWallpaperResult(a[1], "-") && validWallpaperOptions(a[2]) {
			return nil
		}
	case "mirror-start":
		if (len(a) == 2 || len(a) == 3 && (a[2] == "ack" || a[2] == "rgb332" || a[2] == "raw" || a[2] == "raw-ack" || a[2] == "raw-rgb332")) && validMirrorSecret(a[1]) {
			return nil
		}
	case "wallpaper-result":
		if len(a) == 3 && validWallpaperResult(a[1], a[2]) {
			return nil
		}
	case "wallpaper-style":
		if len(a) == 2 {
			var d, bl int
			if count, e := fmt.Sscanf(a[1], "%d,%d", &d, &bl); e == nil && count == 2 && d >= 20 && d <= 120 && bl >= 0 && bl <= 100 && fmt.Sprintf("%d,%d", d, bl) == a[1] {
				return nil
			}
		}
	case "notice-chime":
		if len(a) == 1 {
			return nil
		}
	case "media-ack":
		if len(a) == 2 {
			if _, e := strconv.ParseUint(a[1], 10, 32); e == nil {
				return nil
			}
		}
	case "weather-state":
		if len(a) == 2 {
			var code, temp, unusual int
			if count, e := fmt.Sscanf(a[1], "%d,%d,%d", &code, &temp, &unusual); e == nil && count == 3 && code >= 0 && code <= 99 && temp >= -1000 && temp <= 700 && (unusual == 0 || unusual == 1) && fmt.Sprintf("%d,%d,%d", code, temp, unusual) == a[1] {
				return nil
			}
		}
	case "feature":
		if len(a) == 3 && n(2, 0, 2) {
			switch a[1] {
			case "weather", "appearance":
				return nil
			case "telemetry", "media", "notifications":
				if n(2, 0, 1) {
					return nil
				}
			}
		}
	case "link", "hold-indicator":
		if len(a) == 2 && n(1, 0, 1) {
			return nil
		}
	case "stopwatch":
		if len(a) == 2 && (a[1] == "toggle" || a[1] == "reset" || a[1] == "lap") {
			return nil
		}
	case "profile":
		if len(a) == 2 && (a[1] == "minimal" || a[1] == "desk" || a[1] == "bedside") {
			return nil
		}
	case "brightness":
		if len(a) == 2 && n(1, 1, 100) {
			return nil
		}
	case "offset":
		if len(a) == 2 && n(1, -720, 840) {
			return nil
		}
	case "timer":
		if len(a) == 2 && n(1, 0, 86400) {
			return nil
		}
	case "alarm":
		if len(a) == 2 && a[1] == "off" {
			return nil
		}
		if len(a) == 3 && n(1, 0, 23) && n(2, 0, 59) {
			return nil
		}
	case "stats-temp":
		if (len(a) == 2 || (len(a) == 3 && (a[2] == "hub" || a[2] == "pc"))) && n(1, -1000, 1500) {
			return nil
		}
	case "stats-extra":
		if len(a) == 3 && n(1, -1, 100) && regexp.MustCompile(`^-?[0-9]{1,10},-?[0-9]{1,10}$`).MatchString(a[2]) {
			return nil
		}
	case "stats":
		if len(a) == 3 && n(1, 0, 100) && n(2, 0, 100) {
			return nil
		}
	case "time":
		if len(a) == 2 && n(1, 1700000000, 2147483647) {
			return nil
		}
	case "event":
		if len(a) == 2 {
			for _, v := range []string{"tap", "double", "hold", "power", "long", "home", "back"} {
				if a[1] == v {
					return nil
				}
			}
		}
	}
	return errors.New("unsupported command or invalid value")
}
func identity(c *Config) error {
	if e := os.MkdirAll(configDir(), 0700); e != nil {
		return e
	}
	certPath := filepath.Join(configDir(), "hub.crt")
	keyPath := filepath.Join(configDir(), "hub.key")
	if _, e := os.Stat(certPath); errors.Is(e, os.ErrNotExist) {
		pub, priv, e := ed25519.GenerateKey(rand.Reader)
		if e != nil {
			return e
		}
		serial, e := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
		if e != nil {
			return e
		}
		tmpl := x509.Certificate{SerialNumber: serial, Subject: pkix.Name{CommonName: "FractureOS local hub"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(5, 0, 0), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}, DNSNames: []string{"localhost"}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1")}}
		der, e := x509.CreateCertificate(rand.Reader, &tmpl, &tmpl, pub, priv)
		if e != nil {
			return e
		}
		key, e := x509.MarshalPKCS8PrivateKey(priv)
		if e != nil {
			return e
		}
		if e = os.WriteFile(keyPath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key}), 0600); e != nil {
			return e
		}
		if e = os.WriteFile(certPath, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0600); e != nil {
			return e
		}
	}
	b, e := os.ReadFile(certPath)
	if e != nil {
		return e
	}
	block, _ := pem.Decode(b)
	if block == nil {
		return errors.New("invalid hub certificate")
	}
	sum := sha256.Sum256(block.Bytes)
	c.Fingerprint = hex.EncodeToString(sum[:])
	if c.Token == "" {
		c.Token, e = randomToken()
		if e != nil {
			return e
		}
	}
	return saveConfig(*c)
}
func hubCall(c Config, cmd string) (string, error) {
	return hubCallContext(context.Background(), c, cmd)
}
func hubCallContext(ctx context.Context, c Config, cmd string) (string, error) {
	if e := validateCommand(cmd); e != nil {
		return "", e
	}
	return hubRequestContext(ctx, c, "/api/command", map[string]string{"command": cmd})
}
func hubRequest(c Config, path string, payload any) (string, error) {
	return hubRequestContext(context.Background(), c, path, payload)
}
func hubRequestContext(ctx context.Context, c Config, path string, payload any) (string, error) {
	transport, e := sharedHubTransport(c)
	if e != nil {
		return "", e
	}
	requestTimeout := 12 * time.Second
	if path != "/api/command" {
		requestTimeout = 35 * time.Second
	}
	client := http.Client{Transport: transport, Timeout: requestTimeout, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return errors.New("hub redirects refused") }}
	body, _ := json.Marshal(payload)
	req, e := http.NewRequestWithContext(ctx, "POST", strings.TrimRight(c.Hub, "/")+path, bytes.NewReader(body))
	if e != nil {
		return "", e
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")
	res, e := client.Do(req)
	if e != nil {
		return "", e
	}
	defer res.Body.Close()
	limit := int64(8192)
	if path == "/api/preview" {
		limit = 384 * 1024
	} else if path == "/api/wallpaper" {
		limit = 4 * 1024 * 1024
	} else if path == "/api/integrations" {
		limit = integrationSettingsMaxBody
	}
	data, e := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if len(data) > int(limit) {
		return "", errors.New("hub response exceeds limit")
	}
	if e != nil {
		return "", e
	}
	if res.StatusCode == 404 && strings.Contains(string(data), "404 page not found") {
		// Go's mux 404 body: the hub is running a build that predates this endpoint.
		return "", fmt.Errorf("the connected hub is older than this app and does not support %s - install the matching hub or switch to Direct USB", path)
	}
	if res.StatusCode != 200 {
		return "", fmt.Errorf("hub: %s", strings.TrimSpace(string(data)))
	}
	return strings.TrimSpace(string(data)), nil
}

func hubTransport(c Config) (*http.Transport, error) {
	if !strings.HasPrefix(c.Hub, "https://") {
		return nil, errors.New("hub requires https://")
	}
	if c.Token == "" || c.Fingerprint == "" {
		return nil, errors.New("configure hub token and certificate fingerprint in Settings")
	}
	transport := &http.Transport{TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS13, InsecureSkipVerify: true, VerifyConnection: func(cs tls.ConnectionState) error {
		if len(cs.PeerCertificates) == 0 {
			return errors.New("no server certificate")
		}
		sum := sha256.Sum256(cs.PeerCertificates[0].Raw)
		expected, err := hex.DecodeString(c.Fingerprint)
		if err != nil || subtle.ConstantTimeCompare(sum[:], expected) != 1 {
			return errors.New("hub certificate fingerprint mismatch")
		}
		cert := cs.PeerCertificates[0]
		if time.Now().Before(cert.NotBefore) || time.Now().After(cert.NotAfter) {
			return errors.New("hub certificate expired or not yet valid")
		}
		return nil
	}}}
	return transport, nil
}

type mirrorSession struct {
	cancel   context.CancelFunc
	done     chan struct{}
	replaced atomic.Bool
}

type Broker struct {
	ctx            context.Context
	mu             sync.Mutex
	audioMu        sync.Mutex
	audioActive    bool
	deviceUpdating atomic.Bool
	device         string
	// Experimental transport, fixed at broker construction; nil uses Ethernet.
	rawUSB             *rawUSBSession
	rawUSBCommandPort  uint16
	rawUSBFilePort     uint16
	rawUSBAudioPort    uint16
	rawUSBMirrorPort   uint16
	noticePush         atomic.Bool
	noticeIconCache    atomic.Bool
	mirrorSessionMu    sync.Mutex
	mirrorSession      *mirrorSession
	mirrorStats        mirrorMeter
	cached             string
	cachedAt           time.Time
	temperaturePCUntil time.Time
	mediaMu            sync.Mutex
	mediaLatest        lyricsSession
	mediaReceived      time.Time
	providedLyrics     *lyricsRecord
}

func (b *Broker) beginMirror(parent context.Context, override bool) (context.Context, *mirrorSession, func(), error) {
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	for {
		b.mirrorSessionMu.Lock()
		if b.deviceUpdating.Load() {
			b.mirrorSessionMu.Unlock()
			return nil, nil, nil, errors.New("TomTom update in progress")
		}
		active := b.mirrorSession
		if active == nil {
			ctx, cancel := context.WithCancel(parent)
			session := &mirrorSession{cancel: cancel, done: make(chan struct{})}
			b.mirrorSession = session
			b.mirrorSessionMu.Unlock()
			var once sync.Once
			release := func() {
				once.Do(func() {
					cancel()
					b.mirrorSessionMu.Lock()
					if b.mirrorSession == session {
						b.mirrorSession = nil
						close(session.done)
					}
					b.mirrorSessionMu.Unlock()
				})
			}
			return ctx, session, release, nil
		}
		if !override {
			b.mirrorSessionMu.Unlock()
			return nil, nil, nil, errors.New("another mirror stream is active")
		}
		active.replaced.Store(true)
		active.cancel()
		done := active.done
		b.mirrorSessionMu.Unlock()
		select {
		case <-done:
		case <-parent.Done():
			return nil, nil, nil, parent.Err()
		case <-timer.C:
			return nil, nil, nil, errors.New("the active screen share did not stop in time")
		}
	}
}

func (b *Broker) context() context.Context {
	if b.ctx == nil {
		return context.Background()
	}
	return b.ctx
}

func (b *Broker) call(cmd string) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if cmd == "status" && time.Since(b.cachedAt) < time.Second {
		return b.cached, nil
	}
	if strings.HasPrefix(cmd, "stats-temp ") && strings.HasSuffix(cmd, " hub") && time.Now().Before(b.temperaturePCUntil) {
		return "OK", nil
	}
	if strings.HasPrefix(cmd, "stats-bundle ") && strings.HasSuffix(cmd, " hub") && time.Now().Before(b.temperaturePCUntil) {
		parts := strings.Split(strings.Fields(cmd)[1], ",")
		parts[2] = "-1000"
		cmd = "stats-bundle " + strings.Join(parts, ",") + " hub"
	}
	if strings.HasPrefix(cmd, "weather-state ") {
		conf, err := readConfig()
		if err != nil {
			return "", err
		}
		if !conf.Weather.Enabled {
			return "OK disabled", nil
		}
	}
	out, e := b.deviceCommands([]string{cmd}, nil)
	if e == nil && strings.HasPrefix(cmd, "stats-temp ") && strings.HasSuffix(cmd, " pc") {
		b.temperaturePCUntil = time.Now().Add(8 * time.Second)
	}
	if e == nil && cmd == "status" {
		b.cacheStatus(out)
	} else if cmd != "stats" && !strings.HasPrefix(cmd, "stats ") {
		b.cachedAt = time.Time{}
	}
	return out, e
}

func (b *Broker) cacheStatus(raw string) {
	b.noticePush.Store(strings.Contains(raw, `"notice_push":true`))
	b.noticeIconCache.Store(strings.Contains(raw, `"notice_icon_cache":true`))
	b.cached = raw
	b.cachedAt = time.Now()
}

func (b *Broker) heartbeat() (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	out, err := b.deviceCommands([]string{"link 1", "status"}, nil)
	if err != nil {
		b.cachedAt = time.Time{}
		return "", err
	}
	status := strings.TrimSpace(strings.TrimPrefix(out, "OK\n"))
	if !json.Valid([]byte(status)) {
		b.cachedAt = time.Time{}
		return "", errors.New("invalid device status")
	}
	b.cacheStatus(status)
	return status, nil
}

func (b *Broker) batch(commands []string) error {
	return b.batchWithMediaClock(commands, nil)
}

func (b *Broker) batchWithMediaClock(commands []string, clock *mediaClockSample) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, err := b.deviceCommands(commands, clock)
	b.cachedAt = time.Time{}
	return err
}
func serve() error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	return serveWithContext(ctx, true)
}

func serveWithContext(ctx context.Context, startAudio bool) error {
	return serveWithRawUSBContext(ctx, startAudio, nil)
}

// A non-nil raw session is an experimental, explicitly selected transport.
// The regular hub continues to use the existing network connection.
func serveWithRawUSBContext(parent context.Context, startAudio bool, raw *rawUSBSession) error {
	return serveWithRawUSBPort(parent, startAudio, raw, 0)
}

func serveWithRawUSBPort(parent context.Context, startAudio bool, raw *rawUSBSession, commandPort uint16) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	c, e := readConfig()
	if e != nil {
		return e
	}
	if e = identity(&c); e != nil {
		return e
	}
	b := &Broker{device: c.Device, ctx: ctx, rawUSB: raw, rawUSBCommandPort: commandPort}
	mux := newHubMux(b, c.Token)
	srv := &http.Server{Addr: c.Listen, Handler: mux, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 45 * time.Second, IdleTimeout: 30 * time.Second, TLSConfig: &tls.Config{MinVersion: tls.VersionTLS13}}
	go func() {
		<-ctx.Done()
		shutdown, cancelShutdown := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancelShutdown()
		if err := srv.Shutdown(shutdown); err != nil {
			_ = srv.Close()
		}
	}()
	background := newBackgroundSet(ctx)
	defer background.stop()
	background.run(func(c context.Context) { hubBackground(c, b) })
	background.run(func(c context.Context) { weatherSupervisor(c, b) })
	background.run(func(c context.Context) { agendaSupervisor(c, b) })
	background.run(func(c context.Context) { lyricsSupervisor(c, b) })
	background.run(func(c context.Context) { wallpaperSupervisor(c, b) })
	if startAudio {
		background.run(func(c context.Context) { audioSupervisor(c, b, runtime.GOOS) })
	}
	log.Printf("FractureOS hub %s listening on https://%s; device %s", version, c.Listen, c.Device)
	e = srv.ListenAndServeTLS(filepath.Join(configDir(), "hub.crt"), filepath.Join(configDir(), "hub.key"))
	if errors.Is(e, http.ErrServerClosed) {
		return nil
	}
	return e
}

// Each enabled collector is a separate process; cancellation always reaps it.
func launchMetrics(ctx context.Context) (*exec.Cmd, context.CancelFunc, <-chan error, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, nil, nil, err
	}
	child, cancel := context.WithCancel(ctx)
	cmd := exec.CommandContext(child, exe, "metrics-worker")
	cmd.Stderr = os.Stderr
	if err = startWorker(cmd); err != nil {
		cancel()
		return nil, nil, nil, err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	return cmd, cancel, done, nil
}

// newHubMux builds the authenticated hub API. It is separate from the server
// so route behaviour can be tested without binding the real listener.
func newHubMux(b *Broker, token string) *http.ServeMux {
	mux := http.NewServeMux()
	registerIntegrations(mux, b, token)
	registerLyrics(mux, b, token)
	registerForecast(mux, b, token)
	registerAgenda(mux, b, token)
	registerPreview(mux, b, token)
	registerAudio(mux, b, token)
	registerWallpaper(mux, b, token)
	registerMirror(mux, b, token)
	registerDeviceUpdate(mux, b, token)
	mux.HandleFunc("/api/media", func(w http.ResponseWriter, r *http.Request) {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			http.Error(w, "unauthorized", 401)
			return
		}
		mediaAPI(b, w, r)
	})
	mux.HandleFunc("/api/command", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			http.Error(w, "unauthorized", 401)
			return
		}
		if r.Method != "POST" {
			http.Error(w, "POST required", 405)
			return
		}
		var q struct {
			Command string `json:"command"`
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1024)
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if e := dec.Decode(&q); e != nil {
			http.Error(w, "invalid request", 400)
			return
		}
		if e := validateCommand(q.Command); e != nil {
			http.Error(w, e.Error(), 400)
			return
		}
		out, e := b.call(q.Command)
		if e != nil {
			http.Error(w, e.Error(), 502)
			return
		}
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprintln(w, out)
	})
	return mux
}

// syncDeviceTime pushes the host clock to the TomTom ("time <unix>").
func syncDeviceTime(b *Broker) error {
	_, err := b.call(fmt.Sprintf("time %d", time.Now().Unix()))
	return err
}
func hubBackground(ctx context.Context, b *Broker) {
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	var worker *exec.Cmd
	var cancel context.CancelFunc
	var done <-chan error
	lastSync := time.Time{}
	statusFailure := time.Time{}
	spawn := newSpawnBackoff("metrics-worker")
	stopWorker := func() {
		if worker != nil {
			cancel()
			<-done
			worker = nil
			done = nil
		}
	}
	defer stopWorker()
	for {
		select {
		case <-ctx.Done():
			return
		case err := <-done:
			cancel()
			worker = nil
			done = nil
			spawn.exited(time.Now(), err)
		case <-ticker.C:
			c, err := readConfig()
			if err != nil {
				stopWorker()
				continue
			}
			if time.Since(lastSync) > 5*time.Minute {
				if err = syncDeviceTime(b); err == nil {
					lastSync = time.Now()
				}
			}
			status, err := b.heartbeat()
			if err == nil {
				serviceWallpaperPicker(b, status)
				serviceHubSettings(b, status)
			}
			if !c.HubMetrics {
				stopWorker()
				continue
			}
			if err != nil {
				if statusFailure.IsZero() {
					statusFailure = time.Now()
				}
				if time.Since(statusFailure) > 5*time.Second {
					stopWorker()
				}
				continue
			}
			statusFailure = time.Time{}
			if strings.Contains(status, `"telemetry":0`) || (!strings.Contains(status, `"profile":"desk"`) || !strings.Contains(status, `"menu":0`)) {
				stopWorker()
				continue
			}
			if worker == nil && spawn.allowed(time.Now()) {
				var launchErr error
				worker, cancel, done, launchErr = launchMetrics(ctx)
				if launchErr != nil {
					spawn.failed(time.Now(), launchErr)
				} else {
					spawn.started(time.Now())
				}
			}
		}
	}
}

// newSettingsMux builds the local, session-authenticated settings UI API.
func newSettingsMux(token string, touch func()) *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.URL.Path == "/favicon.ico" {
			w.Header().Set("Content-Type", "image/x-icon")
			_, _ = w.Write(brandICO)
			return
		}
		if r.URL.Path == "/fracture.svg" {
			w.Header().Set("Content-Type", "image/svg+xml")
			_, _ = w.Write(brandSVG)
			return
		}
		if r.URL.Path == "/addons" && r.Method == "GET" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; form-action 'none'; base-uri 'none'")
			fmt.Fprint(w, addonPage)
			return
		}
		if r.URL.Path == "/" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, page)
			return
		}
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Fracture-Session")), []byte(token)) != 1 {
			http.Error(w, "unauthorized", 401)
			return
		}
		touch()
		c, e := readConfig()
		if e != nil {
			http.Error(w, e.Error(), 500)
			return
		}
		switch r.URL.Path {
		case "/addons/api":
			addonAPIRoute(w, r, c)
		case "/addons/example":
			if r.Method != "GET" {
				http.Error(w, "GET required", http.StatusMethodNotAllowed)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Content-Disposition", `attachment; filename="reading-timer.fracture-addon.json"`)
			_ = json.NewEncoder(w).Encode(exampleAddon)
		case "/changelog":
			if r.Method != "GET" {
				http.Error(w, "GET required", 405)
				return
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			if e = json.NewEncoder(w).Encode(releaseNotes); e != nil {
				http.Error(w, "could not encode changelog", 500)
			}
		case "/tomtom-beta":
			if r.Method != http.MethodPost {
				http.Error(w, "POST required", 405)
				return
			}
			var q struct {
				Operation string `json:"operation"`
				Version   string `json:"version,omitempty"`
				ID        string `json:"id,omitempty"`
			}
			r.Body = http.MaxBytesReader(w, r.Body, 1024)
			dec := json.NewDecoder(r.Body)
			dec.DisallowUnknownFields()
			if dec.Decode(&q) != nil || dec.Decode(new(any)) != io.EOF {
				http.Error(w, "Invalid update request", 400)
				return
			}
			if q.Operation == "check-beta" {
				offer, err := checkDeviceBetaViaHub(r.Context(), c)
				if err != nil {
					http.Error(w, err.Error(), 502)
					return
				}
				_ = json.NewEncoder(w).Encode(offer)
				return
			}
			if (q.Operation != "start-beta" && q.Operation != "status") || q.ID == "" || (q.Operation == "start-beta" && !betaDeviceTag(q.Version)) {
				http.Error(w, "Invalid beta update operation", 400)
				return
			}
			result, err := hubRequestContext(r.Context(), c, "/api/device-update", q)
			if err != nil {
				http.Error(w, err.Error(), 502)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, result)
		case "/update":
			if r.Method != "POST" {
				http.Error(w, "POST required", 405)
				return
			}
			var q struct {
				Action string `json:"action"`
			}
			r.Body = http.MaxBytesReader(w, r.Body, 256)
			if json.NewDecoder(r.Body).Decode(&q) != nil {
				http.Error(w, "invalid update request", 400)
				return
			}
			if q.Action == "check" {
				offer, err := checkUpdate(r.Context())
				if err != nil {
					http.Error(w, err.Error(), 502)
					return
				}
				_ = json.NewEncoder(w).Encode(offer)
			} else if q.Action == "install" {
				result, err := installUpdate(r.Context())
				if err != nil {
					http.Error(w, err.Error(), 502)
					return
				}
				fmt.Fprint(w, result)
			} else {
				http.Error(w, "unknown update action", 400)
			}
		case "/device-screen":
			if r.Method != "POST" {
				http.Error(w, "POST required", 405)
				return
			}
			out, err := hubRequest(c, "/api/preview", previewRequest{Operation: "screen"})
			if err != nil {
				http.Error(w, err.Error(), 502)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, out)
		case "/weather-locations":
			if r.Method != "GET" {
				http.Error(w, "GET required", 405)
				return
			}
			query := r.URL.Query().Get("q")
			if !validLocationQuery(query) {
				http.Error(w, "Enter a city or town name (2 to 120 characters).", 400)
				return
			}
			places, err := searchWeatherLocations(r.Context(), query)
			if err != nil {
				http.Error(w, err.Error(), 502)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(places)
		case "/audio-devices":
			if r.Method != "GET" {
				http.Error(w, "GET required", 405)
				return
			}
			devices, err := audioDevices()
			if err != nil {
				http.Error(w, fmt.Sprintf("cannot enumerate audio devices: %v", err), 502)
				return
			}
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			_ = json.NewEncoder(w).Encode(map[string]interface{}{
				"devices": devices,
			})
		case "/integrations":
			if r.Method != "GET" && r.Method != "POST" {
				http.Error(w, "GET or POST required", 405)
				return
			}
			var payload any = map[string]string{"operation": "get"}
			if r.Method == "POST" {
				var q IntegrationSettings
				r.Body = http.MaxBytesReader(w, r.Body, integrationSettingsMaxBody)
				if e = json.NewDecoder(r.Body).Decode(&q); e != nil {
					http.Error(w, "invalid settings", 400)
					return
				}
				q.Operation = "set"
				payload = q
			}
			out, err := hubRequest(c, "/api/integrations", payload)
			if err != nil {
				http.Error(w, err.Error(), 502)
				return
			}
			fmt.Fprint(w, out)
		case "/wallpaper":
			if r.Method != "GET" && r.Method != "POST" {
				http.Error(w, "GET or POST required", 405)
				return
			}
			var payload any = map[string]string{"operation": "get"}
			if r.Method == "POST" {
				var q map[string]any
				r.Body = http.MaxBytesReader(w, r.Body, 8*1024*1024)
				if e = json.NewDecoder(r.Body).Decode(&q); e != nil {
					http.Error(w, "invalid wallpaper request", 400)
					return
				}
				localWallpaperPayload(c, q)
				payload = q
			}
			out, err := hubRequestContext(r.Context(), c, "/api/wallpaper", payload)
			if err != nil {
				http.Error(w, err.Error(), 502)
				return
			}
			fmt.Fprint(w, out)
		case "/notification-test":
			if r.Method != "POST" {
				http.Error(w, "POST required", 405)
				return
			}
			if e := notificationTestForward(); e != nil {
				http.Error(w, e.Error(), 502)
				return
			}
			fmt.Fprint(w, "OK")
		case "/config":
			if r.Method == "GET" {
				c.Token = ""
				_ = json.NewEncoder(w).Encode(c)
				return
			}
			if r.Method != "POST" {
				http.Error(w, "POST required", 405)
				return
			}
			var newc Config
			r.Body = http.MaxBytesReader(w, r.Body, 4096)
			if e = json.NewDecoder(r.Body).Decode(&newc); e != nil {
				http.Error(w, "invalid configuration", 400)
				return
			}
			// Hub integrations are edited through /integrations. Preserve their latest
			// values when saving local connection/media settings from an older form.
			if newc.ConnectionMode == "direct" {
				configureDirectConnection(&newc)
				if newc.Device == "" {
					newc.Device = "192.168.101.115"
				}
			}
			newc, e = updateConfig(func(current *Config) {
				newc.Weather = current.Weather
				newc.Agenda = current.Agenda
				newc.Notifications = current.Notifications
				newc.Audio = current.Audio
				newc.Wallpaper = current.Wallpaper
				newc.LyricsEnabled = current.LyricsEnabled
				newc.WindowsAudioEndpoint = current.WindowsAudioEndpoint
				newc.MirrorCloseAction = current.MirrorCloseAction
				newc.DeveloperMode = current.DeveloperMode
				if newc.Token == "" {
					newc.Token = current.Token
				}
				*current = newc
			})
			if e != nil {
				http.Error(w, e.Error(), 400)
				return
			}
			if newc.ConnectionMode == "direct" && (newc.Token == "" || newc.Fingerprint == "") {
				if e = identity(&newc); e != nil {
					http.Error(w, e.Error(), 500)
					return
				}
			}
			fmt.Fprint(w, "Saved")
		case "/command":
			if r.Method != "POST" {
				http.Error(w, "POST required", 405)
				return
			}
			r.Body = http.MaxBytesReader(w, r.Body, 1024)
			var q struct {
				Command string `json:"command"`
			}
			if e = json.NewDecoder(r.Body).Decode(&q); e != nil {
				http.Error(w, "invalid request", 400)
				return
			}
			out, e := hubCall(c, q.Command)
			if e != nil {
				http.Error(w, e.Error(), 502)
				return
			}
			fmt.Fprint(w, out)
		default:
			http.NotFound(w, r)
		}
	})
	return mux
}

func settings(open bool) error { return settingsPage(open, "") }

func settingsPage(open bool, initialPage string) error {
	token, e := randomToken()
	if e != nil {
		return e
	}
	listener, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		return e
	}
	var lastMu sync.Mutex
	last := time.Now()
	mux := newSettingsMux(token, func() { lastMu.Lock(); last = time.Now(); lastMu.Unlock() })
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 120 * time.Second}
	go func() {
		for range time.Tick(30 * time.Second) {
			lastMu.Lock()
			idle := time.Since(last)
			lastMu.Unlock()
			if idle > 5*time.Minute {
				_ = srv.Close()
				return
			}
		}
	}()
	url := "http://" + listener.Addr().String() + "/"
	if initialPage == "addons" {
		url += "addons"
	} else if regexp.MustCompile(`^[a-z]{1,20}(/[a-z-]{1,20})?$`).MatchString(initialPage) {
		url += "?page=" + initialPage
	}
	url += "#" + token
	if open {
		if e = openURL(url); e != nil {
			return e
		}
	} else {
		fmt.Println(url)
	}
	e = srv.Serve(listener)
	if errors.Is(e, http.ErrServerClosed) {
		return nil
	}
	return e
}
func main() {
	if executableRole == "hub" {
		if len(os.Args) == 1 {
			os.Args = append(os.Args, "serve")
		}
		if os.Args[1] == "init" {
			if err := initDeveloperHub(os.Args[2:]); err != nil {
				fatal(err)
			}
			return
		}
		if os.Args[1] == "update" {
			fatal(errors.New("install the next standalone developer hub manually"))
		}
	}
	if len(os.Args) == 1 {
		if e := platformDefault(); e != nil {
			fatal(e)
		}
		return
	}
	a := os.Args[1:]
	var e error
	switch a[0] {
	case "version":
		fmt.Println("FractureOS", version)
	case "serve":
		e = serve()
	case "driver-setup":
		e = driverSetup(a[1:])
	case "serve-usb-experimental":
		e = serveExperimentalRawUSB(a[1:])
	case "extend-usb-experimental":
		e = extendExperimentalRawUSB(a[1:])
	case "dashboard":
		e = platformDashboard()
	case "settings":
		if len(a) > 1 && a[1] == "--no-open" {
			e = settings(false)
		} else {
			e = platformDashboard()
		}
	case "web":
		target := ""
		if len(a) > 1 {
			target = a[1]
		}
		e = settingsPage(true, target)
	case "apply-update":
		e = applyUpdate(a[1:])
	case "update":
		var result string
		result, e = installUpdate(context.Background())
		if e == nil {
			fmt.Println(result)
		}
	case "temperature-authorize":
		e = authorizedTemperatureWorker()
	case "temperature-helper":
		if len(a) != 4 {
			e = errors.New("invalid sensor helper arguments")
		} else {
			e = sensorHelper(a[1], a[2], a[3])
		}
	case "temperature-worker":
		e = windowsTemperatureWorker(false)
	case "notifications-permission":
		e = notificationPermission()
	case "notifications-worker":
		e = windowsNotificationWorker(false)
	case "notifications-check":
		e = windowsNotificationWorker(true)
	case "pawnio-check":
		e = windowsTemperatureWorker(true)
	case "pawnio-modules":
		e = installPawnModules()
	case "lyrics-worker":
		e = lyricsWorker()
	case "weather-worker":
		e = weatherWorker()
	case "agenda-worker":
		e = agendaWorker()
	case "notify":
		if len(a) != 4 {
			e = errors.New("usage: fracture notify APP TITLE BODY")
		} else {
			var c Config
			c, e = readConfig()
			if e == nil {
				_, e = hubRequest(c, "/api/notifications", Notification{App: a[1], Title: a[2], Body: a[3]})
			}
		}
	case "tray":
		e = platformTray()
	case "media-worker":
		e = localMediaWorker()
	case "mirror":
		var crop mirrorCrop
		crop, e = parseMirrorCrop(a[1:])
		if e == nil {
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			defer stop()
			e = platformMirror(ctx, crop, nil)
		}
	case "chrome":
		e = chromeForwardingCommand(a[1:])
	case "audio-worker":
		e = audioWorkerCommand()
	case "metrics-worker":
		e = metricsWorker()
	case "uninstall":
		e = platformUninstall()
	case "device":
		e = deviceManagement(a[1:])
	case "pair-info":
		var c Config
		c, e = readConfig()
		if e == nil {
			b, _ := json.MarshalIndent(c, "", "  ")
			fmt.Println(string(b))
		}
	case "config":
		e = configCommand(a[1:])
	case "help", "--help", "-h":
		help()
	default:
		var c Config
		c, e = readConfig()
		if e == nil {
			var out string
			out, e = hubCall(c, strings.Join(a, " "))
			if e == nil {
				fmt.Println(out)
			}
		}
	}
	if e != nil {
		fatal(e)
	}
}
func configCommand(a []string) error {
	c, e := readConfig()
	if e != nil {
		return e
	}
	if len(a) == 0 || a[0] == "get" {
		c.Token = "[redacted]"
		b, _ := json.MarshalIndent(c, "", "  ")
		fmt.Println(string(b))
		return nil
	}
	if len(a) != 3 || a[0] != "set" {
		return errors.New("usage: fracture config set KEY VALUE")
	}
	switch a[1] {
	case "connection_mode":
		c.ConnectionMode = a[2]
	case "hub":
		c.Hub = a[2]
	case "device":
		c.Device = a[2]
	case "listen":
		c.Listen = a[2]
	case "token":
		c.Token = a[2]
	case "fingerprint":
		c.Fingerprint = a[2]
	case "media_enabled":
		c.MediaEnabled, e = strconv.ParseBool(a[2])
		if e != nil {
			return e
		}
	case "media_status":
		c.MediaStatus, e = strconv.ParseBool(a[2])
		if e != nil {
			return e
		}
	case "windows_temperature":
		c.WindowsTemperature, e = strconv.ParseBool(a[2])
		if e != nil {
			return e
		}
	case "weather_enabled":
		c.Weather.Enabled, e = strconv.ParseBool(a[2])
		if e != nil {
			return e
		}
	case "weather_latitude", "weather_longitude", "weather_hot", "weather_cold", "weather_wind":
		var v float64
		v, e = strconv.ParseFloat(a[2], 64)
		if e != nil {
			return e
		}
		switch a[1] {
		case "weather_latitude":
			c.Weather.Latitude = v
		case "weather_longitude":
			c.Weather.Longitude = v
		case "weather_hot":
			c.Weather.Hot = v
		case "weather_cold":
			c.Weather.Cold = v
		case "weather_wind":
			c.Weather.Wind = v
		}
	case "notifications_enabled":
		c.Notifications.Enabled, e = strconv.ParseBool(a[2])
		if e != nil {
			return e
		}
	case "metrics_disk":
		c.MetricsDisk = a[2]
	case "metrics_interface":
		if a[2] == "auto" {
			c.MetricsInterface = ""
		} else {
			c.MetricsInterface = a[2]
		}
	case "hub_metrics":
		v, e := strconv.ParseBool(a[2])
		if e != nil {
			return e
		}
		c.HubMetrics = v
	default:
		return errors.New("unknown configuration key")
	}
	return saveConfig(c)
}
func help() {
	fmt.Println(`FractureOS 0.1.22.5
  fracture status | profile minimal|desk|bedside | theme teal|amber|blue
  fracture clock-format 0|12|24 | mute 0|1 | quiet-hours MODE,START,END,BRIGHTNESS | wallpaper-contrast 0|1
  fracture theme NAME | theme-get | theme-set KEY VALUE | theme-save NEW_NAME | theme-reset
  fracture face NAME | face-get | face-set KEY VALUE | face-reset
  fracture brightness 1..100 | dynamic-brightness 0|1 | offset -720..840 | timer SECONDS
  fracture alarm HOUR MINUTE | alarm off
  fracture settings                 Open settings (unloads after idle)
  fracture config get | config set KEY VALUE
  fracture pair-info                Show private hub pairing credentials
  fracture serve                    Run TLS hub (Windows or Linux)
  fracture device install|restore   USB host deployment (TomTom at 192.168.101.115)
  fracture mirror [X Y WIDTH HEIGHT]   Share the Windows desktop or a cropped region
  fracture chrome [--no-open]       Prototype: share a Chrome tab (video + PC audio) with the TomTom
  fracture chrome pair|unpair       Show or revoke the local Chrome extension pairing code
  fracture chrome --extension      Run the loopback host for the Chrome extension
  fracture uninstall                Remove host app; keep user settings
  fracture version
No resource collector starts unless hub_metrics is enabled and Desk is visible.`)
}
