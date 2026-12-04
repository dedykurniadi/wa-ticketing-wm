// Package gateway mengabstraksi koneksi ke gateway WhatsApp (Evolution, WAHA, dll).
// Bagian lain aplikasi hanya boleh bergantung pada paket ini, bukan pada format
// payload gateway tertentu.
package gateway

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

type ChatType string

const (
	ChatGroup    ChatType = "group"
	ChatPersonal ChatType = "personal"
)

// JIDAlias memetakan JID @lid ke JID nomor telepon @s.whatsapp.net.
type JIDAlias struct {
	LID   string
	Phone string
}

// ReplyRef adalah ringkasan pesan yang dibalas/dikutip.
type ReplyRef struct {
	WAID      string
	SenderJID string
	Type      string
	Body      string
}

// MessageEdit menyimpan pembaruan teks pesan yang diedit (baik plain protocolMessage
// maupun secretEncryptedMessage yang didekripsi memakai messageSecret pesan asli).
type MessageEdit struct {
	TargetWAID    string
	SenderJIDs    []string
	EncIV         []byte
	EncPayload    []byte
	Body          string
	HasBody       bool
	MentionedJIDs []string
}

// Message adalah pesan WhatsApp yang sudah dinormalisasi.
type Message struct {
	ChatJID       string
	ChatType      ChatType
	ChatName      string // kosong jika tidak diketahui (nama grup tidak ada di payload pesan)
	WAMessageID   string
	FromMe        bool
	SenderJID     string // kosong jika dikirim oleh kita sendiri
	SenderName    string
	Type          string // text, image, video, audio, document, sticker, location, contact, poll, unknown
	Body          string // teks atau caption
	AlbumID       string // ID pesan induk album jika gambar/video bagian dari album
	MentionedJIDs []string
	Aliases       []JIDAlias
	Reply            *ReplyRef
	Edit                *MessageEdit
	DeleteTargetWAID    string
	HDUpgradeTargetWAID string
	Reaction            *MessageReaction
	WAStatus         int    // 0=unknown/pending, 1=sent, 2=delivered, 3=read, 4=played
	SentAt        time.Time
	Raw           json.RawMessage // payload asli, untuk analisa/penyempurnaan parser
}

// MessageStatusUpdate adalah perubahan status pengiriman/baca pesan dari webhook gateway.
type MessageStatusUpdate struct {
	ChatJID     string
	WAMessageID string
	FromMe      bool
	Status      int // 0=unknown/pending, 1=sent, 2=delivered, 3=read, 4=played
}

// MessageReaction merepresentasikan event reaksi emoji WhatsApp terhadap satu pesan.
type MessageReaction struct {
	TargetWAID string
	SenderJID  string
	Emoji      string
	FromMe     bool
}

// Participant adalah anggota grup. JID memakai nomor telepon (@s.whatsapp.net)
// jika tersedia, selain itu ID apa adanya (mis. @lid).
type Participant struct {
	JID  string
	Role string // member | admin | superadmin
}

type Group struct {
	JID          string
	Name         string
	Owner        string
	Description  string
	PictureURL   string
	Size         int
	CreatedAt    time.Time // nol jika tidak diketahui
	Announce     bool
	Restrict     bool
	Participants []Participant
	Aliases      []JIDAlias
}

type Contact struct {
	JID        string
	LID        string // JID @lid pasangan jika diketahui (disimpan ke jid_aliases)
	Phone      string
	Name       string // nama tersimpan
	PushName   string // nama profil
	PictureURL string
}

// CleanJID menghapus sufiks perangkat (:device) dari JID WhatsApp.
func CleanJID(jid string) string {
	if i := strings.IndexByte(jid, ':'); i >= 0 {
		if at := strings.IndexByte(jid, '@'); at > i {
			return jid[:i] + jid[at:]
		}
	}
	return jid
}

// ChatSummaryInfo menyimpan info ringkas chat beserta jumlah pesan yang belum dibaca dari WhatsApp.
//
// UnreadCount TIDAK dapat diandalkan: Evolution v2.3.0 selalu mengisinya 0 walau chat belum dibaca.
// Sinyal baca yang andal adalah status pesan terakhir (LastStatus): READ/PLAYED berarti chat sudah
// dibuka di HP (Evolution tidak memancarkan webhook untuk ini pada grup).
type ChatSummaryInfo struct {
	JID           string
	UnreadCount   int
	LastMessageID string // key.id (wa_message_id) pesan terakhir di chat
	LastFromMe    bool   // true bila pesan terakhir dikirim oleh kita
	LastStatus    int    // level status pesan terakhir: 1 sent, 2 delivered, 3 read, 4 played; 0 = tidak diketahui
}

// PhoneFromJID mengembalikan nomor (angka saja) dari JID @s.whatsapp.net, selain itu "".
func PhoneFromJID(jid string) string {
	const suffix = "@s.whatsapp.net"
	if !strings.HasSuffix(jid, suffix) {
		return ""
	}
	n := strings.TrimSuffix(jid, suffix)
	if i := strings.IndexByte(n, ':'); i >= 0 { // buang sufiks perangkat
		n = n[:i]
	}
	return n
}

// SendOptions mengatur pesan yang dibalas (quote) dan daftar JID yang di-mention.
type SendOptions struct {
	Quoted     *MessageKey
	QuotedText string
	Mentioned  []string
}

// MediaUpload adalah lampiran yang dikirim. Kind: image | video | audio | document.
type MediaUpload struct {
	Kind       string
	Mime       string
	FileName   string
	Caption    string
	Data       []byte
	Quoted     *MessageKey
	QuotedText string
	Mentioned  []string
}

// MessageKey mengidentifikasi satu pesan di gateway.
type MessageKey struct {
	ChatJID     string
	WAMessageID string
	FromMe      bool
	SenderJID   string
}

type MediaFile struct {
	Mime     string
	FileName string
	Data     []byte
}

// MessageDelete menandai pesan yang dihapus (Delete for Everyone) di WhatsApp.
type MessageDelete struct {
	ChatJID    string
	TargetWAID string
	DeletedAt  time.Time
}

// Event adalah hasil parse satu webhook.
type Event struct {
	Name      string                // nama event ternormalisasi, mis. "messages.upsert"
	Instance  string
	Messages  []Message             // kosong untuk event yang bukan pesan atau pesan yang diabaikan
	Updates   []MessageStatusUpdate // terisi untuk event "messages.update"
	Deletes   []MessageDelete       // terisi untuk event "messages.delete"
	ReadChats []string              // JID chat yang ditandai terbaca di perangkat ("chats.update" unreadCount=0)
}

type Gateway interface {
	// ParseWebhook mengubah body webhook menjadi Event. Event yang tidak
	// didukung dikembalikan tanpa Messages dan tanpa error.
	ParseWebhook(body []byte) (*Event, error)

	// SendText mengirim teks ke chat (JID) dan mengembalikan ID pesan WhatsApp.
	SendText(ctx context.Context, chatJID, text string, opts ...SendOptions) (string, error)

	// SendReaction mengirim (atau menghapus jika emoji="") reaksi pada satu pesan.
	SendReaction(ctx context.Context, key MessageKey, emoji string) error

	// EditMessage mengubah teks pesan keluar yang sudah dikirim sebelumnya.
	EditMessage(ctx context.Context, key MessageKey, newText string) error

	// DeleteMessage menghapus pesan untuk semua peserta (Delete for Everyone).
	DeleteMessage(ctx context.Context, key MessageKey, participant string) error

	// GroupName mengambil nama (subject) grup dari gateway.
	GroupName(ctx context.Context, groupJID string) (string, error)

	// FetchGroups mengambil semua grup beserta anggotanya.
	FetchGroups(ctx context.Context) ([]Group, error)

	// FetchGroupInfo mengambil detail dan daftar anggota satu grup.
	FetchGroupInfo(ctx context.Context, groupJID string) (*Group, error)

	// FetchContacts mengambil kontak yang dikenal gateway.
	FetchContacts(ctx context.Context) ([]Contact, error)

	// FetchMessages menarik riwayat pesan terbaru mundur sampai batas since.
	FetchMessages(ctx context.Context, since time.Time, maxPages int) ([]Message, error)

	// SendMedia mengirim lampiran dan mengembalikan ID pesan WhatsApp.
	SendMedia(ctx context.Context, chatJID string, up MediaUpload) (string, error)

	// DownloadMedia mengambil berkas lampiran suatu pesan.
	DownloadMedia(ctx context.Context, key MessageKey) (*MediaFile, error)

	// FetchChats mengambil ringkasan chat dan status unread count dari gateway WhatsApp.
	FetchChats(ctx context.Context) ([]ChatSummaryInfo, error)

	// MarkRead mengirim tanda pesan sudah dibaca (centang biru) ke WhatsApp.
	MarkRead(ctx context.Context, keys []MessageKey) error
}
