package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

type NotificationConfig struct {
	Enabled           bool     `json:"enabled"`
	SoundEnabled      bool     `json:"sound_enabled,omitempty"`
	Excluded          []string `json:"excluded"`
	Allowed           []string `json:"allowed"`
	AllowListOnly     bool     `json:"allow_list_only"`
	QuietHoursEnabled bool     `json:"quiet_hours_enabled"`
	QuietStart        string   `json:"quiet_start"`
	QuietEnd          string   `json:"quiet_end"`
}
type Notification struct {
	Artwork []byte `json:"artwork,omitempty"`
	AppID   string `json:"app_id,omitempty"`
	Seconds int    `json:"seconds,omitempty"`
	App     string `json:"app"`
	Title   string `json:"title"`
	Body    string `json:"body"`
}
type IntegrationSettings struct {
	LyricsEnabled *bool              `json:"lyrics_enabled,omitempty"`
	Operation     string             `json:"operation"`
	Audio         *AudioConfig       `json:"audio,omitempty"`
	Weather       WeatherConfig      `json:"weather"`
	Agenda        *AgendaConfig      `json:"agenda,omitempty"`
	Notifications NotificationConfig `json:"notifications"`
	HubMetrics    bool               `json:"hub_metrics"`
}

const integrationSettingsMaxBody = 96 * 1024

func registerIntegrations(mux *http.ServeMux, b *Broker, token string) {
	var mu sync.Mutex
	var lastNotice time.Time
	var noticeArtMu sync.Mutex
	var lastNoticeArtHash [32]byte
	var hasNoticeArtHash bool
	artSlot := make(chan struct{}, 1)
	loadNoticeArt := func(image []byte, attach string) error {
		noticeArtMu.Lock()
		defer noticeArtMu.Unlock()
		if strings.HasPrefix(attach, "notice-art store ") {
			hasNoticeArtHash = false
			if err := uploadDevicePayloadContext(b.context(), b.device, image, 1); err != nil {
				return err
			}
			_, err := b.call(attach)
			return err
		}
		hash := sha256.Sum256(image)
		cached := hasNoticeArtHash && hash == lastNoticeArtHash
		if !cached {
			if err := uploadDevicePayloadContext(b.context(), b.device, image, 1); err != nil {
				hasNoticeArtHash = false
				return err
			}
			hasNoticeArtHash, lastNoticeArtHash = true, hash
		}
		if attach == "" {
			return nil
		}
		if _, err := b.call(attach); err != nil {
			hasNoticeArtHash = false
			if !cached {
				return err
			}
			// A device restart can remove the cached image file.
			if err = uploadDevicePayloadContext(b.context(), b.device, image, 1); err != nil {
				return err
			}
			hasNoticeArtHash, lastNoticeArtHash = true, hash
			_, err = b.call(attach)
			return err
		}
		return nil
	}
	queueNoticeArt := func(raw []byte, attach string) {
		if len(raw) == 0 {
			return
		}
		select {
		case artSlot <- struct{}{}:
			go func() {
				defer func() { <-artSlot }()
				if image, err := thumbnailRGBSize(raw, 48); err == nil {
					_ = loadNoticeArt(image, attach)
				}
			}()
		default:
			// The live card is already visible. Never delay another card for artwork.
		}
	}
	auth := func(w http.ResponseWriter, r *http.Request) bool {
		w.Header().Set("Cache-Control", "no-store")
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			http.Error(w, "unauthorized", 401)
			return false
		}
		if r.Method != "POST" {
			http.Error(w, "POST required", 405)
			return false
		}
		r.Body = http.MaxBytesReader(w, r.Body, 384*1024)
		return true
	}
	mux.HandleFunc("/api/integrations", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, integrationSettingsMaxBody)
		var q IntegrationSettings
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if dec.Decode(&q) != nil {
			http.Error(w, "invalid request", 400)
			return
		}
		c, e := readConfig()
		if e != nil {
			http.Error(w, "cannot read settings", 500)
			return
		}
		switch q.Operation {
		case "get":
		case "set":
			c, e = updateConfig(func(c *Config) {
				if q.Audio != nil {
					c.Audio = *q.Audio
				}
				c.Weather = q.Weather
				if q.Agenda != nil {
					c.Agenda = *q.Agenda
				}
				if !q.Notifications.QuietHoursEnabled && !validQuietTimes(q.Notifications.QuietStart, q.Notifications.QuietEnd) {
					q.Notifications.QuietStart = c.Notifications.QuietStart
					q.Notifications.QuietEnd = c.Notifications.QuietEnd
				}
				c.Notifications = q.Notifications
				c.HubMetrics = q.HubMetrics
				if q.LyricsEnabled != nil {
					c.LyricsEnabled = *q.LyricsEnabled
				}
			})
			if e != nil {
				http.Error(w, e.Error(), 400)
				return
			}
			if !c.Weather.Enabled {
				_, _ = b.call("weather-clear")
			}
		default:
			http.Error(w, "operation must be get or set", 400)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(IntegrationSettings{LyricsEnabled: &c.LyricsEnabled, Audio: &c.Audio, Weather: c.Weather, Agenda: &c.Agenda, Notifications: c.Notifications, HubMetrics: c.HubMetrics})
	})
	mux.HandleFunc("/api/notifications", func(w http.ResponseWriter, r *http.Request) {
		if !auth(w, r) {
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 384*1024)
		var q Notification
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if dec.Decode(&q) != nil || len(strings.TrimSpace(q.App)) == 0 || len(q.App) > 160 || len(q.AppID) > 512 || len(q.Title) > 256 || len(q.Body) > 1024 || len(q.Artwork) > 256*1024 || q.Seconds < 0 || q.Seconds > 120 {
			http.Error(w, "invalid notification", 400)
			return
		}
		c, e := readConfig()
		if e != nil {
			http.Error(w, "settings unavailable", 500)
			return
		}
		if !c.Notifications.Enabled {
			fmt.Fprint(w, "disabled")
			return
		}
		if !notificationPermitted(windowsNotice{AppID: q.AppID, Notification: q}, c.Notifications) {
			fmt.Fprint(w, "excluded")
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if time.Since(lastNotice) < 250*time.Millisecond {
			http.Error(w, "notification rate limit", 429)
			return
		}
		if b.noticePush.Load() {
			id, err := randomToken()
			if err != nil {
				http.Error(w, "notification identity unavailable", 500)
				return
			}
			id = id[:16]
			sound := 0
			if c.Notifications.SoundEnabled {
				sound = 1
			}
			options := fmt.Sprintf("%d,%d,%s", q.Seconds, sound, id)
			icon := ""
			if len(q.Artwork) != 0 && b.noticeIconCache.Load() {
				hash := sha256.Sum256(q.Artwork)
				icon = fmt.Sprintf("%x", hash[:8])
				options += "," + icon
			}
			command := fmt.Sprintf("notice-push %s %s,%s,%s", options, asciiHex(q.App), asciiHex(q.Title), asciiHex(q.Body))
			// The device evaluates mute and enablement atomically. No status round-trip
			// or wait behind background preview/telemetry is needed.
			reply, err := deviceCommandsContext(b.context(), b.device, []string{command})
			if err == nil {
				if reply == "OK" || reply == "OK art-miss" {
					lastNotice = time.Now()
					fmt.Fprint(w, "OK")
					if icon == "" {
						queueNoticeArt(q.Artwork, "notice-art load "+id)
					} else if reply == "OK art-miss" {
						queueNoticeArt(q.Artwork, "notice-art store "+id+","+icon)
					}
				} else {
					fmt.Fprint(w, reply)
				}
				return
			}
			var deviceErr *deviceReplyError
			if !errors.As(err, &deviceErr) || (deviceErr.body != "" && deviceErr.body != "ERR invalid command") {
				http.Error(w, "notification delivery failed", 502)
				return
			}
			// A rolled-back device can still use the existing command sequence.
			b.noticePush.Store(false)
			b.noticeIconCache.Store(false)
		}
		status, err := b.call("status")
		if err != nil {
			http.Error(w, "device unavailable", 502)
			return
		}
		if strings.Contains(status, `"notifications":0`) {
			fmt.Fprint(w, "disabled on device")
			return
		}
		if strings.Contains(status, `"notifications_muted":true`) {
			fmt.Fprint(w, "muted on device")
			return
		}
		commands := []string{"notice -", "notice-text app " + asciiHex(q.App), "notice-text title " + asciiHex(q.Title), "notice-text body " + asciiHex(q.Body)}
		show := fmt.Sprintf("notice-show %d", q.Seconds)
		attach := ""
		if len(q.Artwork) > 0 && strings.Contains(status, `"notice_attach":true`) {
			id, err := randomToken()
			if err != nil {
				http.Error(w, "notification identity unavailable", 500)
				return
			}
			show += " " + id[:16]
			attach = "notice-art load " + id[:16]
		}
		if len(q.Artwork) > 0 && attach == "" {
			image, err := thumbnailRGBSize(q.Artwork, 48)
			if err != nil {
				http.Error(w, "invalid notification artwork", 400)
				return
			}
			// Older devices support only attaching artwork before showing the card.
			if loadNoticeArt(image, "") == nil {
				commands = append(commands, "notice-art load")
			}
		}
		commands = append(commands, show)
		if c.Notifications.SoundEnabled {
			commands = append(commands, "notice-chime")
		}
		if e = b.batch(commands); e != nil {
			// A missing legacy artwork file must not block a notification.
			if attach == "" && len(q.Artwork) > 0 {
				withoutArt := append(append([]string{}, commands[:4]...), show)
				if c.Notifications.SoundEnabled {
					withoutArt = append(withoutArt, "notice-chime")
				}
				e = b.batch(withoutArt)
			}
			if e != nil {
				http.Error(w, "notification delivery failed", 502)
				return
			}
		}
		lastNotice = time.Now()
		fmt.Fprint(w, "OK")
		if attach != "" {
			queueNoticeArt(q.Artwork, attach)
		}
	})
}
func integrationGet(c Config) (IntegrationSettings, error) {
	return integrationGetContext(context.Background(), c)
}
func integrationGetContext(ctx context.Context, c Config) (IntegrationSettings, error) {
	var q IntegrationSettings
	out, e := hubRequestContext(ctx, c, "/api/integrations", map[string]string{"operation": "get"})
	if e != nil {
		return q, e
	}
	e = json.Unmarshal([]byte(out), &q)
	return q, e
}
func integrationSave(c Config, q IntegrationSettings) error {
	if e := validateIntegrations(q.Weather, q.Notifications); e != nil {
		return e
	}
	if q.Agenda != nil {
		if e := validateAgenda(*q.Agenda); e != nil {
			return e
		}
	}
	if q.Audio != nil {
		if e := validateAudio(*q.Audio); e != nil {
			return e
		}
	}
	q.Operation = "set"
	_, e := hubRequest(c, "/api/integrations", q)
	return e
}
