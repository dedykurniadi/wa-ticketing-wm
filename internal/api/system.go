package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	"wa-ticketing/internal/logbuf"
	"wa-ticketing/internal/model"
)

type systemEvoStatus struct {
	Configured bool   `json:"configured"`
	Gateway    string `json:"gateway"`
	Instance   string `json:"instance"`
	OwnerJID   string `json:"owner_jid,omitempty"`
	State      string `json:"state"`
	LatencyMS  int64  `json:"latency_ms"`
	Error      string `json:"error,omitempty"`
}

type systemWebhookStatus struct {
	LastAt    *time.Time `json:"last_at"`
	LastEvent string     `json:"last_event,omitempty"`
}

type systemMediaStatus struct {
	DirEnabled bool  `json:"dir_enabled"`
	Files      int64 `json:"files"`
	SizeBytes  int64 `json:"size_bytes"`
	OK         int64 `json:"ok"`
	Pending    int64 `json:"pending"`
	Failed     int64 `json:"failed"`
}

func (s *Server) cachedDiskStats() (files int64, sizeBytes int64) {
	if !s.Disk.Enabled() {
		return 0, 0
	}
	s.diskMu.Lock()
	defer s.diskMu.Unlock()
	if !s.diskAt.IsZero() && time.Since(s.diskAt) < 30*time.Second {
		return s.diskFiles, s.diskBytes
	}
	f, b, err := s.Disk.Stats()
	if err != nil {
		s.log().Warn("hitung ukuran media gagal", "err", err)
		return s.diskFiles, s.diskBytes
	}
	s.diskAt = time.Now()
	s.diskFiles = f
	s.diskBytes = b
	return f, b
}

func (s *Server) handleSystemStatus(w http.ResponseWriter, r *http.Request, _ *model.Agent) {
	loc := s.Loc
	if loc == nil {
		loc = time.UTC
	}
	now := time.Now()
	date := strings.TrimSpace(r.URL.Query().Get("date"))
	if date == "" {
		date = now.In(loc).Format("2006-01-02")
	} else if _, err := time.Parse("2006-01-02", date); err != nil {
		writeErr(w, http.StatusBadRequest, "format tanggal harus YYYY-MM-DD")
		return
	}

	dbStats, mediaDB, daily, calDays, err := s.Store.SystemStats(r.Context(), date, loc.String())
	if err != nil {
		s.log().Error("ambil status sistem gagal", "err", err)
		writeErr(w, http.StatusInternalServerError, "kesalahan server")
		return
	}

	var evo systemEvoStatus
	gwName := "evolution"
	if s.Evolution == nil && s.WA != nil {
		gwName = "whatsmeow"
	}
	if wa := s.waManager(); wa != nil {
		evo.Configured = true
		evo.Gateway = gwName
		evo.Instance = wa.ActiveInstance()
		if evo.Instance != "" {
			ectx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
			t0 := time.Now()
			st, eerr := wa.ConnectionState(ectx, evo.Instance)
			evo.LatencyMS = time.Since(t0).Milliseconds()
			if gwName == "whatsmeow" {
				if insts, ierr := wa.FetchInstances(ectx); ierr == nil && len(insts) > 0 {
					evo.OwnerJID = insts[0].OwnerJID
				}
			}
			cancel()
			if eerr != nil {
				evo.State = "error"
				evo.Error = eerr.Error()
			} else {
				evo.State = st
			}
		}
	}

	var wh systemWebhookStatus
	if s.WebhookStats != nil {
		if at, ev := s.WebhookStats(); !at.IsZero() {
			t := at
			wh.LastAt = &t
			wh.LastEvent = ev
		}
	}

	var syncSt *SyncStatus
	if s.Syncer != nil {
		st := s.Syncer.Status()
		syncSt = &st
	}

	files, diskBytes := s.cachedDiskStats()
	mediaOut := systemMediaStatus{
		DirEnabled: s.Disk.Enabled(),
		Files:      files,
		SizeBytes:  diskBytes,
	}
	if mediaDB != nil {
		mediaOut.OK = mediaDB.OK
		mediaOut.Pending = mediaDB.Pending
		mediaOut.Failed = mediaDB.Failed
	}

	var readMode, unreadMode string
	if st, serr := s.Store.GetSettings(r.Context()); serr == nil {
		readMode = st.ReadReceiptMode
		unreadMode = st.UnreadMode
	}

	mode := "business"
	if s.personal() {
		mode = "personal"
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"server_time":       now,
		"started_at":        s.StartedAt,
		"uptime_seconds":    int64(now.Sub(s.StartedAt).Seconds()),
		"mode":              mode,
		"gateway":           gwName,
		"timezone":          loc.String(),
		"send_enabled":      s.SendEnabled,
		"read_receipt_mode": readMode,
		"unread_mode":       unreadMode,
		"ws_clients":        s.Hub.Subscribers(),
		"evolution":         evo,
		"webhook":           wh,
		"sync":              syncSt,
		"database":          dbStats,
		"media":             mediaOut,
		"stats":             daily,
		"calendar":          calDays,
	})
}

func (s *Server) handleSystemLogs(w http.ResponseWriter, r *http.Request, _ *model.Agent) {
	limit := 100
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			if n > 300 {
				n = 300
			}
			limit = n
		}
	}
	level := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("level")))
	switch level {
	case "", "INFO", "WARN", "ERROR", "DEBUG":
	default:
		level = ""
	}

	entries := []logbuf.Entry{}
	if s.LogRecent != nil {
		if got := s.LogRecent(limit, level); got != nil {
			entries = got
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"entries": entries,
		"limit":   limit,
		"level":   level,
	})
}
