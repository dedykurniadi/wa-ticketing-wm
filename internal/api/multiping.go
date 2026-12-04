package api

import (
	"crypto/subtle"
	"net/http"
	"strings"
	"time"

	"wa-ticketing/internal/model"
	"wa-ticketing/internal/realtime"
)

type multiPingDeviceEntry struct {
	Host      string `json:"host"`
	Device    string `json:"device"`
	Status    string `json:"status"`
	DownSince string `json:"down_since"`
}

type multiPingWebhookPayload struct {
	Event     string                 `json:"event"`
	Host      string                 `json:"host"`
	Device    string                 `json:"device"`
	Timestamp string                 `json:"timestamp"`
	DownSince string                 `json:"down_since"`
	Devices   []multiPingDeviceEntry `json:"devices"`
}

func parseOptionalTime(raw string) *time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return &t
	}
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return &t
	}
	return nil
}

func (s *Server) multiPingAuthorized(r *http.Request) bool {
	if s.MultiPingWebhookSecret == "" {
		return true
	}
	got := r.Header.Get("X-Webhook-Token")
	return subtle.ConstantTimeCompare([]byte(got), []byte(s.MultiPingWebhookSecret)) == 1
}

// handleMultiPingWebhook menerima event dari multiping-golang (devices.sync, device.down, device.up).
func (s *Server) handleMultiPingWebhook(w http.ResponseWriter, r *http.Request) {
	if !s.multiPingAuthorized(r) {
		s.log().Warn("webhook multiping ditolak: token salah", "remote", r.RemoteAddr)
		writeErr(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var p multiPingWebhookPayload
	if !readJSON(w, r, &p) {
		return
	}

	ev := strings.ToLower(strings.TrimSpace(p.Event))
	switch ev {
	case "devices.sync":
		devs := make([]model.MultiPingDevice, 0, len(p.Devices))
		for _, d := range p.Devices {
			host := strings.TrimSpace(d.Host)
			if host == "" {
				continue
			}
			devs = append(devs, model.MultiPingDevice{
				Host:      host,
				Device:    strings.TrimSpace(d.Device),
				Status:    strings.TrimSpace(d.Status),
				DownSince: parseOptionalTime(d.DownSince),
			})
		}
		if err := s.Store.SyncMultiPingDevices(r.Context(), devs); err != nil {
			s.log().Error("sinkron perangkat multiping gagal", "err", err)
			writeErr(w, http.StatusInternalServerError, "gagal menyinkronkan perangkat")
			return
		}
		s.Hub.Publish(realtime.Event{Type: "chats"})
		s.Hub.Publish(realtime.Event{Type: "services"})
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "synced": len(devs)})

	case "device.down", "device.up":
		host := strings.TrimSpace(p.Host)
		if host == "" {
			writeErr(w, http.StatusBadRequest, "host wajib diisi")
			return
		}
		status := "up"
		var downSince *time.Time
		if ev == "device.down" {
			status = "down"
			downSince = parseOptionalTime(p.DownSince)
			if downSince == nil {
				downSince = parseOptionalTime(p.Timestamp)
			}
			if downSince == nil {
				now := time.Now().UTC()
				downSince = &now
			}
		}
		if err := s.Store.UpdateMultiPingDeviceStatus(r.Context(), host, p.Device, status, downSince); err != nil {
			s.log().Error("update status multiping gagal", "host", host, "event", ev, "err", err)
			writeErr(w, http.StatusInternalServerError, "gagal memperbarui status perangkat")
			return
		}
		s.Hub.Publish(realtime.Event{Type: "chats"})
		s.Hub.Publish(realtime.Event{Type: "services"})
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})

	default:
		writeJSON(w, http.StatusOK, map[string]string{"status": "ignored"})
	}
}

func (s *Server) handleMultiPingDevices(w http.ResponseWriter, r *http.Request, _ *model.Agent) {
	devs, err := s.Store.ListMultiPingDevices(r.Context())
	if err != nil {
		s.serviceErr(w, err, "daftar perangkat multiping gagal")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": devs})
}
