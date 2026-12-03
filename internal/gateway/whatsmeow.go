package gateway

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	qrcode "github.com/skip2/go-qrcode"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/appstate"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// WhatsmeowGateway mengimplementasikan Gateway dan WhatsAppManager langsung memakai go.mau.fi/whatsmeow
// tanpa container Evolution API terpisah.
type WhatsmeowGateway struct {
	container *sqlstore.Container
	cli       *whatsmeow.Client
	log       *slog.Logger

	// OnEvent dipanggil setiap ada event WhatsApp masuk (pesan, receipt, MarkChatAsRead, HistorySync).
	OnEvent func(*Event)
	// OnSync dipanggil saat koneksi baru terbuka atau history selesai ditarik agar grup/kontak tersinkron.
	OnSync func(event string)
	// LookupRaw mengambil kolom messages.raw untuk kebutuhan DownloadMedia.
	LookupRaw func(ctx context.Context, chatJID, waMessageID string) (json.RawMessage, error)

	mu         sync.RWMutex
	instance   string
	selfIDs    map[string]bool
	qrCode     string
	qrBase64   string
	qrCount    int
	qrRunning  bool
	qrCancel   context.CancelFunc
	lastConn   bool
	picChecked map[string]time.Time
}

var _ Gateway = (*WhatsmeowGateway)(nil)

// NewWhatsmeow membuka sqlstore PostgreSQL untuk menyimpan sesi & kunci whatsmeow, lalu menyiapkan client.
func NewWhatsmeow(ctx context.Context, databaseURL, instanceName string, log *slog.Logger) (*WhatsmeowGateway, error) {
	if log == nil {
		log = slog.Default()
	}
	if strings.TrimSpace(instanceName) == "" {
		instanceName = "wati-wm"
	}
	store.DeviceProps.Os = proto.String("WATI")

	container, err := sqlstore.New(ctx, "pgx", databaseURL, nil)
	if err != nil {
		return nil, fmt.Errorf("inisialisasi sqlstore whatsmeow: %w", err)
	}
	deviceStore, err := container.GetFirstDevice(ctx)
	if err != nil {
		return nil, fmt.Errorf("ambil device whatsmeow: %w", err)
	}

	g := &WhatsmeowGateway{
		container: container,
		log:       log,
		instance:  instanceName,
		selfIDs:   map[string]bool{},
	}
	g.initClient(deviceStore)
	return g, nil
}

func (g *WhatsmeowGateway) initClient(deviceStore *store.Device) {
	cli := whatsmeow.NewClient(deviceStore, nil)
	cli.AddEventHandler(g.handleRawEvent)
	g.mu.Lock()
	g.cli = cli
	g.mu.Unlock()
}

func (g *WhatsmeowGateway) client() *whatsmeow.Client {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.cli
}

// Connect menyambungkan client ke WhatsApp jika perangkat sudah pernah ditautkan.
// Jika belum tertaut, server tetap berjalan dan menunggu scan QR dari UI Settings -> WhatsApp.
func (g *WhatsmeowGateway) Connect(ctx context.Context) error {
	cli := g.client()
	if cli == nil || cli.Store.ID == nil {
		g.log.Info("whatsmeow: belum ada sesi tertaut; silakan scan QR melalui Settings -> WhatsApp")
		return nil
	}
	if err := cli.Connect(); err != nil {
		return fmt.Errorf("koneksi whatsmeow gagal: %w", err)
	}
	return nil
}

// Close memutus koneksi websocket whatsmeow dengan rapi.
func (g *WhatsmeowGateway) Close() {
	g.mu.Lock()
	cancel := g.qrCancel
	g.qrCancel = nil
	g.qrRunning = false
	cli := g.cli
	g.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if cli != nil {
		cli.Disconnect()
	}
}

// SetSelfJIDs mengisi daftar JID milik sendiri (opsional, untuk kompatibilitas konfigurasi).
func (g *WhatsmeowGateway) SetSelfJIDs(jids []string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.selfIDs = map[string]bool{}
	for _, j := range jids {
		if k := selfKey(j); k != "" {
			g.selfIDs[k] = true
		}
	}
}

// ResyncAppState memaksa whatsmeow menarik ulang snapshot App State (status baca/unread chat) dari WhatsApp.
func (g *WhatsmeowGateway) ResyncAppState(ctx context.Context) error {
	cli := g.client()
	if cli == nil || !cli.IsLoggedIn() || !cli.IsConnected() {
		return errors.New("whatsmeow belum terhubung")
	}
	for _, col := range []appstate.WAPatchName{
		appstate.WAPatchRegularLow,
		appstate.WAPatchRegularHigh,
		appstate.WAPatchRegular,
	} {
		if err := cli.FetchAppState(ctx, col, true, false); err != nil {
			return fmt.Errorf("resync app state %s: %w", col, err)
		}
	}
	return nil
}

// ---- WhatsAppManager (Settings -> WhatsApp & System Status) ----

func (g *WhatsmeowGateway) ActiveInstance() string {
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.instance
}

func (g *WhatsmeowGateway) SetActiveInstance(name string) {
	if name = strings.TrimSpace(name); name != "" {
		g.mu.Lock()
		g.instance = name
		g.mu.Unlock()
	}
}

func (g *WhatsmeowGateway) ConnectionState(_ context.Context, _ string) (string, error) {
	cli := g.client()
	if cli == nil {
		return "close", nil
	}
	if cli.IsLoggedIn() && cli.IsConnected() {
		return "open", nil
	}
	g.mu.RLock()
	qrRunning := g.qrRunning
	g.mu.RUnlock()
	if qrRunning || (cli.Store.ID != nil && cli.IsConnected()) {
		return "connecting", nil
	}
	return "close", nil
}

func (g *WhatsmeowGateway) FetchInstances(ctx context.Context) ([]InstanceInfo, error) {
	cli := g.client()
	st, _ := g.ConnectionState(ctx, g.ActiveInstance())
	info := InstanceInfo{
		ID:               "whatsmeow-primary",
		Name:             g.ActiveInstance(),
		ConnectionStatus: st,
		Integration:      "whatsmeow",
		IsActive:         true,
	}
	if cli != nil && cli.Store != nil {
		if cli.Store.ID != nil {
			info.OwnerJID = cli.Store.ID.ToNonAD().String()
		}
		info.ProfileName = cli.Store.PushName
	}
	return []InstanceInfo{info}, nil
}

func (g *WhatsmeowGateway) CreateInstance(ctx context.Context, name string) (*QRCodeResult, error) {
	if strings.TrimSpace(name) != "" {
		g.SetActiveInstance(name)
	}
	return g.ConnectInstance(ctx, g.ActiveInstance())
}

func (g *WhatsmeowGateway) ConnectInstance(ctx context.Context, _ string) (*QRCodeResult, error) {
	cli := g.client()
	if cli == nil {
		return nil, errors.New("client whatsmeow belum siap")
	}
	if cli.IsLoggedIn() && cli.IsConnected() {
		return &QRCodeResult{}, nil
	}
	if cli.Store.ID != nil {
		if err := cli.Connect(); err != nil {
			return nil, err
		}
		return &QRCodeResult{}, nil
	}

	g.mu.Lock()
	already := g.qrRunning
	code, b64, cnt := g.qrCode, g.qrBase64, g.qrCount
	g.mu.Unlock()

	if !already {
		if err := g.startQRFlow(); err != nil {
			return nil, err
		}
		// Tunggu sejenak agar QR pertama sempat terbit sebelum merespons HTTP.
		deadline := time.Now().Add(4 * time.Second)
		for time.Now().Before(deadline) {
			g.mu.RLock()
			code, b64, cnt = g.qrCode, g.qrBase64, g.qrCount
			g.mu.RUnlock()
			if b64 != "" {
				break
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(100 * time.Millisecond):
			}
		}
	}
	return &QRCodeResult{Code: code, Base64: b64, Count: cnt}, nil
}

func (g *WhatsmeowGateway) startQRFlow() error {
	cli := g.client()
	if cli == nil {
		return errors.New("client whatsmeow belum siap")
	}
	if cli.IsConnected() {
		cli.Disconnect()
	}

	qctx, cancel := context.WithCancel(context.Background())
	qrChan, err := cli.GetQRChannel(qctx)
	if err != nil {
		cancel()
		return fmt.Errorf("mulai QR channel: %w", err)
	}
	if err := cli.Connect(); err != nil {
		cancel()
		return fmt.Errorf("sambungkan untuk QR: %w", err)
	}

	g.mu.Lock()
	if g.qrCancel != nil {
		g.qrCancel()
	}
	g.qrCancel = cancel
	g.qrRunning = true
	g.qrCode = ""
	g.qrBase64 = ""
	g.qrCount = 0
	g.mu.Unlock()

	go func() {
		defer func() {
			cancel()
			g.mu.Lock()
			g.qrRunning = false
			g.qrCancel = nil
			g.mu.Unlock()
		}()
		for evt := range qrChan {
			switch evt.Event {
			case "code":
				png, perr := qrcode.Encode(evt.Code, qrcode.Medium, 256)
				b64 := ""
				if perr == nil {
					b64 = "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
				}
				g.mu.Lock()
				g.qrCode = evt.Code
				g.qrBase64 = b64
				g.qrCount++
				g.mu.Unlock()
			case "success":
				g.mu.Lock()
				g.qrCode = ""
				g.qrBase64 = ""
				g.mu.Unlock()
				g.log.Info("whatsmeow: QR berhasil discan dan tertaut")
				return
			default:
				g.log.Info("whatsmeow: QR selesai", "event", evt.Event)
				return
			}
		}
	}()
	return nil
}

func (g *WhatsmeowGateway) LogoutInstance(ctx context.Context, _ string) error {
	cli := g.client()
	if cli == nil {
		return nil
	}
	if cli.IsLoggedIn() {
		if err := cli.Logout(ctx); err != nil {
			g.log.Warn("whatsmeow logout dari server gagal, membersihkan sesi lokal", "err", err)
			_ = cli.Store.Delete(ctx)
		}
	} else if cli.Store != nil && cli.Store.ID != nil {
		_ = cli.Store.Delete(ctx)
	}
	cli.Disconnect()
	g.initClient(g.container.NewDevice())
	return nil
}

func (g *WhatsmeowGateway) DeleteInstance(ctx context.Context, name string) error {
	return g.LogoutInstance(ctx, name)
}

// ---- Gateway interface ----

func (g *WhatsmeowGateway) ParseWebhook(_ []byte) (*Event, error) {
	return &Event{}, nil
}

func parseTargetJID(raw string) (types.JID, error) {
	cleaned := CleanJID(strings.TrimSpace(raw))
	if cleaned == "" {
		return types.EmptyJID, errors.New("JID kosong")
	}
	return types.ParseJID(cleaned)
}

func (g *WhatsmeowGateway) buildContextInfo(opts SendOptions) *waE2E.ContextInfo {
	if opts.Quoted == nil && len(opts.Mentioned) == 0 {
		return nil
	}
	ci := &waE2E.ContextInfo{}
	if opts.Quoted != nil && opts.Quoted.WAMessageID != "" {
		ci.StanzaID = proto.String(opts.Quoted.WAMessageID)
		if opts.Quoted.ChatJID != "" {
			ci.RemoteJID = proto.String(CleanJID(opts.Quoted.ChatJID))
		}
		if opts.Quoted.FromMe {
			if cli := g.client(); cli != nil && cli.Store != nil && cli.Store.ID != nil {
				ci.Participant = proto.String(cli.Store.ID.ToNonAD().String())
			}
		} else if opts.Quoted.ChatJID != "" && !strings.HasSuffix(opts.Quoted.ChatJID, "@g.us") {
			ci.Participant = proto.String(CleanJID(opts.Quoted.ChatJID))
		}
		if opts.QuotedText != "" {
			ci.QuotedMessage = &waE2E.Message{Conversation: proto.String(opts.QuotedText)}
		}
	}
	if len(opts.Mentioned) > 0 {
		mentions := make([]string, 0, len(opts.Mentioned))
		for _, m := range opts.Mentioned {
			if m = CleanJID(strings.TrimSpace(m)); m != "" {
				mentions = append(mentions, m)
			}
		}
		ci.MentionedJID = mentions
	}
	return ci
}

func (g *WhatsmeowGateway) SendText(ctx context.Context, chatJID, text string, opts ...SendOptions) (string, error) {
	cli := g.client()
	if cli == nil || !cli.IsConnected() {
		return "", errors.New("whatsmeow belum terhubung")
	}
	to, err := parseTargetJID(chatJID)
	if err != nil {
		return "", err
	}
	var opt SendOptions
	if len(opts) > 0 {
		opt = opts[0]
	}
	var msg *waE2E.Message
	if ci := g.buildContextInfo(opt); ci != nil {
		msg = &waE2E.Message{
			ExtendedTextMessage: &waE2E.ExtendedTextMessage{
				Text:        proto.String(text),
				ContextInfo: ci,
			},
		}
	} else {
		msg = &waE2E.Message{Conversation: proto.String(text)}
	}
	resp, err := cli.SendMessage(ctx, to, msg)
	if err != nil {
		return "", fmt.Errorf("kirim pesan whatsmeow: %w", err)
	}
	return resp.ID, nil
}

func (g *WhatsmeowGateway) SendMedia(ctx context.Context, chatJID string, up MediaUpload) (string, error) {
	cli := g.client()
	if cli == nil || !cli.IsConnected() {
		return "", errors.New("whatsmeow belum terhubung")
	}
	to, err := parseTargetJID(chatJID)
	if err != nil {
		return "", err
	}
	var mtype whatsmeow.MediaType
	switch up.Kind {
	case "image":
		mtype = whatsmeow.MediaImage
	case "video":
		mtype = whatsmeow.MediaVideo
	case "audio":
		mtype = whatsmeow.MediaAudio
	default:
		mtype = whatsmeow.MediaDocument
	}
	resp, err := cli.Upload(ctx, up.Data, mtype)
	if err != nil {
		return "", fmt.Errorf("upload media whatsmeow: %w", err)
	}
	ci := g.buildContextInfo(SendOptions{
		Quoted:     up.Quoted,
		QuotedText: up.QuotedText,
		Mentioned:  up.Mentioned,
	})
	var msg *waE2E.Message
	switch up.Kind {
	case "image":
		msg = &waE2E.Message{ImageMessage: &waE2E.ImageMessage{
			Caption:       proto.String(up.Caption),
			Mimetype:      proto.String(up.Mime),
			URL:           proto.String(resp.URL),
			DirectPath:    proto.String(resp.DirectPath),
			MediaKey:      resp.MediaKey,
			FileEncSHA256: resp.FileEncSHA256,
			FileSHA256:    resp.FileSHA256,
			FileLength:    proto.Uint64(resp.FileLength),
			ContextInfo:   ci,
		}}
	case "video":
		msg = &waE2E.Message{VideoMessage: &waE2E.VideoMessage{
			Caption:       proto.String(up.Caption),
			Mimetype:      proto.String(up.Mime),
			URL:           proto.String(resp.URL),
			DirectPath:    proto.String(resp.DirectPath),
			MediaKey:      resp.MediaKey,
			FileEncSHA256: resp.FileEncSHA256,
			FileSHA256:    resp.FileSHA256,
			FileLength:    proto.Uint64(resp.FileLength),
			ContextInfo:   ci,
		}}
	case "audio":
		msg = &waE2E.Message{AudioMessage: &waE2E.AudioMessage{
			Mimetype:      proto.String(up.Mime),
			URL:           proto.String(resp.URL),
			DirectPath:    proto.String(resp.DirectPath),
			MediaKey:      resp.MediaKey,
			FileEncSHA256: resp.FileEncSHA256,
			FileSHA256:    resp.FileSHA256,
			FileLength:    proto.Uint64(resp.FileLength),
			PTT:           proto.Bool(strings.Contains(up.Mime, "ogg")),
			ContextInfo:   ci,
		}}
	default:
		fn := up.FileName
		if fn == "" {
			fn = "dokumen"
		}
		msg = &waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{
			Caption:       proto.String(up.Caption),
			Title:         proto.String(fn),
			FileName:      proto.String(fn),
			Mimetype:      proto.String(up.Mime),
			URL:           proto.String(resp.URL),
			DirectPath:    proto.String(resp.DirectPath),
			MediaKey:      resp.MediaKey,
			FileEncSHA256: resp.FileEncSHA256,
			FileSHA256:    resp.FileSHA256,
			FileLength:    proto.Uint64(resp.FileLength),
			ContextInfo:   ci,
		}}
	}
	sresp, err := cli.SendMessage(ctx, to, msg)
	if err != nil {
		return "", fmt.Errorf("kirim media whatsmeow: %w", err)
	}
	return sresp.ID, nil
}

func (g *WhatsmeowGateway) DownloadMedia(ctx context.Context, key MessageKey) (*MediaFile, error) {
	cli := g.client()
	if cli == nil || !cli.IsConnected() {
		return nil, errors.New("whatsmeow belum terhubung")
	}
	if g.LookupRaw == nil {
		return nil, errors.New("LookupRaw belum dikonfigurasi")
	}
	raw, err := g.LookupRaw(ctx, key.ChatJID, key.WAMessageID)
	if err != nil {
		return nil, fmt.Errorf("ambil metadata media: %w", err)
	}
	var waMsg waE2E.Message
	if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal(raw, &waMsg); err != nil {
		return nil, fmt.Errorf("format raw bukan protobuf whatsmeow: %w", err)
	}
	unwrapped := unwrapMessage(&waMsg)
	data, err := cli.DownloadAny(ctx, unwrapped)
	if err != nil {
		return nil, fmt.Errorf("unduh media whatsmeow: %w", err)
	}
	mime, fname := extractMediaMeta(unwrapped)
	return &MediaFile{Mime: mime, FileName: fname, Data: data}, nil
}

func (g *WhatsmeowGateway) SendReaction(ctx context.Context, key MessageKey, emoji string) error {
	cli := g.client()
	if cli == nil || !cli.IsConnected() {
		return errors.New("whatsmeow belum terhubung")
	}
	chat, err := parseTargetJID(key.ChatJID)
	if err != nil {
		return err
	}
	var sender types.JID
	if key.FromMe && cli.Store != nil && cli.Store.ID != nil {
		sender = cli.Store.ID.ToNonAD()
	}
	msg := cli.BuildReaction(chat, sender, key.WAMessageID, emoji)
	_, err = cli.SendMessage(ctx, chat, msg)
	return err
}

func (g *WhatsmeowGateway) EditMessage(ctx context.Context, key MessageKey, newText string) error {
	cli := g.client()
	if cli == nil || !cli.IsConnected() {
		return errors.New("whatsmeow belum terhubung")
	}
	chat, err := parseTargetJID(key.ChatJID)
	if err != nil {
		return err
	}
	msg := cli.BuildEdit(chat, key.WAMessageID, &waE2E.Message{Conversation: proto.String(newText)})
	_, err = cli.SendMessage(ctx, chat, msg)
	return err
}

func (g *WhatsmeowGateway) DeleteMessage(ctx context.Context, key MessageKey, participant string) error {
	cli := g.client()
	if cli == nil || !cli.IsConnected() {
		return errors.New("whatsmeow belum terhubung")
	}
	chat, err := parseTargetJID(key.ChatJID)
	if err != nil {
		return err
	}
	sender := types.EmptyJID
	if participant != "" {
		if p, perr := parseTargetJID(participant); perr == nil {
			sender = p
		}
	} else if key.FromMe && cli.Store != nil && cli.Store.ID != nil {
		sender = cli.Store.ID.ToNonAD()
	}
	msg := cli.BuildRevoke(chat, sender, key.WAMessageID)
	_, err = cli.SendMessage(ctx, chat, msg)
	return err
}

func (g *WhatsmeowGateway) GroupName(ctx context.Context, groupJID string) (string, error) {
	grp, err := g.FetchGroupInfo(ctx, groupJID)
	if err != nil {
		return "", err
	}
	return grp.Name, nil
}

func (g *WhatsmeowGateway) FetchGroups(ctx context.Context) ([]Group, error) {
	cli := g.client()
	if cli == nil || !cli.IsLoggedIn() || !cli.IsConnected() {
		return nil, nil
	}
	joined, err := cli.GetJoinedGroups(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Group, 0, len(joined))
	for _, gi := range joined {
		out = append(out, g.toGatewayGroup(ctx, gi))
	}
	return out, nil
}

func (g *WhatsmeowGateway) FetchGroupInfo(ctx context.Context, groupJID string) (*Group, error) {
	cli := g.client()
	if cli == nil || !cli.IsLoggedIn() || !cli.IsConnected() {
		return nil, errors.New("whatsmeow belum terhubung")
	}
	jid, err := parseTargetJID(groupJID)
	if err != nil {
		return nil, err
	}
	gi, err := cli.GetGroupInfo(ctx, jid)
	if err != nil {
		return nil, err
	}
	grp := g.toGatewayGroup(ctx, gi)
	return &grp, nil
}

func (g *WhatsmeowGateway) toGatewayGroup(ctx context.Context, gi *types.GroupInfo) Group {
	cli := g.client()
	grp := Group{
		JID:         gi.JID.ToNonAD().String(),
		Name:        gi.Name,
		Description: gi.Topic,
		Size:        len(gi.Participants),
		CreatedAt:   gi.GroupCreated,
		Announce:    gi.IsAnnounce,
		Restrict:    gi.IsLocked,
	}
	if !gi.OwnerJID.IsEmpty() {
		grp.Owner = g.resolvePreferredJID(ctx, gi.OwnerJID, gi.OwnerPN)
	}
	if cli != nil && cli.IsConnected() {
		if pic, err := cli.GetProfilePictureInfo(ctx, gi.JID, &whatsmeow.GetProfilePictureParams{Preview: false}); err == nil && pic != nil {
			grp.PictureURL = pic.URL
		}
	}
	for _, p := range gi.Participants {
		role := "member"
		if p.IsSuperAdmin {
			role = "superadmin"
		} else if p.IsAdmin {
			role = "admin"
		}
		jidStr := g.resolvePreferredJID(ctx, p.JID, p.PhoneNumber)
		if p.LID.Server == types.HiddenUserServer && p.PhoneNumber.Server == types.DefaultUserServer {
			grp.Aliases = append(grp.Aliases, JIDAlias{
				LID:   p.LID.ToNonAD().String(),
				Phone: p.PhoneNumber.ToNonAD().String(),
			})
		} else if p.JID.Server == types.HiddenUserServer && p.PhoneNumber.Server == types.DefaultUserServer {
			grp.Aliases = append(grp.Aliases, JIDAlias{
				LID:   p.JID.ToNonAD().String(),
				Phone: p.PhoneNumber.ToNonAD().String(),
			})
		}
		grp.Participants = append(grp.Participants, Participant{JID: jidStr, Role: role})
	}
	return grp
}

func (g *WhatsmeowGateway) resolvePreferredJID(ctx context.Context, jid, pn types.JID) string {
	if !pn.IsEmpty() && pn.Server == types.DefaultUserServer {
		return pn.ToNonAD().String()
	}
	if jid.Server == types.HiddenUserServer {
		if cli := g.client(); cli != nil && cli.Store != nil && cli.Store.LIDs != nil {
			if resolved, err := cli.Store.LIDs.GetPNForLID(ctx, jid.ToNonAD()); err == nil && !resolved.IsEmpty() {
				return resolved.ToNonAD().String()
			}
		}
	}
	return jid.ToNonAD().String()
}

func (g *WhatsmeowGateway) FetchContacts(ctx context.Context) ([]Contact, error) {
	cli := g.client()
	if cli == nil || cli.Store == nil || cli.Store.ID == nil || cli.Store.Contacts == nil {
		return nil, nil
	}
	all, err := cli.Store.Contacts.GetAllContacts(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Contact, 0, len(all))
	for jid, info := range all {
		if jid.Server != types.DefaultUserServer && jid.Server != types.HiddenUserServer {
			continue
		}
		c := Contact{
			JID:      jid.ToNonAD().String(),
			Name:     info.FullName,
			PushName: info.PushName,
		}
		if c.Name == "" {
			c.Name = info.FirstName
		}
		if jid.Server == types.DefaultUserServer {
			c.Phone = jid.User
			if cli.Store.LIDs != nil {
				if lid, lerr := cli.Store.LIDs.GetLIDForPN(ctx, jid.ToNonAD()); lerr == nil && !lid.IsEmpty() {
					c.LID = lid.ToNonAD().String()
				}
			}
		}
		out = append(out, c)
	}
	return out, nil
}

// OwnerJID mengembalikan JID akun WhatsApp yang sedang login (atau string kosong jika belum terhubung).
func (g *WhatsmeowGateway) OwnerJID() string {
	cli := g.client()
	if cli == nil || cli.Store == nil || cli.Store.ID == nil {
		return ""
	}
	return cli.Store.ID.ToNonAD().String()
}

// FetchPictureURL mengambil URL foto profil untuk satu JID (kontak personal/grup).
// Bila kontak tidak punya foto atau dibatasi privasi, JID dicatat selama 24 jam agar tidak diulang terus.
func (g *WhatsmeowGateway) FetchPictureURL(ctx context.Context, jidStr string) (string, error) {
	cli := g.client()
	if cli == nil || !cli.IsLoggedIn() || !cli.IsConnected() {
		return "", errors.New("whatsmeow belum terhubung")
	}
	g.mu.RLock()
	last, seen := g.picChecked[jidStr]
	g.mu.RUnlock()
	if seen && time.Since(last) < 24*time.Hour {
		return "", nil
	}

	jid, err := parseTargetJID(jidStr)
	if err != nil {
		return "", err
	}
	pic, err := cli.GetProfilePictureInfo(ctx, jid, &whatsmeow.GetProfilePictureParams{Preview: false})
	if err != nil || pic == nil || pic.URL == "" {
		g.mu.Lock()
		if g.picChecked == nil {
			g.picChecked = make(map[string]time.Time)
		}
		g.picChecked[jidStr] = time.Now()
		g.mu.Unlock()
		return "", err
	}
	return pic.URL, nil
}

func (g *WhatsmeowGateway) FetchMessages(_ context.Context, _ time.Time, _ int) ([]Message, error) {
	// Pada whatsmeow, riwayat pesan dikirim oleh HP lewat event *events.HistorySync.
	return nil, nil
}

func (g *WhatsmeowGateway) FetchChats(ctx context.Context) ([]ChatSummaryInfo, error) {
	cli := g.client()
	if cli == nil || !cli.IsLoggedIn() || !cli.IsConnected() {
		return nil, nil
	}
	// Sinkronkan App State ringan agar event *events.MarkChatAsRead dari HP tetap mengalir.
	_ = cli.FetchAppState(ctx, appstate.WAPatchRegularLow, false, false)
	return nil, nil
}

func (g *WhatsmeowGateway) MarkRead(ctx context.Context, keys []MessageKey) error {
	cli := g.client()
	if cli == nil || !cli.IsConnected() {
		return errors.New("whatsmeow belum terhubung")
	}
	type groupKey struct {
		chat   string
		sender string
	}
	byGroup := make(map[groupKey][]types.MessageID)
	var order []groupKey
	for _, k := range keys {
		if k.ChatJID == "" || k.WAMessageID == "" || k.FromMe {
			continue
		}
		c := CleanJID(k.ChatJID)
		s := ""
		if strings.HasSuffix(c, "@g.us") && k.SenderJID != "" {
			s = CleanJID(k.SenderJID)
		}
		gk := groupKey{chat: c, sender: s}
		if _, ok := byGroup[gk]; !ok {
			order = append(order, gk)
		}
		byGroup[gk] = append(byGroup[gk], k.WAMessageID)
	}
	now := time.Now()
	for _, gk := range order {
		chat, err := parseTargetJID(gk.chat)
		if err != nil {
			continue
		}
		sender := types.EmptyJID
		if gk.sender != "" {
			if sj, err := parseTargetJID(gk.sender); err == nil {
				sender = sj
			}
		}
		if err := cli.MarkRead(ctx, byGroup[gk], now, chat, sender); err != nil {
			return err
		}
	}
	return nil
}
