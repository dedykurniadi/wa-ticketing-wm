// Package model berisi tipe data bersama antara store dan api (tanpa dependensi DB).
package model

import (
	"encoding/json"
	"errors"
	"time"
)

var ErrNotFound = errors.New("tidak ditemukan")

// ErrBadMessages: pesan yang ditautkan ke tiket tidak ada atau bukan milik chat tiket.
var ErrBadMessages = errors.New("pesan tidak ditemukan di chat ini")

const (
	RoleCS    = "cs" // helpdesk
	RoleNOC   = "noc"
	RoleAdmin = "admin"
)

var (
	ErrBadTransition = errors.New("perubahan status tidak diizinkan dari status sekarang")
	ErrNoteRequired  = errors.New("catatan pengecekan dasar wajib diisi (min. 5 karakter)")
	ErrBadAgent       = errors.New("agen tidak valid (harus helpdesk/admin yang aktif)")
	ErrBadCategory    = errors.New("kategori tidak ditemukan atau tidak aktif")
	ErrNotEscalated   = errors.New("tiket belum dieskalasi ke NOC")
	ErrEndMsgRequired = errors.New("pilih pesan akhir percakapan sebelum menyelesaikan tiket")
	ErrBadEndMessage  = errors.New("pesan akhir harus berada di chat tiket dan tidak sebelum pesan awal tiket")
	ErrBadService     = errors.New("layanan tidak ditemukan atau tidak aktif")
	ErrDuplicateCode  = errors.New("ID layanan sudah dipakai")
	ErrBadSettings    = errors.New("nilai pengaturan tidak valid")
	ErrBadContact     = errors.New("data kontak tidak valid")
	ErrForbiddenNote  = errors.New("tidak punya izin menghapus catatan ini")
)

// ticketTransitions: alur status yang sah.
var ticketTransitions = map[string][]string{
	"open":        {"in_progress", "closed"},
	"in_progress": {"escalated", "resolved", "closed"},
	"escalated":   {"in_progress", "resolved"},
	"resolved":    {"closed", "in_progress"},
	"closed":      {"in_progress"},
}

// NextStatuses: status tujuan yang boleh dari status from.
func NextStatuses(from string) []string {
	return append([]string{}, ticketTransitions[from]...)
}

func CanTransition(from, to string) bool {
	for _, s := range ticketTransitions[from] {
		if s == to {
			return true
		}
	}
	return false
}

type Agent struct {
	ID        int64  `json:"id"`
	Username  string `json:"username"`
	Name      string `json:"name"`
	Role      string `json:"role"`
	AvatarURL string `json:"avatar_url"`
}

type Chat struct {
	ID       int64  `json:"id"`
	JID      string `json:"jid"`
	Type     string `json:"type"`
	Name     string `json:"name"`
	WAReadID int64  `json:"wa_read_id,omitempty"`
	IsLeft   bool   `json:"is_left,omitempty"`
}

type ChatSummary struct {
	ID            int64        `json:"id"`
	JID           string       `json:"jid"`
	Type          string       `json:"type"`
	Name          string       `json:"name"`
	LastMessageAt *time.Time   `json:"last_message_at"`
	LastBody      string       `json:"last_body"`
	LastType      string       `json:"last_type"`
	LastFromMe    bool         `json:"last_from_me"`
	Unread        int          `json:"unread"`
	WAUnread      int          `json:"wa_unread"`
	MarkedUnread  bool         `json:"marked_unread"`
	PinnedAt      *time.Time   `json:"pinned_at,omitempty"`
	IsArchived    bool         `json:"is_archived"`
	IsMuted       bool         `json:"is_muted"`
	IsLeft        bool         `json:"is_left,omitempty"`
	Services      []ServiceRef `json:"services"`
}

// ChatFlagsPatch mengubah status sematkan (pin), arsip, atau bisukan pada sebuah chat.
type ChatFlagsPatch struct {
	Pinned   *bool `json:"pinned"`
	Archived *bool `json:"archived"`
	Muted    *bool `json:"muted"`
}

// ChatFlags adalah status pin, arsip, dan bisukan terkini milik satu chat.
type ChatFlags struct {
	ID         int64      `json:"id"`
	PinnedAt   *time.Time `json:"pinned_at,omitempty"`
	IsArchived bool       `json:"is_archived"`
	IsMuted    bool       `json:"is_muted"`
}

// ReplyInfo menyimpan metadata dan pratinjau pesan yang dibalas.
type ReplyInfo struct {
	ID        int64             `json:"id,omitempty"`
	WAID      string            `json:"wa_id"`
	SenderJID string            `json:"sender_jid,omitempty"`
	Sender    string            `json:"sender,omitempty"`
	Type      string            `json:"type"`
	Body      string            `json:"body"`
	Mentions  map[string]string `json:"mentions,omitempty"`
}

// ReactionCount adalah agregasi reaksi emoji pada sebuah pesan.
type ReactionCount struct {
	Emoji string `json:"emoji"`
	Count int    `json:"count"`
	Mine  bool   `json:"mine,omitempty"`
}

type Message struct {
	ID            int64             `json:"id"`
	ChatID        int64             `json:"chat_id"`
	WAMessageID   string            `json:"wa_message_id"`
	FromMe        bool              `json:"from_me"`
	SenderJID     string            `json:"sender_jid"`
	SenderName    string            `json:"sender_name"`
	Type          string            `json:"type"`
	Body          string            `json:"body"`
	OriginalBody  *string           `json:"original_body,omitempty"`
	AlbumID       string            `json:"album_id,omitempty"`
	MentionedJIDs []string          `json:"-"`
	Mentions      map[string]string `json:"mentions,omitempty"`
	Reply         *ReplyInfo        `json:"reply,omitempty"`
	SentAt        time.Time         `json:"sent_at"`
	EditedAt      *time.Time        `json:"edited_at,omitempty"`
	DeletedAt     *time.Time        `json:"deleted_at,omitempty"`
	AgentID     *int64      `json:"agent_id"`
	AgentName   string      `json:"agent_name"`
	Media       *MediaRef   `json:"media"` // nil jika bukan pesan bermedia
	WAStatus    int             `json:"wa_status"` // 0=unknown/pending, 1=sent, 2=delivered, 3=read, 4=played
	Tickets     []TicketRef     `json:"tickets"`
	EndTickets  []TicketRef     `json:"end_tickets,omitempty"`
	Reactions   []ReactionCount `json:"reactions,omitempty"`
}

// MessageHit adalah hasil pencarian pesan global beserta ringkasan chat induknya.
type MessageHit struct {
	Message
	ChatName string `json:"chat_name"`
	ChatJID  string `json:"chat_jid"`
	ChatType string `json:"chat_type"`
}

// AppSettings adalah pengaturan sistem yang dapat diubah admin.
type AppSettings struct {
	UnreadMode      string `json:"unread_mode"`       // shared | per_agent
	ReadReceiptMode string `json:"read_receipt_mode"` // on_reply | on_open | off
	NavLogo         string `json:"nav_logo"`          // kosong = default logo WATI (/favicon.svg)
}

// ReadMessageKey mengidentifikasi satu pesan masuk yang perlu ditandai dibaca di WhatsApp.
type ReadMessageKey struct {
	ID          int64
	WAMessageID string
	SenderJID   string
}

// MediaRef: metadata lampiran yang dikirim ke UI. Status: pending | ok | failed.
type MediaRef struct {
	ID       int64  `json:"id"`
	Kind     string `json:"kind"` // image | video | audio | document | sticker
	Status   string `json:"status"`
	Mime     string `json:"mime"`
	FileName string `json:"file_name"`
	Size     int64  `json:"size"`
}

// MediaInfo: metadata + lokasi file (untuk menyajikan file).
type MediaInfo struct {
	MediaRef
	Path string `json:"-"`
}

// MediaJob: lampiran yang perlu diunduh dari gateway.
type MediaJob struct {
	ID          int64
	MessageID   int64
	ChatID      int64
	ChatJID     string
	WAMessageID string
	FromMe      bool
	Kind        string
	Attempts    int
}

type PictureJob struct {
	JID string
	URL string
}

type Picture struct {
	Mime string
	SHA  string
	Data []byte
}

// SavedMessage adalah hasil menyimpan satu pesan.
type SavedMessage struct {
	ID       int64
	ChatID   int64
	Inserted bool // false = pesan sudah ada (duplikat)
	Edited   bool // true = pesan target diperbarui oleh pesan edit
	Deleted  bool // true = pesan target ditandai dihapus di WhatsApp
	Reaction bool // true = reaksi emoji pada pesan target diperbarui
	ChatJID  string
	ChatType string
	ChatName string // kosong jika nama chat belum diketahui

	MediaPending bool // true jika antrean unduh media dibuat untuk pesan ini
}

// MessageQuery: From inklusif, To eksklusif (batas waktu absolut).
// BeforeID/AfterID/AroundID adalah kursor berupa id pesan.
type MessageQuery struct {
	ChatID    int64
	From, To  *time.Time
	BeforeID  int64
	AfterID   int64
	AroundID  int64
	Query     string
	Limit     int
	Ascending bool
}

type Contact struct {
	JID        string `json:"jid"`
	Phone      string `json:"phone"`
	Name       string `json:"name"` // nama tampilan: nama kontak, atau nama profil
	PictureURL string `json:"picture_url"`
}

type ContactNote struct {
	ID         int64     `json:"id"`
	ContactJID string    `json:"contact_jid"`
	AgentID    int64     `json:"agent_id"`
	AgentName  string    `json:"agent_name"`
	Body       string    `json:"body"`
	CreatedAt  time.Time `json:"created_at"`
}

type ContactMediaItem struct {
	ID        int64     `json:"id"`
	MessageID int64     `json:"message_id"`
	ChatID    int64     `json:"chat_id"`
	Kind      string    `json:"kind"`
	Mime      string    `json:"mime"`
	FileName  string    `json:"file_name"`
	Size      int64     `json:"size_bytes"`
	SentAt    time.Time `json:"sent_at"`
}

type ContactDetail struct {
	JID          string             `json:"jid"`
	LID          string             `json:"lid,omitempty"`
	Phone        string             `json:"phone"`
	Name         string             `json:"name"`         // nama tersimpan / kontak
	PushName     string             `json:"push_name"`    // nama profil WA
	DisplayName  string             `json:"display_name"` // nama tampil gabungan
	PictureURL   string             `json:"picture_url"`
	Email        string             `json:"email"`
	City         string             `json:"city"`
	Bio          string             `json:"bio"`
	CustomerID   *int64             `json:"customer_id"`
	CustomerName string             `json:"customer_name"`
	Tags         []string           `json:"tags"`
	CreatedAt    time.Time          `json:"created_at"`
	UpdatedAt    time.Time          `json:"updated_at"`
	LastActiveAt *time.Time         `json:"last_active_at"`
	ChatID       *int64             `json:"chat_id"`
	CommonGroups []CommonGroup      `json:"common_groups"`
	Tickets      []Ticket           `json:"tickets"`
	Services     []ServiceRef       `json:"services"`
	Notes        []ContactNote      `json:"notes"`
	Media        []ContactMediaItem `json:"media"`
}

type ContactPatch struct {
	Name       string   `json:"name"`
	Phone      string   `json:"phone"`
	Email      string   `json:"email"`
	City       string   `json:"city"`
	Bio        string   `json:"bio"`
	CustomerID *int64   `json:"customer_id"`
	Tags       []string `json:"tags"`
}

type GroupMember struct {
	JID        string `json:"jid"`
	Phone      string `json:"phone"`
	Name       string `json:"name"`
	Role       string `json:"role"` // member | admin | superadmin
	PictureURL string `json:"picture_url"`
}

type CommonGroup struct {
	ID          int64  `json:"id"`
	JID         string `json:"jid"`
	Name        string `json:"name"`
	Role        string `json:"role"`
	MemberCount int    `json:"member_count"`
}

// ChatDetail: detail chat; untuk grup berisi info grup dan daftar anggota.
type ChatDetail struct {
	Chat
	ContactName  string        `json:"contact_name,omitempty"`
	PushName     string        `json:"push_name,omitempty"`
	Description  string        `json:"description"`
	OwnerJID     string        `json:"owner_jid"`
	OwnerName    string        `json:"owner_name"`
	PictureURL   string        `json:"picture_url"`
	CreatedAt    *time.Time    `json:"created_at"`
	MemberCount  int           `json:"member_count"`
	Announce     bool          `json:"announce"`
	RestrictEdit bool          `json:"restrict_edit"`
	SyncedAt     *time.Time    `json:"synced_at"`
	Members      []GroupMember `json:"members"`
	CommonGroups []CommonGroup `json:"common_groups,omitempty"`
}

// TicketRef: ringkasan tiket yang ditempel pada pesan.
type TicketRef struct {
	ID     int64  `json:"id"`
	Number string `json:"number"`
	Status string `json:"status"`
}

// DeletedTicket: info tiket yang baru dihapus agar realtime UI bisa menyegarkan badge pesan.
type DeletedTicket struct {
	ChatID     int64
	MessageIDs []int64
	Escalated  bool
}

type TicketCategory struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type Ticket struct {
	ID           int64      `json:"id"`
	Number       string     `json:"number"`
	ChatID       int64      `json:"chat_id"`
	ChatName     string     `json:"chat_name"`
	ChatJID      string     `json:"chat_jid"`
	ChatType     string     `json:"chat_type"`
	Title        string     `json:"title"`
	Description  string     `json:"description"`
	Status       string     `json:"status"`
	Priority     string     `json:"priority"`
	CategoryID   *int       `json:"category_id"`
	Category     string     `json:"category"`
	CreatedBy    int64      `json:"created_by"`
	CreatedName  string     `json:"created_by_name"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	ClosedAt     *time.Time `json:"closed_at"`
	MessageCount int        `json:"message_count"`

	AssigneeID     *int64       `json:"assignee_id"`
	AssigneeName   string       `json:"assignee_name"`
	EscalatedAt    *time.Time   `json:"escalated_at"`
	StartMessageID int64        `json:"start_message_id"`
	EndMessageID   *int64       `json:"end_message_id"`
	Collaborators  []AgentRef   `json:"collaborators"`
	NextStatuses   []string     `json:"next_statuses"`
	Unread         int          `json:"unread"` // pesan chat privat yang belum dibaca peminta
	Services       []ServiceRef `json:"services"`
}

// TicketChatPage adalah jendela percakapan WhatsApp milik tiket (dari pesan awal tiket
// hingga pesan akhir yang ditandai helpdesk, atau terus berjalan jika belum ditandai).
type TicketChatPage struct {
	Messages       []Message `json:"messages"`
	HasMore        bool      `json:"has_more"`
	HasNewer       bool      `json:"has_newer,omitempty"`
	StartMessageID int64     `json:"start_message_id"`
	EndMessageID   *int64    `json:"end_message_id"`
	Ended          bool      `json:"ended"`
}

// MultiPingDevice: perangkat yang dipantau oleh MultiPing.
type MultiPingDevice struct {
	Host      string     `json:"host"`
	Device    string     `json:"device"`
	Status    string     `json:"status"`
	DownSince *time.Time `json:"down_since,omitempty"`
	UpdatedAt time.Time  `json:"updated_at"`
}

// ServiceRef: layanan pelanggan beserta data pelanggannya.
type ServiceRef struct {
	ID         int64             `json:"id"`
	Code       string            `json:"code"`
	CustomerID int64             `json:"customer_id"`
	Customer   string            `json:"customer"`
	PICName    string            `json:"pic_name"`
	PICPhone   string            `json:"pic_phone"`
	Kind       string            `json:"kind"`
	Bandwidth  string            `json:"bandwidth"`
	Location   string            `json:"location"`
	IPAddress  string            `json:"ip_address"`
	Device     string            `json:"device"`
	Notes      string            `json:"notes"`
	Active     bool              `json:"active"`
	Devices    []MultiPingDevice `json:"devices,omitempty"`
	IsDown     bool              `json:"is_down"`
}

// ServiceInput: masukan buat/ubah layanan (juga baris impor CSV). Pelanggan dicari/dibuat dari nama.
type ServiceInput struct {
	Customer    string
	PICName     string
	PICPhone    string
	Code        string
	Kind        string
	Bandwidth   string
	Location    string
	IPAddress   string
	Device      string
	Notes       string
	Active      *bool     // nil = tidak diubah (default aktif saat dibuat)
	DeviceHosts *[]string // nil = tidak diubah; non-nil = ganti daftar perangkat MultiPing tertaut
}

type CustomerRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type AgentRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Role string `json:"role"`
}

type TicketEvent struct {
	ID        int64           `json:"id"`
	TicketID  int64           `json:"ticket_id"`
	AgentID   *int64          `json:"agent_id"`
	AgentName string          `json:"agent_name"`
	Kind      string          `json:"kind"`
	Data      json.RawMessage `json:"data"`
	CreatedAt time.Time       `json:"created_at"`
}

type ThreadMessage struct {
	ID        int64     `json:"id"`
	TicketID  int64     `json:"ticket_id"`
	AgentID   int64     `json:"agent_id"`
	AgentName string    `json:"agent_name"`
	AgentRole string    `json:"agent_role"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

type TicketDetail struct {
	Ticket
	Messages []Message `json:"messages"`
}

type TicketQuery struct {
	Status        string // kosong = semua; "active" = open + in_progress + escalated
	Priority      string // kosong = semua
	ChatID        int64
	Q             string
	Limit         int
	ServiceID     int64 // tiket yang menyangkut layanan ini
	MineAgentID   int64 // > 0 = hanya tiket dimana agent ini assignee atau kolaborator
	OnlyEscalated bool  // NOC: hanya tiket yang pernah dieskalasi
	ViewerID      int64 // untuk menghitung chat privat yang belum dibaca
}

type NewTicket struct {
	ChatID      int64
	Title       string
	Description string
	Priority    string
	CategoryID  *int
	MessageIDs  []int64
	ServiceIDs  []int64 // kosong + chat tepat punya satu layanan = layanan itu dipakai otomatis
	AgentID     int64
	Year        int
}

type TicketPatch struct {
	Title      *string
	Priority   *string
	CategoryID *int // 0 = hapus kategori
}

// ImportResult: hasil impor CSV layanan (juga untuk dry-run).
type ImportResult struct {
	DryRun  bool             `json:"dry_run"`
	Created int              `json:"created"`
	Updated int              `json:"updated"`
	Errors  []ImportRowError `json:"errors"`
}

type ImportRowError struct {
	Line int    `json:"line"`
	Msg  string `json:"msg"`
}

// ---- laporan (Fase 6) ----

type CountRow struct {
	Key   string `json:"key"`
	Count int    `json:"count"`
}

// DurationStats dalam detik; N = jumlah tiket yang punya nilai.
type DurationStats struct {
	N      int     `json:"n"`
	AvgSec float64 `json:"avg_sec"`
	P50Sec float64 `json:"p50_sec"`
	P90Sec float64 `json:"p90_sec"`
}

type AgentLoad struct {
	AgentID   int64  `json:"agent_id"`
	Name      string `json:"name"`
	Role      string `json:"role"`
	Created   int    `json:"created"`
	Assigned  int    `json:"assigned"`
	Resolved  int    `json:"resolved"`  // perubahan status ke resolved/closed oleh agen ini dalam periode
	Escalated int    `json:"escalated"` // eskalasi ke NOC yang dilakukan agen ini
	Thread    int    `json:"thread"`    // pesan chat privat dalam periode
}

type Report struct {
	From        string        `json:"from"` // YYYY-MM-DD inklusif, zona waktu aplikasi
	To          string        `json:"to"`
	Created     int           `json:"created"`
	StillActive int           `json:"still_active"` // status open/in_progress/escalated saat ini
	Escalated   int           `json:"escalated"`    // pernah dieskalasi
	ByStatus    []CountRow    `json:"by_status"`
	ByPriority  []CountRow    `json:"by_priority"`
	ByCategory  []CountRow    `json:"by_category"`
	ByCustomer  []CountRow    `json:"by_customer"`
	ByService   []CountRow    `json:"by_service"`
	PerDay      []CountRow    `json:"per_day"`
	FirstResp   DurationStats `json:"first_response"`
	Resolution  DurationStats `json:"resolution"`
	Agents      []AgentLoad   `json:"agents"`
}

type TicketExportRow struct {
	Number, Title, Status, Priority, Category, Customers, Services, Assignee, CreatedBy, Chat string
	CreatedAt                                                                                 string
	FirstResponseSec, ResolutionSec                                                           *float64
	Escalated                                                                                 bool
}

type SystemDBStats struct {
	SizeBytes int64 `json:"size_bytes"`
	Chats     int64 `json:"chats"`
	Messages  int64 `json:"messages"`
	Contacts  int64 `json:"contacts"`
	Tickets   int64 `json:"tickets"`
}

type SystemMediaDBStats struct {
	OK      int64 `json:"ok"`
	Pending int64 `json:"pending"`
	Failed  int64 `json:"failed"`
}

type SystemDailyStats struct {
	Date          string `json:"date"`
	Total         int64  `json:"total"`
	Incoming      int64  `json:"incoming"`
	OutgoingWATI  int64  `json:"outgoing_wati"`
	OutgoingApp   int64  `json:"outgoing_app"`
	Media         int64  `json:"media"`
	Edited        int64  `json:"edited"`
	Deleted       int64  `json:"deleted"`
	ActiveChats   int64  `json:"active_chats"`
	ActiveGroups  int64  `json:"active_groups"`
	TicketsOpened int64  `json:"tickets_opened"`
	TicketsClosed int64  `json:"tickets_closed"`
}
