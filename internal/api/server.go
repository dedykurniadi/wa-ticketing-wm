package api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"wa-ticketing/internal/auth"
	"wa-ticketing/internal/gateway"
	"wa-ticketing/internal/logbuf"
	"wa-ticketing/internal/media"
	"wa-ticketing/internal/model"
	"wa-ticketing/internal/realtime"
	"wa-ticketing/internal/wabackup"
)

// Store adalah akses data yang dibutuhkan API.
type Store interface {
	AgentForLogin(ctx context.Context, username string) (*model.Agent, string, error)
	GetAgentPasswordHash(ctx context.Context, agentID int64) (string, error)
	UpdateAgentPassword(ctx context.Context, agentID int64, newHash string, keepTokenHash string) error
	UpdateAgentProfile(ctx context.Context, agentID int64, name, avatarURL string) error
	CreateSession(ctx context.Context, agentID int64, tokenHash string, expires time.Time) error
	AgentBySession(ctx context.Context, tokenHash string) (*model.Agent, error)
	DeleteSession(ctx context.Context, tokenHash string) error

	ListChats(ctx context.Context, agentID int64, q, chatType string, archived, unreadOnly bool, limit int) ([]model.ChatSummary, error)
	UpdateChatFlags(ctx context.Context, chatID int64, p model.ChatFlagsPatch) (*model.ChatFlags, error)
	MarkChatUnread(ctx context.Context, chatID int64) error
	GetChat(ctx context.Context, id int64) (*model.Chat, error)
	GetChatDetail(ctx context.Context, id int64) (*model.ChatDetail, error)
	ListGroupMembers(ctx context.Context, chatID int64, q string, limit, offset int) ([]model.GroupMember, error)
	SyncGroup(ctx context.Context, g gateway.Group) (int, error)
	ListContacts(ctx context.Context, q string, limit, offset int) ([]model.Contact, error)
	GetContactDetail(ctx context.Context, jid string, viewerID int64) (*model.ContactDetail, error)
	UpdateContact(ctx context.Context, jid string, p model.ContactPatch) (*model.ContactDetail, error)
	DeleteContact(ctx context.Context, jid string) error
	AddContactNote(ctx context.Context, jid string, agentID int64, body string) (*model.ContactNote, error)
	DeleteContactNote(ctx context.Context, jid string, noteID, actorID int64, isAdmin bool) error
	EnsureContactChat(ctx context.Context, jid string) (*model.Chat, error)
	Messages(ctx context.Context, q model.MessageQuery) ([]model.Message, bool, error)
	MessagesAround(ctx context.Context, q model.MessageQuery) ([]model.Message, bool, bool, error)
	ChatDailyCounts(ctx context.Context, chatID int64, tz string) ([]model.CountRow, error)
	SearchMessages(ctx context.Context, q, chatType string, limit int) ([]model.MessageHit, error)
	SaveOutgoing(ctx context.Context, m gateway.Message, agentID int64) (model.SavedMessage, error)
	GetSettings(ctx context.Context) (model.AppSettings, error)
	SaveSettings(ctx context.Context, agentID int64, s model.AppSettings) (model.AppSettings, error)
	MarkChatRead(ctx context.Context, chatID, agentID, upToID int64) (bool, error)
	UnreadIncomingForWA(ctx context.Context, chatID int64) (string, []model.ReadMessageKey, error)
	MarkWAReadDone(ctx context.Context, chatID, maxMsgID int64) error

	GetMessage(ctx context.Context, id int64) (*model.Message, error)
	SetMessageReaction(ctx context.Context, messageID int64, senderJID, emoji string) error
	EditOutgoingMessage(ctx context.Context, messageID int64, newBody string, mentioned []string) error
	MarkMessageDeletedByID(ctx context.Context, messageID int64) error
	GetMedia(ctx context.Context, id int64) (*model.MediaInfo, error)
	MediaInEscalatedTicket(ctx context.Context, mediaID int64) (bool, error)
	AttachMedia(ctx context.Context, messageID int64, kind, mime, fileName string, size int64, sha, path string) (int64, error)
	GetPicture(ctx context.Context, jid string) (*model.Picture, error)

	TicketCategories(ctx context.Context) ([]model.TicketCategory, error)
	CreateTicket(ctx context.Context, n model.NewTicket) (*model.Ticket, error)
	GetTicket(ctx context.Context, id int64) (*model.Ticket, error)
	TicketDetail(ctx context.Context, id, viewerID int64) (*model.TicketDetail, error)
	ListTickets(ctx context.Context, q model.TicketQuery) ([]model.Ticket, error)
	UpdateTicket(ctx context.Context, id, agentID int64, p model.TicketPatch) (*model.Ticket, error)
	DeleteTicket(ctx context.Context, id int64) (model.DeletedTicket, error)
	ChangeTicketStatus(ctx context.Context, id, agentID int64, to, note string, endMessageID *int64) (*model.Ticket, error)
	SetTicketEndMessage(ctx context.Context, id, agentID int64, endMessageID *int64) (*model.Ticket, error)
	TicketChatMessages(ctx context.Context, ticketID int64, q model.MessageQuery, onlyEscalatedBadges bool) (*model.TicketChatPage, error)
	MessageVisibleToNOC(ctx context.Context, chatID, messageID int64) (bool, error)
	SetAssignee(ctx context.Context, id, actorID int64, assigneeID *int64) (*model.Ticket, error)
	AddCollaborator(ctx context.Context, id, actorID, agentID int64) (*model.Ticket, error)
	RemoveCollaborator(ctx context.Context, id, actorID, agentID int64) (*model.Ticket, error)
	ListHelpdeskAgents(ctx context.Context) ([]model.AgentRef, error)
	TicketEvents(ctx context.Context, id int64) ([]model.TicketEvent, error)
	AddThreadMessage(ctx context.Context, ticketID, agentID int64, body string) (*model.ThreadMessage, error)
	ThreadMessages(ctx context.Context, ticketID, afterID int64, limit int) ([]model.ThreadMessage, error)
	MarkThreadRead(ctx context.Context, ticketID, agentID int64) error
	LinkTicketMessages(ctx context.Context, ticketID int64, ids []int64, agentID int64) error

	Customers(ctx context.Context, q string) ([]model.CustomerRef, error)
	ListServices(ctx context.Context, q string, customerID int64, inactive bool, limit int) ([]model.ServiceRef, error)
	GetService(ctx context.Context, id int64) (*model.ServiceRef, error)
	SaveService(ctx context.Context, id int64, in model.ServiceInput) (*model.ServiceRef, error)
	ImportServices(ctx context.Context, rows []model.ServiceInput, lines []int, dryRun bool) (model.ImportResult, error)
	ChatServices(ctx context.Context, chatID int64) ([]model.ServiceRef, error)
	LinkChatService(ctx context.Context, chatID, serviceID, agentID int64) error
	UnlinkChatService(ctx context.Context, chatID, serviceID int64) error
	AddTicketService(ctx context.Context, ticketID, serviceID, agentID int64) error
	RemoveTicketService(ctx context.Context, ticketID, serviceID, agentID int64) error

	ListMultiPingDevices(ctx context.Context) ([]model.MultiPingDevice, error)
	SyncMultiPingDevices(ctx context.Context, devices []model.MultiPingDevice) error
	UpdateMultiPingDeviceStatus(ctx context.Context, host, device, status string, downSince *time.Time) error

	Report(ctx context.Context, from, to time.Time, tz string) (*model.Report, error)
	ExportTickets(ctx context.Context, from, to time.Time, tz string) ([]model.TicketExportRow, error)
	SystemStats(ctx context.Context, date, tz string) (*model.SystemDBStats, *model.SystemMediaDBStats, *model.SystemDailyStats, []model.CountRow, error)

	ImportAliases(ctx context.Context, aliases []wabackup.AliasEntry) (int, int, error)
	ImportMessages(ctx context.Context, batch []wabackup.Msg) (int, int, error)
	FilterPendingMedia(ctx context.Context, msgs []wabackup.Msg) (map[string]bool, error)
	ImportMedia(ctx context.Context, items []wabackup.ImportedMedia) (int, error)
}

type Server struct {
	Store         Store
	Gateway       gateway.Gateway
	Evolution     *gateway.Evolution
	WA            WhatsAppManager
	WebhookURL             string
	WebhookSecret          string
	MultiPingWebhookSecret string
	Hub           *realtime.Hub
	Syncer        *Syncer // boleh nil (endpoint sinkron membalas 503)
	ImportMgr *wabackup.Manager
	Disk      media.Disk
	Loc     *time.Location
	Log         *slog.Logger
	AI          Analyzer // boleh nil: fitur Analisa AI nonaktif
	SendEnabled  bool     // false = blokir semua pengiriman pesan WhatsApp keluar
	Mode         string   // "business" (default) atau "personal": personal tidak mendaftarkan rute tiket/layanan/laporan
	StartedAt    time.Time
	WebhookStats func() (time.Time, string)
	LogRecent    func(limit int, level string) []logbuf.Entry
	FetchImage   func(ctx context.Context, rawURL string) (string, []byte, error)

	aiMu   sync.Mutex
	aiLast map[int64]time.Time

	diskMu    sync.Mutex
	diskAt    time.Time
	diskFiles int64
	diskBytes int64

	limiter   loginLimiter
	dummyOnce sync.Once
	dummyHash string
}

const (
	cookieName   = "wa_session"
	sessionTTL   = 30 * 24 * time.Hour
	maxSendRunes = 4000
	exportLimit  = 5000
)

type authedHandler func(w http.ResponseWriter, r *http.Request, a *model.Agent)

// personal: mode inbox WhatsApp saja, tanpa tiket, layanan, dan laporan.
func (s *Server) personal() bool { return s.Mode == "personal" }

// ticketingPrefixes: rute fitur bisnis yang tidak didaftarkan di mode personal (jadi 404).
var ticketingPrefixes = []string{
	"/api/tickets", "/api/ticket-categories", "/api/reports", "/api/services", "/api/customers",
	"/api/chats/{id}/services",
}

func isTicketingPattern(pattern string) bool {
	path := pattern
	if _, p, ok := strings.Cut(pattern, " "); ok {
		path = p
	}
	for _, pref := range ticketingPrefixes {
		if path == pref || strings.HasPrefix(path, pref+"/") {
			return true
		}
	}
	return false
}

// routeMux melewatkan pendaftaran rute fitur bisnis saat mode personal.
type routeMux struct {
	*http.ServeMux
	personal bool
}

func (m routeMux) HandleFunc(pattern string, h func(http.ResponseWriter, *http.Request)) {
	if m.personal && isTicketingPattern(pattern) {
		return
	}
	m.ServeMux.HandleFunc(pattern, h)
}

func (s *Server) Routes(base *http.ServeMux) {
	mux := routeMux{ServeMux: base, personal: s.personal()}
	if s.Hub == nil {
		s.Hub = realtime.NewHub()
	}
	if s.StartedAt.IsZero() {
		s.StartedAt = time.Now()
	}
	if s.Loc == nil {
		s.Loc = time.UTC
	}
	mux.HandleFunc("POST /api/login", s.handleLogin)
	mux.HandleFunc("POST /api/logout", s.authed(s.handleLogout))
	mux.HandleFunc("POST /api/webhooks/multiping", s.handleMultiPingWebhook)
	// Semua peran
	mux.HandleFunc("GET /api/me", s.authed(s.handleMe))
	mux.HandleFunc("PATCH /api/me/profile", s.authed(s.handleUpdateProfile))
	mux.HandleFunc("POST /api/me/avatar", s.authed(s.handleUpdateAvatar))
	mux.HandleFunc("GET /api/avatars", s.authed(s.handleGetAvatars))
	mux.HandleFunc("POST /api/me/change-password", s.authed(s.handleChangePassword))
	mux.HandleFunc("GET /api/media/{id}", s.authed(s.handleMedia))
	mux.HandleFunc("GET /api/pictures/{jid}", s.authed(s.handlePicture))
	mux.HandleFunc("GET /api/ticket-categories", s.authed(s.handleTicketCategories))
	mux.HandleFunc("GET /api/tickets", s.authed(s.handleTickets))
	mux.HandleFunc("GET /api/tickets/{id}", s.authed(s.handleTicket))
	mux.HandleFunc("GET /api/tickets/{id}/chat", s.authed(s.handleTicketChat))
	mux.HandleFunc("GET /api/tickets/{id}/events", s.authed(s.handleTicketEvents))
	mux.HandleFunc("GET /api/tickets/{id}/thread", s.authed(s.handleThread))
	mux.HandleFunc("POST /api/tickets/{id}/thread", s.authed(s.handleThreadPost))
	mux.HandleFunc("POST /api/tickets/{id}/thread/read", s.authed(s.handleThreadRead))
	mux.HandleFunc("GET /api/messages/{id}", s.authed(s.handleMessage))

	// Helpdesk dan admin saja: NOC hanya observer di tiket
	hd := func(h authedHandler) http.HandlerFunc { return s.authed(s.onlyRoles(h, model.RoleCS, model.RoleAdmin)) }
	mux.HandleFunc("GET /api/chats", hd(s.handleChats))
	mux.HandleFunc("POST /api/chats/{id}/read", hd(s.handleChatRead))
	mux.HandleFunc("POST /api/chats/{id}/unread", hd(s.handleChatUnread))
	mux.HandleFunc("PATCH /api/chats/{id}/flags", hd(s.handleChatFlags))
	mux.HandleFunc("GET /api/settings", hd(s.handleGetSettings))
	mux.HandleFunc("PUT /api/settings", s.authed(s.onlyRoles(s.handlePutSettings, model.RoleAdmin)))
	mux.HandleFunc("POST /api/admin/import-wa", s.authed(s.onlyRoles(s.handleAdminImportWA, model.RoleAdmin)))
	mux.HandleFunc("GET /api/admin/import-wa/status", s.authed(s.onlyRoles(s.handleAdminImportWAStatus, model.RoleAdmin)))
	mux.HandleFunc("POST /api/admin/import-wa/cancel", s.authed(s.onlyRoles(s.handleAdminImportWACancel, model.RoleAdmin)))
	mux.HandleFunc("GET /api/admin/system/status", s.authed(s.onlyRoles(s.handleSystemStatus, model.RoleAdmin)))
	mux.HandleFunc("GET /api/admin/system/logs", s.authed(s.onlyRoles(s.handleSystemLogs, model.RoleAdmin)))
	mux.HandleFunc("GET /api/admin/whatsapp/instances", s.authed(s.onlyRoles(s.handleListWhatsAppInstances, model.RoleAdmin)))
	mux.HandleFunc("POST /api/admin/whatsapp/instances", s.authed(s.onlyRoles(s.handleCreateWhatsAppInstance, model.RoleAdmin)))
	mux.HandleFunc("GET /api/admin/whatsapp/instances/{name}/qr", s.authed(s.onlyRoles(s.handleGetWhatsAppInstanceQR, model.RoleAdmin)))
	mux.HandleFunc("GET /api/admin/whatsapp/instances/{name}/status", s.authed(s.onlyRoles(s.handleGetWhatsAppInstanceStatus, model.RoleAdmin)))
	mux.HandleFunc("POST /api/admin/whatsapp/instances/{name}/set-active", s.authed(s.onlyRoles(s.handleSetActiveWhatsAppInstance, model.RoleAdmin)))
	mux.HandleFunc("POST /api/admin/whatsapp/instances/{name}/logout", s.authed(s.onlyRoles(s.handleLogoutWhatsAppInstance, model.RoleAdmin)))
	mux.HandleFunc("DELETE /api/admin/whatsapp/instances/{name}", s.authed(s.onlyRoles(s.handleDeleteWhatsAppInstance, model.RoleAdmin)))
	mux.HandleFunc("GET /api/chats/{id}", hd(s.handleChatDetail))
	mux.HandleFunc("GET /api/chats/{id}/members", hd(s.handleChatMembers))
	mux.HandleFunc("GET /api/contacts", hd(s.handleContacts))
	mux.HandleFunc("GET /api/contacts/{jid}", hd(s.handleContactDetail))
	mux.HandleFunc("PUT /api/contacts/{jid}", s.authed(s.onlyRoles(s.handleContactUpdate, model.RoleAdmin)))
	mux.HandleFunc("DELETE /api/contacts/{jid}", s.authed(s.onlyRoles(s.handleContactDelete, model.RoleAdmin)))
	mux.HandleFunc("POST /api/contacts/{jid}/notes", hd(s.handleContactNoteCreate))
	mux.HandleFunc("DELETE /api/contacts/{jid}/notes/{noteId}", hd(s.handleContactNoteDelete))
	mux.HandleFunc("POST /api/contacts/{jid}/chat", hd(s.handleContactOpenChat))
	mux.HandleFunc("GET /api/sync", hd(s.handleSyncStatus))
	mux.HandleFunc("POST /api/sync", hd(s.handleSyncStart))
	mux.HandleFunc("GET /api/chats/{id}/messages", hd(s.handleMessages))
	mux.HandleFunc("GET /api/chats/{id}/calendar", hd(s.handleChatCalendar))
	mux.HandleFunc("GET /api/messages/search", hd(s.handleMessageSearch))
	mux.HandleFunc("GET /api/chats/{id}/export", hd(s.handleExport))
	mux.HandleFunc("POST /api/chats/{id}/send", hd(s.handleSend))
	mux.HandleFunc("POST /api/chats/{id}/send-media", hd(s.handleSendMedia))
	mux.HandleFunc("POST /api/messages/{id}/react", hd(s.handleMessageReact))
	mux.HandleFunc("POST /api/messages/{id}/edit", hd(s.handleMessageEdit))
	mux.HandleFunc("POST /api/messages/{id}/delete", hd(s.handleMessageDelete))
	mux.HandleFunc("POST /api/messages/{id}/forward", hd(s.handleMessageForward))
	mux.HandleFunc("GET /api/agents", hd(s.handleAgents))
	mux.HandleFunc("POST /api/tickets", hd(s.handleTicketCreate))
	mux.HandleFunc("PATCH /api/tickets/{id}", hd(s.handleTicketUpdate))
	mux.HandleFunc("DELETE /api/tickets/{id}", s.authed(s.onlyRoles(s.handleTicketDelete, model.RoleAdmin)))
	mux.HandleFunc("POST /api/tickets/{id}/messages", hd(s.handleTicketLink))
	mux.HandleFunc("POST /api/tickets/{id}/status", hd(s.handleTicketStatus))
	mux.HandleFunc("POST /api/tickets/{id}/end-message", hd(s.handleTicketEndMessage))
	mux.HandleFunc("POST /api/tickets/{id}/assign", hd(s.handleTicketAssign))
	mux.HandleFunc("POST /api/tickets/{id}/collaborators", hd(s.handleCollabAdd))
	mux.HandleFunc("DELETE /api/tickets/{id}/collaborators/{agent}", hd(s.handleCollabRemove))
	mux.HandleFunc("GET /api/features", s.authed(s.handleFeatures))
	mux.HandleFunc("POST /api/chats/{id}/analyze", hd(s.handleAnalyze))
	mux.HandleFunc("GET /api/reports/summary", hd(s.handleReport))
	mux.HandleFunc("GET /api/reports/tickets.csv", hd(s.handleReportCSV))
	mux.HandleFunc("GET /api/customers", hd(s.handleCustomers))
	mux.HandleFunc("GET /api/services", hd(s.handleServices))
	mux.HandleFunc("GET /api/multiping/devices", hd(s.handleMultiPingDevices))
	mux.HandleFunc("POST /api/services", hd(s.handleServiceCreate))
	mux.HandleFunc("POST /api/services/import", hd(s.handleServiceImport))
	mux.HandleFunc("PUT /api/services/{id}", hd(s.handleServiceUpdate))
	mux.HandleFunc("GET /api/chats/{id}/services", hd(s.handleChatServices))
	mux.HandleFunc("POST /api/chats/{id}/services", hd(s.handleChatServiceLink))
	mux.HandleFunc("DELETE /api/chats/{id}/services/{service}", hd(s.handleChatServiceUnlink))
	mux.HandleFunc("POST /api/tickets/{id}/services", hd(s.handleTicketServiceAdd))
	mux.HandleFunc("DELETE /api/tickets/{id}/services/{service}", hd(s.handleTicketServiceRemove))
	mux.HandleFunc("GET /api/ws", s.authed(s.handleWS))
}

func (s *Server) log() *slog.Logger {
	if s.Log != nil {
		return s.Log
	}
	return slog.Default()
}

// ---- helper ----

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

// readJSON mewajibkan Content-Type JSON: browser tidak bisa mengirim itu lintas-situs
// tanpa preflight, jadi ini sekaligus perlindungan CSRF untuk request POST.
func readJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		writeErr(w, http.StatusUnsupportedMediaType, "Content-Type harus application/json")
		return false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		writeErr(w, http.StatusBadRequest, "JSON tidak valid")
		return false
	}
	return true
}

func isTrustedProxy(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	ip := net.ParseIP(host)
	return ip != nil && (ip.IsLoopback() || ip.IsPrivate())
}

func isHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return isTrustedProxy(r.RemoteAddr) && strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")), "https")
}

// SecurityHeaders menambahkan header pengaman HTTP standar pada semua respons.
func SecurityHeaders(next http.Handler) http.Handler {
	const appCSP = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data: blob:; media-src 'self' blob:; frame-src 'self'; " +
		"connect-src 'self' ws: wss:; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'self'"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "SAMEORIGIN")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		if isHTTPS(r) {
			h.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		if !strings.HasPrefix(r.URL.Path, "/api/media/") {
			h.Set("Content-Security-Policy", appCSP)
		}
		next.ServeHTTP(w, r)
	})
}

func clientIP(r *http.Request) string {
	if isTrustedProxy(r.RemoteAddr) {
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			var fallback string
			for i := len(parts) - 1; i >= 0; i-- {
				cand := strings.TrimSpace(parts[i])
				ip := net.ParseIP(cand)
				if ip == nil {
					continue
				}
				if fallback == "" {
					fallback = ip.String()
				}
				if !ip.IsLoopback() && !ip.IsPrivate() {
					return ip.String()
				}
			}
			if fallback != "" {
				return fallback
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (s *Server) authed(h authedHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost &&
			!strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") &&
			r.Header.Get("X-Requested-With") != "fetch" {
			writeErr(w, http.StatusForbidden, "permintaan POST harus application/json atau X-Requested-With")
			return
		}
		c, err := r.Cookie(cookieName)
		if err != nil || c.Value == "" {
			writeErr(w, http.StatusUnauthorized, "belum login")
			return
		}
		a, err := s.Store.AgentBySession(r.Context(), auth.HashToken(c.Value))
		if err != nil {
			if errors.Is(err, model.ErrNotFound) {
				writeErr(w, http.StatusUnauthorized, "sesi tidak valid atau kedaluwarsa")
				return
			}
			s.log().Error("cek sesi gagal", "err", err)
			writeErr(w, http.StatusInternalServerError, "kesalahan server")
			return
		}
		h(w, r, a)
	}
}

// onlyRoles menolak (403) peran di luar daftar.
func (s *Server) onlyRoles(h authedHandler, roles ...string) authedHandler {
	return func(w http.ResponseWriter, r *http.Request, a *model.Agent) {
		for _, role := range roles {
			if a.Role == role {
				h(w, r, a)
				return
			}
		}
		writeErr(w, http.StatusForbidden, "peran Anda tidak diizinkan untuk aksi ini")
	}
}

func (s *Server) chatID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeErr(w, http.StatusBadRequest, "id chat tidak valid")
		return 0, false
	}
	return id, true
}

// dateRange mengubah ?from=YYYY-MM-DD&to=YYYY-MM-DD (zona waktu aplikasi, keduanya
// inklusif) menjadi batas waktu absolut: from inklusif, to eksklusif.
func (s *Server) dateRange(r *http.Request) (from, to *time.Time, err error) {
	q := r.URL.Query()
	if v := q.Get("from"); v != "" {
		d, e := time.ParseInLocation("2006-01-02", v, s.Loc)
		if e != nil {
			return nil, nil, fmt.Errorf("from harus berformat YYYY-MM-DD")
		}
		from = &d
	}
	if v := q.Get("to"); v != "" {
		d, e := time.ParseInLocation("2006-01-02", v, s.Loc)
		if e != nil {
			return nil, nil, fmt.Errorf("to harus berformat YYYY-MM-DD")
		}
		d = d.AddDate(0, 0, 1)
		to = &d
	}
	if from != nil && to != nil && !from.Before(*to) {
		return nil, nil, fmt.Errorf("from tidak boleh setelah to")
	}
	return from, to, nil
}

func intParam(r *http.Request, key string, def, min, max int) int {
	v, err := strconv.Atoi(r.URL.Query().Get(key))
	if err != nil {
		return def
	}
	if v < min {
		return min
	}
	if v > max {
		return max
	}
	return v
}

func int64Param(r *http.Request, key string) int64 {
	v, _ := strconv.ParseInt(r.URL.Query().Get(key), 10, 64)
	if v < 0 {
		return 0
	}
	return v
}

// ---- auth ----

func sessionCookie(r *http.Request, value string, expires time.Time, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     cookieName,
		Value:    value,
		Path:     "/",
		Expires:  expires,
		MaxAge:   maxAge,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   isHTTPS(r),
	}
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if len(in.Password) > 1024 {
		writeErr(w, http.StatusBadRequest, "password terlalu panjang")
		return
	}
	username := strings.ToLower(strings.TrimSpace(in.Username))
	ip := clientIP(r)
	key := ip + "|" + username
	ipKey := "ip|" + ip
	if !s.limiter.allow(key, maxFails) || !s.limiter.allow(ipKey, maxIPFails) {
		w.Header().Set("Retry-After", "600")
		writeErr(w, http.StatusTooManyRequests, "terlalu banyak percobaan, coba lagi beberapa menit lagi")
		return
	}

	agent, hash, err := s.Store.AgentForLogin(r.Context(), username)
	if err != nil {
		if !errors.Is(err, model.ErrNotFound) {
			s.log().Error("login: cari agent gagal", "err", err)
			writeErr(w, http.StatusInternalServerError, "kesalahan server")
			return
		}
		// samakan waktu proses agar username yang ada/tidak ada sulit dibedakan
		s.dummyOnce.Do(func() { s.dummyHash, _ = auth.HashPassword("dummy") })
		auth.VerifyPassword(s.dummyHash, in.Password)
		s.limiter.fail(key)
		s.limiter.fail(ipKey)
		writeErr(w, http.StatusUnauthorized, "username atau password salah")
		return
	}
	if !auth.VerifyPassword(hash, in.Password) {
		s.limiter.fail(key)
		s.limiter.fail(ipKey)
		writeErr(w, http.StatusUnauthorized, "username atau password salah")
		return
	}
	s.limiter.reset(key)
	s.limiter.reset(ipKey)

	token, tokenHash, err := auth.NewSessionToken()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "kesalahan server")
		return
	}
	expires := time.Now().Add(sessionTTL)
	if err := s.Store.CreateSession(r.Context(), agent.ID, tokenHash, expires); err != nil {
		s.log().Error("login: simpan sesi gagal", "err", err)
		writeErr(w, http.StatusInternalServerError, "kesalahan server")
		return
	}
	http.SetCookie(w, sessionCookie(r, token, expires, 0))
	s.handleMe(w, r, agent)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request, _ *model.Agent) {
	if c, err := r.Cookie(cookieName); err == nil {
		_ = s.Store.DeleteSession(r.Context(), auth.HashToken(c.Value))
	}
	http.SetCookie(w, sessionCookie(r, "", time.Unix(0, 0), -1))
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request, a *model.Agent) {
	navLogo := ""
	if st, err := s.Store.GetSettings(r.Context()); err == nil {
		navLogo = st.NavLogo
	}
	waAvatarURL := ""
	if s.Gateway != nil {
		if own, ok := s.Gateway.(interface{ OwnerJID() string }); ok {
			if jid := own.OwnerJID(); jid != "" {
				waAvatarURL = "/api/pictures/" + url.PathEscape(jid) + "?hd=1"
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"id": a.ID, "username": a.Username, "name": a.Name, "role": a.Role,
		"avatar_url":    a.AvatarURL,
		"wa_avatar_url": waAvatarURL,
		"timezone":      s.Loc.String(),
		"nav_logo":      navLogo,
	})
}

func (s *Server) handleGetAvatars(w http.ResponseWriter, _ *http.Request, _ *model.Agent) {
	animals := []struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		URL  string `json:"url"`
	}{
		{"lion", "Singa", "/avatars/lion.svg"},
		{"tiger", "Harimau", "/avatars/tiger.svg"},
		{"bear", "Beruang", "/avatars/bear.svg"},
		{"panda", "Panda", "/avatars/panda.svg"},
		{"koala", "Koala", "/avatars/koala.svg"},
		{"fox", "Rubah", "/avatars/fox.svg"},
		{"rabbit", "Kelinci", "/avatars/rabbit.svg"},
		{"cat", "Kucing", "/avatars/cat.svg"},
		{"dog", "Anjing", "/avatars/dog.svg"},
		{"wolf", "Serigala", "/avatars/wolf.svg"},
		{"monkey", "Monyet", "/avatars/monkey.svg"},
		{"owl", "Burung Hantu", "/avatars/owl.svg"},
		{"penguin", "Pinguin", "/avatars/penguin.svg"},
		{"eagle", "Elang", "/avatars/eagle.svg"},
		{"duck", "Bebek", "/avatars/duck.svg"},
		{"frog", "Katak", "/avatars/frog.svg"},
		{"deer", "Rusa", "/avatars/deer.svg"},
		{"elephant", "Gajah", "/avatars/elephant.svg"},
		{"giraffe", "Jerapah", "/avatars/giraffe.svg"},
		{"zebra", "Zebra", "/avatars/zebra.svg"},
		{"hedgehog", "Landak", "/avatars/hedgehog.svg"},
		{"dolphin", "Lumba-lumba", "/avatars/dolphin.svg"},
		{"whale", "Paus", "/avatars/whale.svg"},
		{"turtle", "Kura-kura", "/avatars/turtle.svg"},
	}
	writeJSON(w, http.StatusOK, map[string]any{"avatars": animals})
}

func (s *Server) handleUpdateProfile(w http.ResponseWriter, r *http.Request, a *model.Agent) {
	var body struct {
		Name      string `json:"name"`
		AvatarURL string `json:"avatar_url"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	body.Name = strings.TrimSpace(body.Name)
	body.AvatarURL = strings.TrimSpace(body.AvatarURL)
	if body.Name == "" && body.AvatarURL == "" {
		writeErr(w, http.StatusBadRequest, "tidak ada perubahan yang dikirim")
		return
	}
	if err := s.Store.UpdateAgentProfile(r.Context(), a.ID, body.Name, body.AvatarURL); err != nil {
		s.log().Error("update profil gagal", "err", err, "agent_id", a.ID)
		writeErr(w, http.StatusInternalServerError, "kesalahan server")
		return
	}
	if body.Name != "" {
		a.Name = body.Name
	}
	if body.AvatarURL != "" {
		a.AvatarURL = body.AvatarURL
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":     "ok",
		"name":       a.Name,
		"avatar_url": a.AvatarURL,
	})
}

func (s *Server) handleUpdateAvatar(w http.ResponseWriter, r *http.Request, a *model.Agent) {
	ct := r.Header.Get("Content-Type")
	var avatarURL string
	if strings.HasPrefix(ct, "multipart/form-data") {
		if err := r.ParseMultipartForm(5 << 20); err != nil { // maks 5MB
			writeErr(w, http.StatusBadRequest, "berkas terlalu besar (maks 5MB)")
			return
		}
		file, _, err := r.FormFile("avatar")
		if err != nil {
			file, _, err = r.FormFile("file")
		}
		if err != nil {
			writeErr(w, http.StatusBadRequest, "berkas gambar tidak ditemukan")
			return
		}
		defer file.Close()

		buf := make([]byte, 512)
		n, err := file.Read(buf)
		if err != nil && !errors.Is(err, io.EOF) {
			writeErr(w, http.StatusBadRequest, "gagal membaca berkas")
			return
		}
		mimeType := http.DetectContentType(buf[:n])
		if !strings.HasPrefix(mimeType, "image/") {
			writeErr(w, http.StatusBadRequest, "hanya berkas gambar yang diperbolehkan (PNG, JPG, WebP)")
			return
		}

		fullData, err := io.ReadAll(io.MultiReader(bytes.NewReader(buf[:n]), file))
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "gagal memproses gambar")
			return
		}
		if len(fullData) > 5<<20 {
			writeErr(w, http.StatusBadRequest, "berkas terlalu besar (maks 5MB)")
			return
		}
		avatarURL = fmt.Sprintf("data:%s;base64,%s", mimeType, base64.StdEncoding.EncodeToString(fullData))
	} else {
		var body struct {
			AvatarURL string `json:"avatar_url"`
		}
		if !readJSON(w, r, &body) {
			return
		}
		avatarURL = strings.TrimSpace(body.AvatarURL)
		if avatarURL == "" {
			writeErr(w, http.StatusBadRequest, "avatar_url wajib diisi")
			return
		}
	}

	if err := s.Store.UpdateAgentProfile(r.Context(), a.ID, "", avatarURL); err != nil {
		s.log().Error("update avatar gagal", "err", err, "agent_id", a.ID)
		writeErr(w, http.StatusInternalServerError, "kesalahan server")
		return
	}
	a.AvatarURL = avatarURL
	writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "avatar_url": avatarURL})
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request, a *model.Agent) {
	var body struct {
		OldPassword     string `json:"old_password"`
		NewPassword     string `json:"new_password"`
		ConfirmPassword string `json:"confirm_password"`
	}
	if !readJSON(w, r, &body) {
		return
	}
	body.OldPassword = strings.TrimSpace(body.OldPassword)
	body.NewPassword = strings.TrimSpace(body.NewPassword)
	body.ConfirmPassword = strings.TrimSpace(body.ConfirmPassword)

	if body.OldPassword == "" {
		writeErr(w, http.StatusBadRequest, "password saat ini wajib diisi")
		return
	}
	if len(body.NewPassword) < 6 {
		writeErr(w, http.StatusBadRequest, "password baru minimal 6 karakter")
		return
	}
	if body.NewPassword != body.ConfirmPassword {
		writeErr(w, http.StatusBadRequest, "konfirmasi password tidak cocok")
		return
	}

	currentHash, err := s.Store.GetAgentPasswordHash(r.Context(), a.ID)
	if err != nil {
		s.log().Error("ambil hash agent gagal", "err", err, "agent_id", a.ID)
		writeErr(w, http.StatusInternalServerError, "kesalahan server")
		return
	}
	if !auth.VerifyPassword(currentHash, body.OldPassword) {
		writeErr(w, http.StatusUnauthorized, "password saat ini salah")
		return
	}

	newHash, err := auth.HashPassword(body.NewPassword)
	if err != nil {
		s.log().Error("hash password baru gagal", "err", err)
		writeErr(w, http.StatusInternalServerError, "kesalahan server")
		return
	}

	var currentTokenHash string
	if c, err := r.Cookie(cookieName); err == nil && c.Value != "" {
		currentTokenHash = auth.HashToken(c.Value)
	}

	if err := s.Store.UpdateAgentPassword(r.Context(), a.ID, newHash, currentTokenHash); err != nil {
		s.log().Error("update password agent gagal", "err", err, "agent_id", a.ID)
		writeErr(w, http.StatusInternalServerError, "kesalahan server")
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "message": "password berhasil diubah"})
}

// ---- chat & pesan ----

func (s *Server) handleChats(w http.ResponseWriter, r *http.Request, a *model.Agent) {
	ct := r.URL.Query().Get("type")
	if ct != "personal" && ct != "group" {
		ct = ""
	}
	archived := r.URL.Query().Get("archived") == "1"
	unreadOnly := r.URL.Query().Get("unread") == "1"
	if s.Syncer != nil {
		// Selaraskan status baca dari HP di latar belakang (dibatasi jeda & satu putaran sekaligus);
		// hasilnya sampai ke UI lewat event realtime "chats".
		s.Syncer.TriggerReadSync()
	}
	chats, err := s.Store.ListChats(r.Context(), a.ID, r.URL.Query().Get("q"), ct, archived, unreadOnly, intParam(r, "limit", 200, 1, 500))
	if err != nil {
		s.log().Error("daftar chat gagal", "err", err)
		writeErr(w, http.StatusInternalServerError, "kesalahan server")
		return
	}
	if chats == nil {
		chats = []model.ChatSummary{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"chats": chats})
}

func (s *Server) handleChatFlags(w http.ResponseWriter, r *http.Request, _ *model.Agent) {
	id, ok := s.chatID(w, r)
	if !ok {
		return
	}
	var patch model.ChatFlagsPatch
	if !readJSON(w, r, &patch) {
		return
	}
	if patch.Pinned == nil && patch.Archived == nil && patch.Muted == nil {
		writeErr(w, http.StatusBadRequest, "pilih minimal satu opsi (pinned, archived, muted)")
		return
	}
	res, err := s.Store.UpdateChatFlags(r.Context(), id, patch)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "chat tidak ditemukan")
			return
		}
		s.log().Error("ubah penanda chat gagal", "chat", id, "err", err)
		writeErr(w, http.StatusInternalServerError, "kesalahan server")
		return
	}
	s.Hub.Publish(realtime.Event{Type: "chats", ChatID: id})
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleChatMembers(w http.ResponseWriter, r *http.Request, _ *model.Agent) {
	id, ok := s.chatID(w, r)
	if !ok {
		return
	}
	members, err := s.Store.ListGroupMembers(r.Context(), id, r.URL.Query().Get("q"),
		intParam(r, "limit", 200, 1, 1000), intParam(r, "offset", 0, 0, 1<<30))
	if err != nil {
		s.log().Error("anggota grup gagal", "chat", id, "err", err)
		writeErr(w, http.StatusInternalServerError, "kesalahan server")
		return
	}
	if members == nil {
		members = []model.GroupMember{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"members": members})
}

func (s *Server) handleChatDetail(w http.ResponseWriter, r *http.Request, _ *model.Agent) {
	id, ok := s.chatID(w, r)
	if !ok {
		return
	}
	d, err := s.Store.GetChatDetail(r.Context(), id)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "chat tidak ditemukan")
			return
		}
		s.log().Error("detail chat gagal", "chat", id, "err", err)
		writeErr(w, http.StatusInternalServerError, "kesalahan server")
		return
	}
	if d.Type == "group" && s.Gateway != nil && (r.URL.Query().Get("sync") == "1" || d.SyncedAt == nil || len(d.Members) == 0) {
		gctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		grp, gerr := s.Gateway.FetchGroupInfo(gctx, d.JID)
		cancel()
		if gerr != nil {
			s.log().Warn("sinkron detail grup gagal", "jid", d.JID, "err", gerr)
		} else if grp != nil {
			if _, serr := s.Store.SyncGroup(r.Context(), *grp); serr != nil {
				s.log().Warn("simpan detail grup gagal", "jid", d.JID, "err", serr)
			} else if d2, derr := s.Store.GetChatDetail(r.Context(), id); derr == nil {
				d = d2
			}
		}
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *Server) handleContacts(w http.ResponseWriter, r *http.Request, _ *model.Agent) {
	cs, err := s.Store.ListContacts(r.Context(), r.URL.Query().Get("q"),
		intParam(r, "limit", 200, 1, 1000), intParam(r, "offset", 0, 0, 1<<30))
	if err != nil {
		s.log().Error("daftar kontak gagal", "err", err)
		writeErr(w, http.StatusInternalServerError, "kesalahan server")
		return
	}
	if cs == nil {
		cs = []model.Contact{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"contacts": cs})
}

func (s *Server) handleSyncStatus(w http.ResponseWriter, _ *http.Request, _ *model.Agent) {
	if s.Syncer == nil {
		writeErr(w, http.StatusServiceUnavailable, "sinkronisasi tidak aktif")
		return
	}
	writeJSON(w, http.StatusOK, s.Syncer.Status())
}

func (s *Server) handleSyncStart(w http.ResponseWriter, _ *http.Request, a *model.Agent) {
	if s.Syncer == nil {
		writeErr(w, http.StatusServiceUnavailable, "sinkronisasi tidak aktif")
		return
	}
	started := s.Syncer.Start()
	s.log().Info("sinkron manual diminta", "agent", a.Username, "dimulai", started)
	writeJSON(w, http.StatusAccepted, map[string]any{"started": started})
}

func (s *Server) handleMessages(w http.ResponseWriter, r *http.Request, _ *model.Agent) {
	id, ok := s.chatID(w, r)
	if !ok {
		return
	}
	from, to, err := s.dateRange(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	mq := model.MessageQuery{
		ChatID:   id,
		From:     from,
		To:       to,
		BeforeID: int64Param(r, "before"),
		AfterID:  int64Param(r, "after"),
		AroundID: int64Param(r, "around_id"),
		Query:    strings.TrimSpace(r.URL.Query().Get("q")),
		Limit:    intParam(r, "limit", 100, 1, 500),
	}
	if mq.AroundID == 0 {
		mq.AroundID = int64Param(r, "around")
	}
	var msgs []model.Message
	var more, newer bool
	if mq.AroundID > 0 {
		msgs, more, newer, err = s.Store.MessagesAround(r.Context(), mq)
	} else {
		msgs, more, err = s.Store.Messages(r.Context(), mq)
	}
	if err != nil {
		s.log().Error("ambil pesan gagal", "chat", id, "err", err)
		writeErr(w, http.StatusInternalServerError, "kesalahan server")
		return
	}
	if msgs == nil {
		msgs = []model.Message{}
	}
	var waReadID int64
	if chat, cerr := s.Store.GetChat(r.Context(), id); cerr == nil {
		waReadID = chat.WAReadID
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"messages":   msgs,
		"has_more":   more,
		"has_newer":  newer,
		"wa_read_id": waReadID,
	})
}

func (s *Server) handleChatCalendar(w http.ResponseWriter, r *http.Request, _ *model.Agent) {
	id, ok := s.chatID(w, r)
	if !ok {
		return
	}
	if _, err := s.Store.GetChat(r.Context(), id); err != nil {
		if errors.Is(err, model.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "chat tidak ditemukan")
			return
		}
		s.log().Error("ambil chat gagal", "chat", id, "err", err)
		writeErr(w, http.StatusInternalServerError, "kesalahan server")
		return
	}
	days, err := s.Store.ChatDailyCounts(r.Context(), id, s.Loc.String())
	if err != nil {
		s.log().Error("kalender chat gagal", "chat", id, "err", err)
		writeErr(w, http.StatusInternalServerError, "kesalahan server")
		return
	}
	if days == nil {
		days = []model.CountRow{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"days": days})
}

func (s *Server) handleMessageSearch(w http.ResponseWriter, r *http.Request, _ *model.Agent) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeJSON(w, http.StatusOK, map[string]any{"messages": []model.MessageHit{}})
		return
	}
	ct := r.URL.Query().Get("type")
	if ct != "personal" && ct != "group" {
		ct = ""
	}
	hits, err := s.Store.SearchMessages(r.Context(), q, ct, intParam(r, "limit", 50, 1, 100))
	if err != nil {
		s.log().Error("cari pesan gagal", "err", err)
		writeErr(w, http.StatusInternalServerError, "kesalahan server")
		return
	}
	if hits == nil {
		hits = []model.MessageHit{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"messages": hits})
}

func (s *Server) handleExport(w http.ResponseWriter, r *http.Request, _ *model.Agent) {
	id, ok := s.chatID(w, r)
	if !ok {
		return
	}
	from, to, err := s.dateRange(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	chat, err := s.Store.GetChat(r.Context(), id)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "chat tidak ditemukan")
			return
		}
		s.log().Error("ambil chat gagal", "chat", id, "err", err)
		writeErr(w, http.StatusInternalServerError, "kesalahan server")
		return
	}
	msgs, more, err := s.Store.Messages(r.Context(), model.MessageQuery{
		ChatID: id, From: from, To: to, Limit: exportLimit, Ascending: true,
	})
	if err != nil {
		s.log().Error("export pesan gagal", "chat", id, "err", err)
		writeErr(w, http.StatusInternalServerError, "kesalahan server")
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = fmt.Fprint(w, FormatTranscript(*chat, msgs, from, to, s.Loc, more))
}

func (s *Server) handleSend(w http.ResponseWriter, r *http.Request, a *model.Agent) {
	if !s.SendEnabled {
		writeErr(w, http.StatusForbidden, "fitur kirim pesan sedang dinonaktifkan")
		return
	}
	id, ok := s.chatID(w, r)
	if !ok {
		return
	}
	var in struct {
		Text      string   `json:"text"`
		ReplyToID int64    `json:"reply_to_id"`
		Mentioned []string `json:"mentioned"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	text := strings.TrimSpace(in.Text)
	if text == "" {
		writeErr(w, http.StatusBadRequest, "teks kosong")
		return
	}
	if utf8.RuneCountInString(text) > maxSendRunes {
		writeErr(w, http.StatusBadRequest, fmt.Sprintf("teks terlalu panjang (maks %d karakter)", maxSendRunes))
		return
	}
	chat, err := s.Store.GetChat(r.Context(), id)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			writeErr(w, http.StatusNotFound, "chat tidak ditemukan")
			return
		}
		s.log().Error("ambil chat gagal", "chat", id, "err", err)
		writeErr(w, http.StatusInternalServerError, "kesalahan server")
		return
	}

	mentioned := parseMentionedJIDs(in.Mentioned)
	quotedKey, quotedText, replyRef, rerr := s.resolveReplyTo(r.Context(), chat, in.ReplyToID)
	if rerr != nil {
		writeErr(w, http.StatusBadRequest, "pesan yang dibalas tidak valid")
		return
	}

	var opts []gateway.SendOptions
	if quotedKey != nil || len(mentioned) > 0 {
		opts = append(opts, gateway.SendOptions{
			Quoted:     quotedKey,
			QuotedText: quotedText,
			Mentioned:  mentioned,
		})
	}
	waID, err := s.Gateway.SendText(r.Context(), chat.JID, text, opts...)
	if err != nil {
		s.log().Error("kirim pesan gagal", "chat", id, "agent", a.Username, "err", err)
		writeErr(w, http.StatusBadGateway, "gagal mengirim lewat WhatsApp: "+err.Error())
		return
	}
	if waID == "" {
		// Terkirim, tetapi id tidak terbaca; webhook send.message yang akan menyimpannya.
		writeJSON(w, http.StatusAccepted, map[string]string{"status": "sent"})
		return
	}

	chatType := gateway.ChatPersonal
	if chat.Type == string(gateway.ChatGroup) {
		chatType = gateway.ChatGroup
	}
	sv, err := s.Store.SaveOutgoing(r.Context(), gateway.Message{
		ChatJID:       chat.JID,
		ChatType:      chatType,
		WAMessageID:   waID,
		FromMe:        true,
		Type:          "text",
		Body:          text,
		MentionedJIDs: mentioned,
		Reply:         replyRef,
		SentAt:        time.Now().UTC(),
		Raw:           json.RawMessage(`{"source":"app"}`),
	}, a.ID)
	if err != nil {
		s.log().Error("simpan pesan keluar gagal", "chat", id, "err", err)
		writeJSON(w, http.StatusAccepted, map[string]string{"status": "sent"})
		return
	}
	s.Hub.Publish(realtime.Event{Type: "message", ChatID: sv.ChatID, MessageID: sv.ID})
	s.afterCSReply(r.Context(), id, a.ID, sv.ID)
	writeJSON(w, http.StatusOK, map[string]any{"status": "sent", "message_id": sv.ID})
}

// ---- realtime (WebSocket) ----

const (
	wsPingInterval = 25 * time.Second
	wsReadTimeout  = 65 * time.Second
)

func (s *Server) handleWS(w http.ResponseWriter, r *http.Request, a *model.Agent) {
	ch, cancel := s.Hub.Subscribe()
	defer cancel()

	ws, err := realtime.Upgrade(w, r)
	if err != nil {
		if errors.Is(err, realtime.ErrBadOrigin) {
			writeErr(w, http.StatusForbidden, "origin tidak diizinkan")
			return
		}
		writeErr(w, http.StatusBadRequest, "permintaan websocket tidak valid")
		return
	}
	defer ws.Close()

	readErr := make(chan error, 1)
	go func() {
		readErr <- ws.ReadLoop(wsReadTimeout)
	}()

	tick := time.NewTicker(wsPingInterval)
	defer tick.Stop()

	for {
		select {
		case <-s.Hub.Done():
			return
		case <-r.Context().Done():
			return
		case <-readErr:
			return
		case e := <-ch:
			if a.Role == model.RoleNOC && !e.NOC {
				if (e.Type != "message" && e.Type != "media" && e.Type != "updated") || e.ChatID == 0 || e.MessageID == 0 {
					continue
				}
				qctx, cancelQ := context.WithTimeout(r.Context(), 2*time.Second)
				ok, err := s.Store.MessageVisibleToNOC(qctx, e.ChatID, e.MessageID)
				cancelQ()
				if err != nil || !ok {
					continue
				}
			}
			b, err := json.Marshal(e)
			if err != nil {
				continue
			}
			if err := ws.WriteText(b); err != nil {
				return
			}
		case <-tick.C:
			if err := ws.WritePing(); err != nil {
				return
			}
		}
	}
}

// ---- pembatas percobaan login ----

type loginLimiter struct {
	mu    sync.Mutex
	fails map[string][]time.Time
}

const (
	maxFails   = 8
	maxIPFails = 25
	failWindow = 10 * time.Minute
)

func (l *loginLimiter) prune(key string, now time.Time) []time.Time {
	kept := l.fails[key][:0]
	for _, t := range l.fails[key] {
		if now.Sub(t) < failWindow {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		delete(l.fails, key)
		return nil
	}
	l.fails[key] = kept
	return kept
}

func (l *loginLimiter) allow(key string, limit int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.prune(key, time.Now())) < limit
}

func (l *loginLimiter) fail(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.fails == nil {
		l.fails = map[string][]time.Time{}
	}
	now := time.Now()
	if len(l.fails) >= 10000 { // bersihkan entri kedaluwarsa lebih dulu sebelum membatasi ukuran
		for k := range l.fails {
			l.prune(k, now)
		}
		if len(l.fails) >= 10000 {
			for k := range l.fails {
				delete(l.fails, k)
				if len(l.fails) < 9000 {
					break
				}
			}
		}
	}
	l.fails[key] = append(l.prune(key, now), now)
}

func (l *loginLimiter) reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.fails, key)
}
