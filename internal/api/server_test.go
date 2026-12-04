package api

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"wa-ticketing/internal/auth"
	"wa-ticketing/internal/gateway"
	"wa-ticketing/internal/logbuf"
	"wa-ticketing/internal/model"
	"wa-ticketing/internal/realtime"
	"wa-ticketing/internal/wabackup"
)

type fakeStore struct {
	agent    model.Agent
	hash     string
	sessions map[string]bool

	lastQuery   model.MessageQuery
	chat        model.Chat
	chatListQ   [2]string
	saved       []gateway.Message
	savedBy     int64
	contactQ    [3]any
	memberQ     [4]any

	messages map[int64]*model.Message
	medias   map[int64]*model.MediaInfo
	pictures map[string]*model.Picture
	attached []model.MediaInfo

	ticketErr error
	newTicket *model.NewTicket
	ticketQ   model.TicketQuery
	patch     *model.TicketPatch
	deletedID int64
	linked    []int64

	escalatedAt      *time.Time
	nocMedia         map[int64]bool
	nocMsgVisible    map[int64]bool
	viewer           int64
	statusTo         string
	statusNote       string
	endMsgID         *int64
	ticketChatPage   *model.TicketChatPage
	ticketChatQuery  model.MessageQuery
	ticketChatBadges bool
	assignee      *int64
	collab        int64
	collabRemoved int64
	threadBody    string
	threadAfter   int64
	readBy        int64

	svcIn      *model.ServiceInput
	svcSavedID int64
	imported   []model.ServiceInput
	importDry  bool
	linkedSvc  [3]int64 // chat, service, agent
	unlinked   [2]int64

	mpDevices []model.MultiPingDevice
	mpStatus  [3]string // host, device, status
	mpDownAt  *time.Time
	tSvcAdd    [3]int64
	tSvcDel    [3]int64

	msgs           []model.Message
	calDays        []model.CountRow
	calTZ          string
	searchHits     []model.MessageHit
	searchQ        string
	settings       model.AppSettings
	listAgentID    int64
	listUnreadOnly bool
	markedChatID   int64
	markedUpToID   int64
	markedUnreadID int64
	reactedMsgID   int64
	reactedEmoji   string
	editedMsgID    int64
	editedBody     string
	deletedMsgID   int64
	extraChats     map[int64]model.Chat
	unreadWAKeys   []model.ReadMessageKey
	waReadDoneID   atomic.Int64
	repFrom, repTo time.Time
	repTZ          string
}

func (f *fakeStore) TicketCategories(context.Context) ([]model.TicketCategory, error) {
	return []model.TicketCategory{{ID: 1, Name: "Gangguan"}}, nil
}
func (f *fakeStore) CreateTicket(_ context.Context, n model.NewTicket) (*model.Ticket, error) {
	if f.ticketErr != nil {
		return nil, f.ticketErr
	}
	f.newTicket = &n
	return &model.Ticket{ID: 1, Number: fmt.Sprintf("T-%d-0001", n.Year), ChatID: n.ChatID, Title: n.Title,
		Status: "open", Priority: n.Priority, MessageCount: len(n.MessageIDs)}, nil
}
func (f *fakeStore) GetTicket(_ context.Context, id int64) (*model.Ticket, error) {
	if id != 1 {
		return nil, model.ErrNotFound
	}
	t := model.Ticket{ID: 1, Number: "T-2026-0001", ChatID: f.chat.ID, Status: "open", EscalatedAt: f.escalatedAt}
	if f.escalatedAt != nil {
		t.Status = "escalated"
	}
	return &t, nil
}
func (f *fakeStore) TicketDetail(ctx context.Context, id, viewer int64) (*model.TicketDetail, error) {
	t, err := f.GetTicket(ctx, id)
	if err != nil {
		return nil, err
	}
	f.viewer = viewer
	return &model.TicketDetail{Ticket: *t, Messages: []model.Message{}}, nil
}
func (f *fakeStore) ChangeTicketStatus(_ context.Context, id, agent int64, to, note string, endMessageID *int64) (*model.Ticket, error) {
	if id != 1 {
		return nil, model.ErrNotFound
	}
	if f.ticketErr != nil {
		return nil, f.ticketErr
	}
	f.statusTo, f.statusNote, f.endMsgID = to, note, endMessageID
	return &model.Ticket{ID: 1, ChatID: f.chat.ID, Status: to, EndMessageID: endMessageID}, nil
}
func (f *fakeStore) SetTicketEndMessage(_ context.Context, id, _ int64, endMessageID *int64) (*model.Ticket, error) {
	if id != 1 {
		return nil, model.ErrNotFound
	}
	if f.ticketErr != nil {
		return nil, f.ticketErr
	}
	f.endMsgID = endMessageID
	return &model.Ticket{ID: 1, ChatID: f.chat.ID, Status: "escalated", EndMessageID: endMessageID}, nil
}
func (f *fakeStore) TicketChatMessages(_ context.Context, ticketID int64, q model.MessageQuery, onlyEscalatedBadges bool) (*model.TicketChatPage, error) {
	if ticketID != 1 {
		return nil, model.ErrNotFound
	}
	f.ticketChatQuery, f.ticketChatBadges = q, onlyEscalatedBadges
	if f.ticketChatPage != nil {
		return f.ticketChatPage, nil
	}
	return &model.TicketChatPage{
		Messages:       []model.Message{},
		StartMessageID: 1,
	}, nil
}
func (f *fakeStore) MessageVisibleToNOC(_ context.Context, _, messageID int64) (bool, error) {
	return f.nocMsgVisible[messageID], nil
}
func (f *fakeStore) SetAssignee(_ context.Context, id, _ int64, as *int64) (*model.Ticket, error) {
	if id != 1 {
		return nil, model.ErrNotFound
	}
	f.assignee = as
	return &model.Ticket{ID: 1, ChatID: f.chat.ID}, f.ticketErr
}
func (f *fakeStore) AddCollaborator(_ context.Context, id, _, agent int64) (*model.Ticket, error) {
	f.collab = agent
	return &model.Ticket{ID: id, ChatID: f.chat.ID}, f.ticketErr
}
func (f *fakeStore) RemoveCollaborator(_ context.Context, id, _, agent int64) (*model.Ticket, error) {
	f.collabRemoved = agent
	return &model.Ticket{ID: id, ChatID: f.chat.ID}, nil
}
func (f *fakeStore) ListHelpdeskAgents(context.Context) ([]model.AgentRef, error) {
	return []model.AgentRef{{ID: 5, Name: "Budi", Role: "cs"}}, nil
}
func (f *fakeStore) TicketEvents(context.Context, int64) ([]model.TicketEvent, error) {
	return []model.TicketEvent{{ID: 1, Kind: "created"}}, nil
}
func (f *fakeStore) AddThreadMessage(_ context.Context, id, agent int64, body string) (*model.ThreadMessage, error) {
	if f.ticketErr != nil {
		return nil, f.ticketErr
	}
	f.threadBody = body
	return &model.ThreadMessage{ID: 1, TicketID: id, AgentID: agent, Body: body}, nil
}
func (f *fakeStore) ThreadMessages(_ context.Context, _, after int64, _ int) ([]model.ThreadMessage, error) {
	f.threadAfter = after
	return []model.ThreadMessage{}, nil
}
func (f *fakeStore) MarkThreadRead(_ context.Context, _, agent int64) error {
	f.readBy = agent
	return nil
}
func (f *fakeStore) ListTickets(_ context.Context, q model.TicketQuery) ([]model.Ticket, error) {
	f.ticketQ = q
	return []model.Ticket{}, nil
}
func (f *fakeStore) UpdateTicket(_ context.Context, id, _ int64, p model.TicketPatch) (*model.Ticket, error) {
	if id != 1 {
		return nil, model.ErrNotFound
	}
	f.patch = &p
	return &model.Ticket{ID: 1, Number: "T-2026-0001", ChatID: f.chat.ID}, nil
}
func (f *fakeStore) DeleteTicket(_ context.Context, id int64) (model.DeletedTicket, error) {
	if id != 1 {
		return model.DeletedTicket{}, model.ErrNotFound
	}
	f.deletedID = id
	return model.DeletedTicket{ChatID: f.chat.ID, MessageIDs: []int64{4, 5}, Escalated: f.escalatedAt != nil}, nil
}
func (f *fakeStore) LinkTicketMessages(_ context.Context, id int64, ids []int64, _ int64) error {
	if id != 1 {
		return model.ErrNotFound
	}
	f.linked = ids
	return f.ticketErr
}

func (f *fakeStore) GetMessage(_ context.Context, id int64) (*model.Message, error) {
	if m, ok := f.messages[id]; ok {
		return m, nil
	}
	return nil, model.ErrNotFound
}
func (f *fakeStore) GetMedia(_ context.Context, id int64) (*model.MediaInfo, error) {
	if m, ok := f.medias[id]; ok {
		return m, nil
	}
	return nil, model.ErrNotFound
}
func (f *fakeStore) AttachMedia(_ context.Context, _ int64, kind, mime, fileName string, size int64, _, path string) (int64, error) {
	f.attached = append(f.attached, model.MediaInfo{
		MediaRef: model.MediaRef{Kind: kind, Mime: mime, FileName: fileName, Size: size, Status: "ok"}, Path: path})
	return 7, nil
}
func (f *fakeStore) MediaInEscalatedTicket(_ context.Context, id int64) (bool, error) {
	return f.nocMedia[id], nil
}
func (f *fakeStore) GetPicture(_ context.Context, jid string) (*model.Picture, error) {
	if p, ok := f.pictures[jid]; ok {
		return p, nil
	}
	return nil, model.ErrNotFound
}

func (f *fakeStore) AgentForLogin(_ context.Context, u string) (*model.Agent, string, error) {
	if u != f.agent.Username {
		return nil, "", model.ErrNotFound
	}
	return &f.agent, f.hash, nil
}
func (f *fakeStore) GetAgentPasswordHash(_ context.Context, agentID int64) (string, error) {
	if agentID == f.agent.ID {
		return f.hash, nil
	}
	return "", model.ErrNotFound
}
func (f *fakeStore) UpdateAgentPassword(_ context.Context, agentID int64, newHash string, _ string) error {
	if agentID == f.agent.ID {
		f.hash = newHash
		return nil
	}
	return model.ErrNotFound
}

func (f *fakeStore) UpdateAgentProfile(_ context.Context, agentID int64, name, avatarURL string) error {
	if agentID == f.agent.ID {
		if name != "" {
			f.agent.Name = name
		}
		if avatarURL != "" {
			f.agent.AvatarURL = avatarURL
		}
		return nil
	}
	return model.ErrNotFound
}
func (f *fakeStore) CreateSession(_ context.Context, _ int64, th string, _ time.Time) error {
	f.sessions[th] = true
	return nil
}
func (f *fakeStore) AgentBySession(_ context.Context, th string) (*model.Agent, error) {
	if f.sessions[th] {
		a := f.agent
		return &a, nil
	}
	return nil, model.ErrNotFound
}
func (f *fakeStore) DeleteSession(_ context.Context, th string) error {
	delete(f.sessions, th)
	return nil
}
func (f *fakeStore) ListChats(_ context.Context, agentID int64, q, chatType string, _ bool, unreadOnly bool, _ int) ([]model.ChatSummary, error) {
	f.listAgentID = agentID
	f.listUnreadOnly = unreadOnly
	f.chatListQ = [2]string{q, chatType}
	return nil, nil
}
func (f *fakeStore) MarkChatUnread(_ context.Context, chatID int64) error {
	if chatID != f.chat.ID {
		return model.ErrNotFound
	}
	f.markedUnreadID = chatID
	return nil
}
func (f *fakeStore) SetMessageReaction(_ context.Context, messageID int64, _, emoji string) error {
	if _, ok := f.messages[messageID]; !ok {
		return model.ErrNotFound
	}
	f.reactedMsgID = messageID
	f.reactedEmoji = emoji
	return nil
}
func (f *fakeStore) EditOutgoingMessage(_ context.Context, messageID int64, newBody string, _ []string) error {
	if _, ok := f.messages[messageID]; !ok {
		return model.ErrNotFound
	}
	f.editedMsgID = messageID
	f.editedBody = newBody
	return nil
}
func (f *fakeStore) MarkMessageDeletedByID(_ context.Context, messageID int64) error {
	if _, ok := f.messages[messageID]; !ok {
		return model.ErrNotFound
	}
	f.deletedMsgID = messageID
	return nil
}
func (f *fakeStore) UpdateChatFlags(_ context.Context, chatID int64, p model.ChatFlagsPatch) (*model.ChatFlags, error) {
	if chatID != f.chat.ID {
		return nil, model.ErrNotFound
	}
	now := time.Now()
	out := &model.ChatFlags{ID: chatID}
	if p.Pinned != nil && *p.Pinned {
		out.PinnedAt = &now
	}
	if p.Archived != nil {
		out.IsArchived = *p.Archived
	}
	if p.Muted != nil {
		out.IsMuted = *p.Muted
	}
	return out, nil
}
func (f *fakeStore) GetSettings(context.Context) (model.AppSettings, error) {
	if f.settings.UnreadMode == "" {
		return model.AppSettings{UnreadMode: "shared", ReadReceiptMode: "on_reply"}, nil
	}
	return f.settings, nil
}
func (f *fakeStore) SaveSettings(_ context.Context, _ int64, s model.AppSettings) (model.AppSettings, error) {
	if (s.UnreadMode != "shared" && s.UnreadMode != "per_agent") ||
		(s.ReadReceiptMode != "on_reply" && s.ReadReceiptMode != "on_open" && s.ReadReceiptMode != "off") {
		return model.AppSettings{}, model.ErrBadSettings
	}
	f.settings = s
	return s, nil
}
func (f *fakeStore) MarkChatRead(_ context.Context, chatID, _ int64, upToID int64) (bool, error) {
	if chatID != f.chat.ID {
		return false, model.ErrNotFound
	}
	f.markedChatID, f.markedUpToID = chatID, upToID
	return true, nil
}
func (f *fakeStore) UnreadIncomingForWA(_ context.Context, chatID int64) (string, []model.ReadMessageKey, error) {
	if chatID != f.chat.ID {
		return "", nil, model.ErrNotFound
	}
	return f.chat.JID, f.unreadWAKeys, nil
}
func (f *fakeStore) MarkWAReadDone(_ context.Context, _ int64, maxID int64) error {
	f.waReadDoneID.Store(maxID)
	return nil
}
func (f *fakeStore) SearchMessages(_ context.Context, q, _ string, _ int) ([]model.MessageHit, error) {
	f.searchQ = q
	return f.searchHits, nil
}
func (f *fakeStore) GetChat(_ context.Context, id int64) (*model.Chat, error) {
	if c, ok := f.extraChats[id]; ok {
		return &c, nil
	}
	if id != f.chat.ID {
		return nil, model.ErrNotFound
	}
	return &f.chat, nil
}
func (f *fakeStore) GetChatDetail(_ context.Context, id int64) (*model.ChatDetail, error) {
	if id != f.chat.ID {
		return nil, model.ErrNotFound
	}
	return &model.ChatDetail{
		Chat: f.chat, ContactName: "Dedy PT Maju", PushName: "Dedy K", Description: "Grup uji", MemberCount: 2,
		Members: []model.GroupMember{
			{JID: "6281@s.whatsapp.net", Phone: "6281", Name: "Dedy", Role: "superadmin"},
			{JID: "6282@s.whatsapp.net", Phone: "6282", Name: "Siti", Role: "member"},
		},
		CommonGroups: []model.CommonGroup{
			{ID: 10, JID: "120363@g.us", Name: "NOC Internal", Role: "admin", MemberCount: 5},
		},
	}, nil
}
func (f *fakeStore) SyncGroup(context.Context, gateway.Group) (int, error) { return 0, nil }
func (f *fakeStore) ListGroupMembers(_ context.Context, chatID int64, q string, limit, offset int) ([]model.GroupMember, error) {
	f.memberQ = [4]any{chatID, q, limit, offset}
	return []model.GroupMember{{JID: "6281@s.whatsapp.net", Phone: "6281", Name: "Dedy", Role: "superadmin"}}, nil
}
func (f *fakeStore) ListContacts(_ context.Context, q string, limit, offset int) ([]model.Contact, error) {
	f.contactQ = [3]any{q, limit, offset}
	return nil, nil
}
func (f *fakeStore) GetContactDetail(_ context.Context, jid string, _ int64) (*model.ContactDetail, error) {
	if jid == "missing@s.whatsapp.net" {
		return nil, model.ErrNotFound
	}
	return &model.ContactDetail{
		JID: jid, Phone: "6285249987168", Name: "Vanny Maulidya", PushName: "V", DisplayName: "Vanny Maulidya",
		Tags: []string{}, CommonGroups: []model.CommonGroup{}, Tickets: []model.Ticket{},
		Services: []model.ServiceRef{}, Notes: []model.ContactNote{}, Media: []model.ContactMediaItem{},
	}, nil
}
func (f *fakeStore) UpdateContact(_ context.Context, jid string, p model.ContactPatch) (*model.ContactDetail, error) {
	return &model.ContactDetail{JID: jid, Name: p.Name, Email: p.Email, City: p.City, Bio: p.Bio, Tags: p.Tags}, nil
}
func (f *fakeStore) DeleteContact(_ context.Context, jid string) error {
	if jid == "missing@s.whatsapp.net" {
		return model.ErrNotFound
	}
	return nil
}
func (f *fakeStore) AddContactNote(_ context.Context, jid string, agentID int64, body string) (*model.ContactNote, error) {
	return &model.ContactNote{ID: 1, ContactJID: jid, AgentID: agentID, AgentName: "Budi", Body: body}, nil
}
func (f *fakeStore) DeleteContactNote(context.Context, string, int64, int64, bool) error {
	return nil
}
func (f *fakeStore) EnsureContactChat(_ context.Context, jid string) (*model.Chat, error) {
	return &model.Chat{ID: 42, JID: jid, Type: "personal", Name: "Vanny Maulidya"}, nil
}
func (f *fakeStore) Messages(_ context.Context, q model.MessageQuery) ([]model.Message, bool, error) {
	f.lastQuery = q
	return f.msgs, false, nil
}
func (f *fakeStore) MessagesAround(_ context.Context, q model.MessageQuery) ([]model.Message, bool, bool, error) {
	f.lastQuery = q
	return f.msgs, true, true, nil
}
func (f *fakeStore) ChatDailyCounts(_ context.Context, chatID int64, tz string) ([]model.CountRow, error) {
	if chatID != f.chat.ID {
		return nil, model.ErrNotFound
	}
	f.calTZ = tz
	return f.calDays, nil
}
func (f *fakeStore) SystemStats(_ context.Context, date, tz string) (*model.SystemDBStats, *model.SystemMediaDBStats, *model.SystemDailyStats, []model.CountRow, error) {
	return &model.SystemDBStats{SizeBytes: 1024 * 1024, Chats: 5, Messages: 42, Contacts: 12, Tickets: 3},
		&model.SystemMediaDBStats{OK: 10, Pending: 1, Failed: 0},
		&model.SystemDailyStats{Date: date, Total: 8, Incoming: 5, OutgoingWATI: 2, OutgoingApp: 1, ActiveChats: 3},
		[]model.CountRow{{Key: date, Count: 8}},
		nil
}
func (f *fakeStore) SaveOutgoing(_ context.Context, m gateway.Message, agentID int64) (model.SavedMessage, error) {
	f.saved = append(f.saved, m)
	f.savedBy = agentID
	return model.SavedMessage{ID: 99, ChatID: f.chat.ID, Inserted: true}, nil
}

type fakeGateway struct {
	sentTo, sentText string
	sendOpts         []gateway.SendOptions
	id               string
	media            *gateway.MediaUpload
	mediaErr         error
	mu               sync.Mutex
	markedRead       []gateway.MessageKey
	reactedKey       gateway.MessageKey
	reactedEmoji     string
	editedKey        gateway.MessageKey
	editedText       string
	deletedKey       gateway.MessageKey
	deletedPart      string
}

func (g *fakeGateway) MarkRead(_ context.Context, keys []gateway.MessageKey) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.markedRead = append(g.markedRead, keys...)
	return nil
}

func (g *fakeGateway) marked() []gateway.MessageKey {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]gateway.MessageKey(nil), g.markedRead...)
}

func (g *fakeGateway) resetMarked() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.markedRead = nil
}

func (g *fakeGateway) SendMedia(_ context.Context, to string, up gateway.MediaUpload) (string, error) {
	g.sentTo = to
	g.media = &up
	return g.id, g.mediaErr
}
func (g *fakeGateway) DownloadMedia(context.Context, gateway.MessageKey) (*gateway.MediaFile, error) {
	return nil, errors.New("tidak dipakai")
}

func (g *fakeGateway) ParseWebhook([]byte) (*gateway.Event, error) { return &gateway.Event{}, nil }
func (g *fakeGateway) SendText(_ context.Context, to, text string, opts ...gateway.SendOptions) (string, error) {
	g.sentTo, g.sentText = to, text
	g.sendOpts = append([]gateway.SendOptions(nil), opts...)
	return g.id, nil
}

func (g *fakeGateway) SendReaction(_ context.Context, key gateway.MessageKey, emoji string) error {
	g.reactedKey, g.reactedEmoji = key, emoji
	return nil
}

func (g *fakeGateway) EditMessage(_ context.Context, key gateway.MessageKey, newText string) error {
	g.editedKey, g.editedText = key, newText
	return nil
}

func (g *fakeGateway) DeleteMessage(_ context.Context, key gateway.MessageKey, participant string) error {
	g.deletedKey, g.deletedPart = key, participant
	return nil
}
func (g *fakeGateway) GroupName(context.Context, string) (string, error) { return "", nil }
func (g *fakeGateway) FetchGroups(context.Context) ([]gateway.Group, error) {
	return nil, nil
}
func (g *fakeGateway) FetchGroupInfo(context.Context, string) (*gateway.Group, error) {
	return nil, nil
}
func (g *fakeGateway) FetchContacts(context.Context) ([]gateway.Contact, error) {
	return nil, nil
}
func (g *fakeGateway) FetchMessages(context.Context, time.Time, int) ([]gateway.Message, error) {
	return nil, nil
}
func (g *fakeGateway) FetchChats(context.Context) ([]gateway.ChatSummaryInfo, error) {
	return nil, nil
}

type env struct {
	srv   http.Handler
	store *fakeStore
	gw    *fakeGateway
	sv    *Server
}

func newEnv(t *testing.T) *env {
	t.Helper()
	hash, err := auth.HashPassword("pw-benar")
	if err != nil {
		t.Fatal(err)
	}
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Skip("tzdata tidak tersedia:", err)
	}
	st := &fakeStore{
		agent:    model.Agent{ID: 5, Username: "budi", Name: "Budi", Role: "cs"},
		hash:     hash,
		sessions: map[string]bool{},
		chat:     model.Chat{ID: 1, JID: "6281@s.whatsapp.net", Type: "personal", Name: "Dedy"},
	}
	gw := &fakeGateway{id: "WAID1"}
	mux := http.NewServeMux()
	sv := &Server{Store: st, Gateway: gw, Loc: loc, SendEnabled: true}
	sv.Routes(mux)
	return &env{srv: mux, store: st, gw: gw, sv: sv}
}

func (e *env) req(method, target, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	e.srv.ServeHTTP(w, r)
	return w
}

func (e *env) login(t *testing.T) *http.Cookie {
	t.Helper()
	w := e.req("POST", "/api/login", `{"username":"Budi","password":"pw-benar"}`, nil)
	if w.Code != 200 {
		t.Fatalf("login gagal: %d %s", w.Code, w.Body)
	}
	for _, c := range w.Result().Cookies() {
		if c.Name == cookieName {
			if !c.HttpOnly || c.Value == "" {
				t.Fatalf("cookie harus HttpOnly dan terisi: %+v", c)
			}
			return c
		}
	}
	t.Fatal("cookie sesi tidak ada")
	return nil
}

func TestAPIRequiresLogin(t *testing.T) {
	e := newEnv(t)
	for _, target := range []string{"/api/me", "/api/chats", "/api/chats/1/messages", "/api/messages/search?q=x", "/api/tickets/1/chat", "/api/ws"} {
		if w := e.req("GET", target, "", nil); w.Code != http.StatusUnauthorized {
			t.Errorf("%s tanpa login: %d", target, w.Code)
		}
	}
	bogus := &http.Cookie{Name: cookieName, Value: "ngawur"}
	if w := e.req("GET", "/api/me", "", bogus); w.Code != http.StatusUnauthorized {
		t.Errorf("cookie ngawur: %d", w.Code)
	}
}

func TestLoginFlow(t *testing.T) {
	e := newEnv(t)
	if w := e.req("POST", "/api/login", `{"username":"budi","password":"salah"}`, nil); w.Code != 401 {
		t.Errorf("password salah: %d", w.Code)
	}
	if w := e.req("POST", "/api/login", `{"username":"tidakada","password":"x"}`, nil); w.Code != 401 {
		t.Errorf("user tidak ada: %d", w.Code)
	}
	c := e.login(t) // username dinormalisasi (Budi -> budi)

	w := e.req("GET", "/api/me", "", c)
	var me map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &me)
	if w.Code != 200 || me["username"] != "budi" || me["timezone"] != "Asia/Jakarta" {
		t.Errorf("/api/me: %d %s", w.Code, w.Body)
	}

	if w := e.req("POST", "/api/logout", `{}`, c); w.Code != 200 {
		t.Errorf("logout: %d", w.Code)
	}
	if w := e.req("GET", "/api/me", "", c); w.Code != 401 {
		t.Errorf("setelah logout harus 401: %d", w.Code)
	}
}

func TestLoginRateLimit(t *testing.T) {
	e := newEnv(t)
	for i := 0; i < maxFails; i++ {
		e.req("POST", "/api/login", `{"username":"budi","password":"salah"}`, nil)
	}
	// Setelah gagal berulang, password yang benar pun ditolak sementara.
	if w := e.req("POST", "/api/login", `{"username":"budi","password":"pw-benar"}`, nil); w.Code != http.StatusTooManyRequests {
		t.Errorf("harus 429: %d", w.Code)
	}

	// X-Forwarded-For dari IP publik (bukan proxy tepercaya) tidak boleh mem-bypass limiter.
	r := httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"username":"budi","password":"pw-benar"}`))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-Forwarded-For", "1.2.3.4")
	r.RemoteAddr = "203.0.113.10:1234"
	if got := clientIP(r); got != "203.0.113.10" {
		t.Errorf("clientIP publik tidak boleh percaya XFF: %q", got)
	}
	r.RemoteAddr = "127.0.0.1:1234"
	if got := clientIP(r); got != "1.2.3.4" {
		t.Errorf("clientIP proxy lokal harus pakai XFF: %q", got)
	}
}

func TestMessageSearch(t *testing.T) {
	e := newEnv(t)
	c := e.login(t)

	w := e.req("GET", "/api/messages/search?q=+", "", c)
	if w.Code != 200 || e.store.searchQ != "" {
		t.Fatalf("search kosong: %d q=%q", w.Code, e.store.searchQ)
	}

	e.store.searchHits = []model.MessageHit{{
		Message:  model.Message{ID: 55, ChatID: 1, Body: "redaman tinggi"},
		ChatName: "Pelanggan A",
		ChatJID:  "6281@s.whatsapp.net",
		ChatType: "personal",
	}}
	w = e.req("GET", "/api/messages/search?q=+redaman+", "", c)
	if w.Code != 200 || e.store.searchQ != "redaman" {
		t.Fatalf("search: %d q=%q body=%s", w.Code, e.store.searchQ, w.Body)
	}
	var out struct {
		Messages []model.MessageHit `json:"messages"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	if len(out.Messages) != 1 || out.Messages[0].ID != 55 || out.Messages[0].ChatName != "Pelanggan A" {
		t.Errorf("hasil search salah: %+v", out.Messages)
	}
}

func TestPostRequiresJSONContentType(t *testing.T) {
	e := newEnv(t)
	r := httptest.NewRequest("POST", "/api/login", strings.NewReader(`username=budi&password=x`))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	e.srv.ServeHTTP(w, r)
	if w.Code != http.StatusUnsupportedMediaType {
		t.Errorf("form biasa harus ditolak: %d", w.Code)
	}
}

func TestMessagesDateFilterUsesJakartaDay(t *testing.T) {
	e := newEnv(t)
	c := e.login(t)

	w := e.req("GET", "/api/chats/1/messages?from=2026-03-10&to=2026-03-10", "", c)
	if w.Code != 200 {
		t.Fatalf("status %d: %s", w.Code, w.Body)
	}
	q := e.store.lastQuery
	wantFrom := time.Date(2026, 3, 9, 17, 0, 0, 0, time.UTC) // 10 Maret 00:00 WIB
	wantTo := time.Date(2026, 3, 10, 17, 0, 0, 0, time.UTC)  // 11 Maret 00:00 WIB (eksklusif)
	if q.ChatID != 1 || q.From == nil || q.To == nil || !q.From.Equal(wantFrom) || !q.To.Equal(wantTo) {
		t.Errorf("rentang salah: from=%v to=%v", q.From, q.To)
	}

	var out struct {
		Messages []any `json:"messages"`
		WAReadID int64 `json:"wa_read_id"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	if out.Messages == nil {
		t.Error("messages harus [] bukan null")
	}

	e.store.chat.WAReadID = 42
	w2 := e.req("GET", "/api/chats/1/messages", "", c)
	if w2.Code != 200 {
		t.Fatalf("status %d: %s", w2.Code, w2.Body)
	}
	_ = json.Unmarshal(w2.Body.Bytes(), &out)
	if out.WAReadID != 42 {
		t.Errorf("wa_read_id = %d, ingin 42", out.WAReadID)
	}
}

func TestMessagesParams(t *testing.T) {
	e := newEnv(t)
	c := e.login(t)
	e.req("GET", "/api/chats/1/messages?before=50&limit=9999&q=+redaman+", "", c)
	if e.store.lastQuery.BeforeID != 50 || e.store.lastQuery.Limit != 500 || e.store.lastQuery.Query != "redaman" {
		t.Errorf("before/limit/q: %+v", e.store.lastQuery)
	}
	for _, bad := range []string{"?from=10-03-2026", "?from=2026-03-11&to=2026-03-10", "?to=besok"} {
		if w := e.req("GET", "/api/chats/1/messages"+bad, "", c); w.Code != 400 {
			t.Errorf("%s harus 400, dapat %d", bad, w.Code)
		}
	}
	if w := e.req("GET", "/api/chats/abc/messages", "", c); w.Code != 400 {
		t.Errorf("id non-angka harus 400: %d", w.Code)
	}
}

func TestSend(t *testing.T) {
	e := newEnv(t)
	c := e.login(t)

	w := e.req("POST", "/api/chats/1/send", `{"text":"  sudah kami cek  "}`, c)
	if w.Code != 200 {
		t.Fatalf("send: %d %s", w.Code, w.Body)
	}
	if e.gw.sentTo != "6281@s.whatsapp.net" || e.gw.sentText != "sudah kami cek" {
		t.Errorf("gateway menerima: %q %q", e.gw.sentTo, e.gw.sentText)
	}
	if len(e.store.saved) != 1 || e.store.saved[0].WAMessageID != "WAID1" || !e.store.saved[0].FromMe || e.store.savedBy != 5 {
		t.Errorf("pesan keluar tidak tersimpan benar: %+v by=%d", e.store.saved, e.store.savedBy)
	}

	if w := e.req("POST", "/api/chats/1/send", `{"text":"   "}`, c); w.Code != 400 {
		t.Errorf("teks kosong: %d", w.Code)
	}
	if w := e.req("POST", "/api/chats/42/send", `{"text":"x"}`, c); w.Code != 404 {
		t.Errorf("chat tidak ada: %d", w.Code)
	}
	if w := e.req("POST", "/api/chats/1/send", `{"text":"x"}`, nil); w.Code != 401 {
		t.Errorf("tanpa login: %d", w.Code)
	}
}

func TestReadReceiptsAndSettings(t *testing.T) {
	e := newEnv(t)
	e.store.unreadWAKeys = []model.ReadMessageKey{{ID: 88, WAMessageID: "IN88"}}
	c := e.login(t) // role cs

	// Default on_reply: membuka chat menandai terbaca di app, TIDAK mengirim read receipt ke WA
	if w := e.req("POST", "/api/chats/1/read", `{"up_to_id":88}`, c); w.Code != 200 || e.store.markedUpToID != 88 {
		t.Fatalf("mark read: %d upTo=%d", w.Code, e.store.markedUpToID)
	}
	if len(e.gw.markedRead) != 0 {
		t.Fatalf("mode on_reply tidak boleh kirim read receipt saat buka chat: %+v", e.gw.markedRead)
	}

	// force_wa: menu klik kanan "Tandai sudah dibaca" tetap mengirim read receipt meski mode on_reply
	if w := e.req("POST", "/api/chats/1/read", `{"force_wa":true}`, c); w.Code != 200 || len(e.gw.marked()) != 1 || e.store.waReadDoneID.Load() != 88 {
		t.Fatalf("force_wa harus kirim read receipt: code=%d gw=%+v done=%d", w.Code, e.gw.marked(), e.store.waReadDoneID.Load())
	}
	e.gw.resetMarked()
	e.store.waReadDoneID.Store(0)

	// Saat CS membalas (SendEnabled=true, on_reply): read receipt dikirim ke WA di latar belakang
	if w := e.req("POST", "/api/chats/1/send", `{"text":"siap dicek"}`, c); w.Code != 200 {
		t.Fatalf("send: %d %s", w.Code, w.Body)
	}
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if len(e.gw.marked()) == 1 && e.store.waReadDoneID.Load() == 88 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if mk := e.gw.marked(); len(mk) != 1 || mk[0].WAMessageID != "IN88" || e.store.waReadDoneID.Load() != 88 {
		t.Errorf("read receipt on_reply tidak terkirim: gw=%+v done=%d", mk, e.store.waReadDoneID.Load())
	}

	// CS boleh baca /api/settings, tapi tidak boleh ubah (403)
	if w := e.req("GET", "/api/settings", "", c); w.Code != 200 {
		t.Errorf("CS get settings: %d", w.Code)
	}
	if w := e.req("PUT", "/api/settings", `{"unread_mode":"per_agent","read_receipt_mode":"on_open"}`, c); w.Code != 403 {
		t.Errorf("CS put settings harus 403, dapat %d", w.Code)
	}

	// Admin bisa ubah pengaturan & mode on_open mengirim read receipt saat buka chat
	e.store.agent.Role = model.RoleAdmin
	if w := e.req("PUT", "/api/settings", `{"unread_mode":"per_agent","read_receipt_mode":"on_open"}`, c); w.Code != 200 {
		t.Fatalf("Admin put settings: %d %s", w.Code, w.Body)
	}
	e.gw.resetMarked()
	e.store.waReadDoneID.Store(0)
	if w := e.req("POST", "/api/chats/1/read", `{}`, c); w.Code != 200 || len(e.gw.marked()) != 1 {
		t.Errorf("mode on_open harus kirim read receipt saat buka chat: code=%d gw=%+v", w.Code, e.gw.marked())
	}
}

func TestSendDisabledByDefault(t *testing.T) {
	e := newEnv(t)
	mux := http.NewServeMux()
	sv := &Server{Store: e.store, Gateway: e.gw} // SendEnabled default false
	sv.Routes(mux)
	e.srv = mux
	c := e.login(t)

	fw := e.req("GET", "/api/features", "", c)
	if fw.Code != 200 || !strings.Contains(fw.Body.String(), `"send":false`) {
		t.Fatalf("/api/features harus send:false, dapat %d %s", fw.Code, fw.Body)
	}
	if w := e.req("POST", "/api/chats/1/send", `{"text":"halo"}`, c); w.Code != http.StatusForbidden {
		t.Errorf("send saat nonaktif: %d, want 403", w.Code)
	}
	if e.gw.sentText != "" {
		t.Errorf("gateway tidak boleh dipanggil saat send nonaktif: %q", e.gw.sentText)
	}
	r := httptest.NewRequest("POST", "/api/chats/1/send-media", strings.NewReader(""))
	r.Header.Set("X-Requested-With", "fetch")
	r.AddCookie(c)
	rr := httptest.NewRecorder()
	e.srv.ServeHTTP(rr, r)
	if rr.Code != http.StatusForbidden {
		t.Errorf("send-media saat nonaktif: %d, want 403", rr.Code)
	}
	if e.gw.media != nil {
		t.Errorf("gateway media tidak boleh dipanggil saat send nonaktif")
	}
}

func TestChatDetailAndContacts(t *testing.T) {
	e := newEnv(t)
	c := e.login(t)

	w := e.req("GET", "/api/chats/1", "", c)
	var d model.ChatDetail
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &d) != nil || len(d.Members) != 2 || d.Members[0].Role != "superadmin" ||
		d.Description != "Grup uji" || d.ContactName != "Dedy PT Maju" || d.PushName != "Dedy K" ||
		len(d.CommonGroups) != 1 || d.CommonGroups[0].Name != "NOC Internal" {
		t.Errorf("detail chat: %d %s", w.Code, w.Body)
	}
	if w := e.req("GET", "/api/chats/9", "", c); w.Code != 404 {
		t.Errorf("chat tidak ada harus 404: %d", w.Code)
	}

	w = e.req("GET", "/api/contacts?q=ded&limit=5000&offset=-3", "", c)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"contacts":[]`) {
		t.Errorf("kontak kosong harus []: %d %s", w.Code, w.Body)
	}
	if e.store.contactQ != [3]any{"ded", 1000, 0} {
		t.Errorf("param kontak tidak dibatasi: %v", e.store.contactQ)
	}
	if w := e.req("GET", "/api/contacts", "", nil); w.Code != 401 {
		t.Errorf("kontak tanpa login: %d", w.Code)
	}
}

func TestSyncEndpointsWithoutSyncer(t *testing.T) {
	e := newEnv(t)
	c := e.login(t)
	if w := e.req("GET", "/api/sync", "", c); w.Code != http.StatusServiceUnavailable {
		t.Errorf("GET /api/sync tanpa syncer: %d", w.Code)
	}
	if w := e.req("POST", "/api/sync", `{}`, c); w.Code != http.StatusServiceUnavailable {
		t.Errorf("POST /api/sync tanpa syncer: %d", w.Code)
	}
}

func TestFormatTranscript(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Jakarta")
	if err != nil {
		t.Skip("tzdata tidak tersedia")
	}
	chat := model.Chat{ID: 1, JID: "120363@g.us", Type: "group", Name: "Grup NOC"}
	at := func(h, m int) time.Time { return time.Date(2026, 3, 10, h, m, 0, 0, time.UTC) }
	msgs := []model.Message{
		{Type: "text", Body: "internet mati", SenderName: "Siti", SentAt: at(2, 32)}, // 09:32 WIB
		{Type: "image", Body: "foto kabel", SenderJID: "6282@s.whatsapp.net", SentAt: at(2, 40)},
		{Type: "text", Body: "baris 1\nbaris 2", FromMe: true, AgentName: "Budi", SentAt: at(2, 45)},
		{Type: "audio", SenderName: "Siti", SentAt: at(3, 0)},
	}
	from := time.Date(2026, 3, 9, 17, 0, 0, 0, time.UTC)
	to := time.Date(2026, 3, 10, 17, 0, 0, 0, time.UTC)
	got := FormatTranscript(chat, msgs, &from, &to, loc, false)

	for _, want := range []string{
		"Chat: Grup NOC (grup, 120363)",
		"Periode: 2026-03-10 s/d 2026-03-10",
		"Jumlah pesan: 4",
		"[2026-03-10 09:32] Siti: internet mati",
		"[2026-03-10 09:40] 6282: [gambar] foto kabel",
		"[2026-03-10 09:45] Budi (kami): baris 1\n    baris 2",
		"[2026-03-10 10:00] Siti: [voice note/audio]",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("transkrip tidak memuat %q\n---\n%s", want, got)
		}
	}
	if strings.Contains(got, "dipotong") {
		t.Error("tidak boleh ada catatan dipotong")
	}
	if !strings.Contains(FormatTranscript(chat, msgs, nil, nil, loc, true), "dipotong") {
		t.Error("harus ada catatan dipotong")
	}
}

func dialAPIWS(t *testing.T, url, cookieVal, origin string) (net.Conn, *bufio.Reader, *http.Response) {
	t.Helper()
	addr := strings.TrimPrefix(url, "http://")
	conn, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	req := "GET /api/ws HTTP/1.1\r\n" +
		"Host: " + addr + "\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n" +
		"Sec-WebSocket-Version: 13\r\n" +
		"Cookie: " + cookieName + "=" + cookieVal + "\r\n"
	if origin != "" {
		req += "Origin: " + origin + "\r\n"
	}
	req += "\r\n"
	if _, err := io.WriteString(conn, req); err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, &http.Request{Method: "GET"})
	if err != nil {
		t.Fatal(err)
	}
	return conn, br, resp
}

func readWSMessage(t *testing.T, conn net.Conn, br *bufio.Reader) realtime.Event {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	var hdr [2]byte
	if _, err := io.ReadFull(br, hdr[:]); err != nil {
		t.Fatal(err)
	}
	length := int(hdr[1] & 0x7F)
	if length == 126 {
		var ext [2]byte
		if _, err := io.ReadFull(br, ext[:]); err != nil {
			t.Fatal(err)
		}
		length = int(binary.BigEndian.Uint16(ext[:]))
	}
	payload := make([]byte, length)
	if _, err := io.ReadFull(br, payload); err != nil {
		t.Fatal(err)
	}
	var ev realtime.Event
	if err := json.Unmarshal(payload, &ev); err != nil {
		t.Fatalf("event JSON tidak valid %q: %v", payload, err)
	}
	return ev
}

func TestWebSocketEventsAndNOCFilter(t *testing.T) {
	e := newEnv(t)
	hub := realtime.NewHub()
	mux := http.NewServeMux()
	(&Server{Store: e.store, Gateway: e.gw, Hub: hub, Loc: time.UTC}).Routes(mux)
	e.srv = mux

	ts := httptest.NewServer(mux)
	defer ts.Close()

	ck := e.login(t)

	// Origin asing ditolak
	_, _, badResp := dialAPIWS(t, ts.URL, ck.Value, "https://evil.example")
	if badResp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin status %d, want 403", badResp.StatusCode)
	}

	// CS menerima semua event
	csConn, csBr, csResp := dialAPIWS(t, ts.URL, ck.Value, ts.URL)
	if csResp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("CS ws status %d, want 101", csResp.StatusCode)
	}

	// NOC hanya menerima event dengan NOC=true, atau event pesan dalam jendela tiket eskalasi
	e.store.nocMsgVisible = map[int64]bool{11: true}
	e.store.agent.Role = model.RoleNOC
	nocConn, nocBr, nocResp := dialAPIWS(t, ts.URL, ck.Value, ts.URL)
	if nocResp.StatusCode != http.StatusSwitchingProtocols {
		t.Fatalf("NOC ws status %d, want 101", nocResp.StatusCode)
	}

	hub.Publish(realtime.Event{Type: "message", ChatID: 1, MessageID: 10})
	hub.Publish(realtime.Event{Type: "message", ChatID: 1, MessageID: 11})
	hub.Publish(realtime.Event{Type: "tickets", ChatID: 1, TicketID: 2})
	hub.Publish(realtime.Event{Type: "thread", TicketID: 3, NOC: true})

	for _, want := range []struct {
		typ string
		mid int64
	}{
		{"message", 10}, {"message", 11}, {"tickets", 0}, {"thread", 0},
	} {
		if ev := readWSMessage(t, csConn, csBr); ev.Type != want.typ || ev.MessageID != want.mid {
			t.Errorf("CS event = %+v, want %+v", ev, want)
		}
	}
	if ev := readWSMessage(t, nocConn, nocBr); ev.Type != "message" || ev.MessageID != 11 {
		t.Errorf("NOC harus menerima pesan dalam jendela tiket eskalasi (11), dapat: %+v", ev)
	}
	if ev := readWSMessage(t, nocConn, nocBr); ev.Type != "thread" || ev.TicketID != 3 {
		t.Errorf("NOC harus menerima event eskalasi/thread (3), dapat: %+v", ev)
	}
}

func (f *fakeStore) Customers(context.Context, string) ([]model.CustomerRef, error) {
	return []model.CustomerRef{{ID: 1, Name: "PT Maju"}}, nil
}
func (f *fakeStore) ListServices(_ context.Context, q string, cust int64, inactive bool, _ int) ([]model.ServiceRef, error) {
	return []model.ServiceRef{{ID: 1, Code: "DIA-1", Customer: "PT Maju"}}, nil
}
func (f *fakeStore) GetService(_ context.Context, id int64) (*model.ServiceRef, error) {
	return &model.ServiceRef{ID: id, Code: "DIA-1"}, nil
}
func (f *fakeStore) SaveService(_ context.Context, id int64, in model.ServiceInput) (*model.ServiceRef, error) {
	if f.ticketErr != nil {
		return nil, f.ticketErr
	}
	f.svcIn, f.svcSavedID = &in, id
	return &model.ServiceRef{ID: 1, Code: in.Code, Customer: in.Customer}, nil
}
func (f *fakeStore) ImportServices(_ context.Context, rows []model.ServiceInput, _ []int, dry bool) (model.ImportResult, error) {
	f.imported, f.importDry = rows, dry
	return model.ImportResult{DryRun: dry, Created: len(rows), Errors: []model.ImportRowError{}}, nil
}
func (f *fakeStore) ChatServices(context.Context, int64) ([]model.ServiceRef, error) {
	return []model.ServiceRef{}, nil
}
func (f *fakeStore) LinkChatService(_ context.Context, c, s, a int64) error {
	f.linkedSvc = [3]int64{c, s, a}
	return f.ticketErr
}
func (f *fakeStore) UnlinkChatService(_ context.Context, c, s int64) error {
	f.unlinked = [2]int64{c, s}
	return nil
}
func (f *fakeStore) AddTicketService(_ context.Context, t, s, a int64) error {
	f.tSvcAdd = [3]int64{t, s, a}
	return f.ticketErr
}
func (f *fakeStore) RemoveTicketService(_ context.Context, t, s, a int64) error {
	f.tSvcDel = [3]int64{t, s, a}
	return nil
}

func (f *fakeStore) ListMultiPingDevices(context.Context) ([]model.MultiPingDevice, error) {
	if f.mpDevices == nil {
		return []model.MultiPingDevice{}, nil
	}
	return f.mpDevices, nil
}
func (f *fakeStore) SyncMultiPingDevices(_ context.Context, devices []model.MultiPingDevice) error {
	f.mpDevices = devices
	return nil
}
func (f *fakeStore) UpdateMultiPingDeviceStatus(_ context.Context, host, device, status string, downSince *time.Time) error {
	f.mpStatus = [3]string{host, device, status}
	f.mpDownAt = downSince
	return nil
}

func (f *fakeStore) Report(_ context.Context, from, to time.Time, tz string) (*model.Report, error) {
	f.repFrom, f.repTo, f.repTZ = from, to, tz
	return &model.Report{Created: 3, ByStatus: []model.CountRow{{Key: "open", Count: 3}}}, nil
}
func (f *fakeStore) ExportTickets(context.Context, time.Time, time.Time, string) ([]model.TicketExportRow, error) {
	d := 90.0
	return []model.TicketExportRow{{Number: "T-2026-0001", Title: "=HYPERLINK(\"x\")", Status: "open", Priority: "high", FirstResponseSec: &d}}, nil
}

func (f *fakeStore) ImportAliases(context.Context, []wabackup.AliasEntry) (int, int, error) {
	return 0, 0, nil
}
func (f *fakeStore) ImportMessages(context.Context, []wabackup.Msg) (int, int, error) {
	return 0, 0, nil
}
func (f *fakeStore) FilterPendingMedia(context.Context, []wabackup.Msg) (map[string]bool, error) {
	return map[string]bool{}, nil
}
func (f *fakeStore) ImportMedia(context.Context, []wabackup.ImportedMedia) (int, error) {
	return 0, nil
}

type fakeAI struct {
	on        bool
	err       error
	sys, user string
}

func (f *fakeAI) Enabled() bool { return f.on }
func (f *fakeAI) Complete(_ context.Context, sys, user string) (string, error) {
	f.sys, f.user = sys, user
	return "hasil analisa", f.err
}

func TestChatCalendar(t *testing.T) {
	e := newEnv(t)
	e.store.calDays = []model.CountRow{
		{Key: "2026-11-24", Count: 5},
		{Key: "2026-11-26", Count: 18},
	}

	if w := e.req("GET", "/api/chats/1/calendar", "", nil); w.Code != 401 {
		t.Errorf("tanpa login: %d, want 401", w.Code)
	}
	ck := e.login(t)
	e.store.agent.Role = model.RoleNOC
	if w := e.req("GET", "/api/chats/1/calendar", "", ck); w.Code != 403 {
		t.Errorf("NOC harus 403: %d", w.Code)
	}
	e.store.agent.Role = model.RoleCS
	if w := e.req("GET", "/api/chats/99/calendar", "", ck); w.Code != 404 {
		t.Errorf("chat tak ada: %d, want 404", w.Code)
	}
	w := e.req("GET", "/api/chats/1/calendar", "", ck)
	if w.Code != 200 {
		t.Fatalf("calendar gagal: %d %s", w.Code, w.Body)
	}
	if e.store.calTZ != "Asia/Jakarta" {
		t.Errorf("zona waktu salah: %q", e.store.calTZ)
	}
	if !strings.Contains(w.Body.String(), `"2026-11-24"`) || !strings.Contains(w.Body.String(), `"count":18`) {
		t.Errorf("isi JSON salah: %s", w.Body)
	}
}

func TestServerSideFiltersAndAround(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)

	if w := e.req("GET", "/api/chats?type=group&q=noc", "", ck); w.Code != 200 {
		t.Fatalf("GET /api/chats: %d", w.Code)
	}
	if e.store.chatListQ != [2]string{"noc", "group"} {
		t.Errorf("chat filter tidak diteruskan ke store: %+v", e.store.chatListQ)
	}

	e.store.msgs = []model.Message{{ID: 55, ChatID: 1, Body: "target"}}
	w := e.req("GET", "/api/chats/1/messages?around_id=55&limit=60", "", ck)
	if w.Code != 200 {
		t.Fatalf("GET around_id: %d %s", w.Code, w.Body)
	}
	if e.store.lastQuery.AroundID != 55 || e.store.lastQuery.Limit != 60 {
		t.Errorf("query around salah: %+v", e.store.lastQuery)
	}
	if !strings.Contains(w.Body.String(), `"has_newer":true`) || !strings.Contains(w.Body.String(), `"has_more":true`) {
		t.Errorf("respons around kurang has_newer/has_more: %s", w.Body)
	}

	if w := e.req("GET", "/api/tickets?status=active&priority=urgent&mine=1", "", ck); w.Code != 200 {
		t.Fatalf("GET /api/tickets filter: %d %s", w.Code, w.Body)
	}
	if e.store.ticketQ.Priority != "urgent" || e.store.ticketQ.MineAgentID != e.store.agent.ID {
		t.Errorf("filter tiket tidak diteruskan ke store: %+v", e.store.ticketQ)
	}
	if w := e.req("GET", "/api/tickets?priority=bogus", "", ck); w.Code != 400 {
		t.Errorf("prioritas tidak valid harus 400: %d", w.Code)
	}

	w = e.req("GET", "/api/chats/1/members?q=dedy&limit=50&offset=10", "", ck)
	if w.Code != 200 {
		t.Fatalf("GET /api/chats/1/members: %d %s", w.Code, w.Body)
	}
	if e.store.memberQ != [4]any{int64(1), "dedy", 50, 10} {
		t.Errorf("parameter anggota grup salah: %+v", e.store.memberQ)
	}

	// Kontak detail: CS bisa lihat & tambah catatan, tapi edit/hapus wajib Admin
	if w := e.req("GET", "/api/contacts/6285249987168@s.whatsapp.net", "", ck); w.Code != 200 {
		t.Fatalf("GET contact detail: %d %s", w.Code, w.Body)
	}
	if w := e.req("PUT", "/api/contacts/6285249987168@s.whatsapp.net", `{"name":"Vanny Maulidya"}`, ck); w.Code != 403 {
		t.Errorf("PUT contact non-admin harus 403, dapat %d", w.Code)
	}
	if w := e.req("DELETE", "/api/contacts/6285249987168@s.whatsapp.net", "", ck); w.Code != 403 {
		t.Errorf("DELETE contact non-admin harus 403, dapat %d", w.Code)
	}
	e.store.agent.Role = model.RoleAdmin
	if w := e.req("PUT", "/api/contacts/6285249987168@s.whatsapp.net", `{"name":"Vanny Maulidya","email":"v@x.id","tags":["VIP"]}`, ck); w.Code != 200 || !strings.Contains(w.Body.String(), "Vanny Maulidya") {
		t.Errorf("PUT contact admin gagal: %d %s", w.Code, w.Body)
	}
	if w := e.req("POST", "/api/contacts/6285249987168@s.whatsapp.net/notes", `{"body":"pelanggan prioritas"}`, ck); w.Code != 201 {
		t.Errorf("POST contact note gagal: %d %s", w.Code, w.Body)
	}
	if w := e.req("POST", "/api/contacts/6285249987168@s.whatsapp.net/chat", `{}`, ck); w.Code != 200 || !strings.Contains(w.Body.String(), `"id":42`) {
		t.Errorf("POST contact chat gagal: %d %s", w.Code, w.Body)
	}
}

func TestSecurityHardening(t *testing.T) {
	// 1. SecurityHeaders menambahkan header pengaman & CSP, tetapi menjaga /api/media/
	e := newEnv(t)
	h := SecurityHeaders(e.srv)
	r := httptest.NewRequest("GET", "/api/me", nil)
	r.RemoteAddr = "127.0.0.1:50000"
	r.Header.Set("X-Forwarded-Proto", "https")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Header().Get("X-Content-Type-Options") != "nosniff" ||
		w.Header().Get("X-Frame-Options") != "SAMEORIGIN" ||
		w.Header().Get("Strict-Transport-Security") == "" ||
		!strings.Contains(w.Header().Get("Content-Security-Policy"), "script-src 'self'") {
		t.Fatalf("security headers tidak lengkap: %+v", w.Header())
	}

	// 2. clientIP mengabaikan IP spoofed di kiri X-Forwarded-For
	rIP := httptest.NewRequest("GET", "/", nil)
	rIP.RemoteAddr = "127.0.0.1:12345"
	rIP.Header.Set("X-Forwarded-For", "1.1.1.1, 203.0.113.9, 10.0.0.2")
	if got := clientIP(rIP); got != "203.0.113.9" {
		t.Errorf("clientIP = %q, want 203.0.113.9", got)
	}

	// 3. POST terautentikasi tanpa Content-Type JSON atau X-Requested-With ditolak (CSRF)
	ck := e.login(t)
	if w := e.req("POST", "/api/logout", "", ck); w.Code != http.StatusForbidden {
		t.Errorf("POST logout tanpa header CSRF harus 403, dapat %d", w.Code)
	}
}

func TestChatFlagsPinArchiveMute(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)

	if w := e.req("PATCH", "/api/chats/1/flags", `{}`, ck); w.Code != http.StatusBadRequest {
		t.Errorf("patch kosong harus 400: %d", w.Code)
	}
	w := e.req("PATCH", "/api/chats/1/flags", `{"pinned":true,"archived":true,"muted":true}`, ck)
	if w.Code != http.StatusOK {
		t.Fatalf("PATCH flags gagal: %d %s", w.Code, w.Body)
	}
	var res model.ChatFlags
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if res.PinnedAt == nil || !res.IsArchived || !res.IsMuted {
		t.Errorf("hasil flags tidak sesuai: %+v", res)
	}
	if w := e.req("GET", "/api/chats?archived=1", "", ck); w.Code != http.StatusOK {
		t.Errorf("GET /api/chats?archived=1 gagal: %d", w.Code)
	}
}

func TestWAWebFeatures(t *testing.T) {
	e := newEnv(t)
	e.gw.id = "WA_SENT_REPLY"
	e.store.messages = map[int64]*model.Message{
		10: {
			ID: 10, ChatID: 1, WAMessageID: "WA10", FromMe: false, SenderJID: "6281@s.whatsapp.net",
			Type: "text", Body: "pesan asli",
		},
		11: {
			ID: 11, ChatID: 1, WAMessageID: "WA11", FromMe: true,
			Type: "text", Body: "keluar awal",
		},
	}
	e.store.extraChats = map[int64]model.Chat{
		2: {ID: 2, JID: "62899@s.whatsapp.net", Type: "personal", Name: "Tujuan Forward"},
	}
	ck := e.login(t)

	// 1. Filter unread & tandai belum dibaca
	if w := e.req("GET", "/api/chats?unread=1", "", ck); w.Code != http.StatusOK || !e.store.listUnreadOnly {
		t.Fatalf("GET /api/chats?unread=1 gagal: code=%d unreadOnly=%v", w.Code, e.store.listUnreadOnly)
	}
	if w := e.req("POST", "/api/chats/1/unread", `{}`, ck); w.Code != http.StatusOK || e.store.markedUnreadID != 1 {
		t.Fatalf("POST /api/chats/1/unread gagal: code=%d id=%d", w.Code, e.store.markedUnreadID)
	}

	// 2. Kirim balasan dengan quote (reply_to_id) + mention
	w := e.req("POST", "/api/chats/1/send", `{"text":"siap @6281","reply_to_id":10,"mentioned":["6281@s.whatsapp.net"]}`, ck)
	if w.Code != http.StatusOK {
		t.Fatalf("send dengan reply & mention gagal: %d %s", w.Code, w.Body)
	}
	if len(e.gw.sendOpts) != 1 || e.gw.sendOpts[0].Quoted == nil || e.gw.sendOpts[0].Quoted.WAMessageID != "WA10" ||
		len(e.gw.sendOpts[0].Mentioned) != 1 || e.gw.sendOpts[0].Mentioned[0] != "6281@s.whatsapp.net" {
		t.Fatalf("sendOpts gateway salah: %+v", e.gw.sendOpts)
	}
	if len(e.store.saved) == 0 || e.store.saved[len(e.store.saved)-1].Reply == nil || e.store.saved[len(e.store.saved)-1].Reply.WAID != "WA10" {
		t.Fatalf("reply tidak tersimpan di store: %+v", e.store.saved)
	}

	// 3. Reaksi emoji
	if w := e.req("POST", "/api/messages/10/react", `{"emoji":"👍"}`, ck); w.Code != http.StatusOK ||
		e.gw.reactedKey.WAMessageID != "WA10" || e.store.reactedMsgID != 10 || e.store.reactedEmoji != "👍" {
		t.Fatalf("react gagal: code=%d gw=%+v store=%d:%q", w.Code, e.gw.reactedKey, e.store.reactedMsgID, e.store.reactedEmoji)
	}

	// 4. Edit pesan terkirim (hanya from_me)
	if w := e.req("POST", "/api/messages/10/edit", `{"text":"tidak boleh"}`, ck); w.Code != http.StatusBadRequest {
		t.Errorf("edit pesan masuk harus 400, dapat %d", w.Code)
	}
	if w := e.req("POST", "/api/messages/11/edit", `{"text":"keluar revisi"}`, ck); w.Code != http.StatusOK ||
		e.gw.editedKey.WAMessageID != "WA11" || e.gw.editedText != "keluar revisi" || e.store.editedMsgID != 11 {
		t.Fatalf("edit pesan gagal: code=%d gw=%q store=%d", w.Code, e.gw.editedText, e.store.editedMsgID)
	}

	// 5. Hapus untuk semua (hanya from_me)
	if w := e.req("POST", "/api/messages/10/delete", `{}`, ck); w.Code != http.StatusBadRequest {
		t.Errorf("hapus pesan masuk harus 400, dapat %d", w.Code)
	}
	if w := e.req("POST", "/api/messages/11/delete", `{}`, ck); w.Code != http.StatusOK ||
		e.gw.deletedKey.WAMessageID != "WA11" || e.store.deletedMsgID != 11 {
		t.Fatalf("hapus pesan gagal: code=%d gw=%+v store=%d", w.Code, e.gw.deletedKey, e.store.deletedMsgID)
	}

	// 6. Teruskan pesan ke chat lain
	if w := e.req("POST", "/api/messages/10/forward", `{"chat_ids":[2]}`, ck); w.Code != http.StatusOK ||
		e.gw.sentTo != "62899@s.whatsapp.net" || e.gw.sentText != "pesan asli" {
		t.Fatalf("forward gagal: code=%d to=%q text=%q body=%s", w.Code, e.gw.sentTo, e.gw.sentText, w.Body)
	}
}

func TestAdminImportWARoutes(t *testing.T) {
	e := newEnv(t)
	e.store.agent.Role = model.RoleCS // Role CS bukan admin
	csCookie := e.login(t)

	// Non-admin harus ditolak (403)
	if w := e.req("POST", "/api/admin/import-wa", `{"zip_path":"/tmp/a.zip","key_hex":"abc"}`, csCookie); w.Code != http.StatusForbidden {
		t.Errorf("POST import-wa non-admin harus 403, dapat %d", w.Code)
	}
	if w := e.req("GET", "/api/admin/import-wa/status", "", csCookie); w.Code != http.StatusForbidden {
		t.Errorf("GET import-wa status non-admin harus 403, dapat %d", w.Code)
	}

	// Login sebagai Admin
	e.store.agent.Role = model.RoleAdmin
	adminCookie := e.login(t)

	// Status awal harus idle
	w := e.req("GET", "/api/admin/import-wa/status", "", adminCookie)
	if w.Code != http.StatusOK {
		t.Fatalf("GET import status gagal: %d", w.Code)
	}
	var st map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil || st["status"] != "idle" {
		t.Fatalf("status awal harus idle, dapat %+v", st)
	}

	// Cancel saat idle
	wC := e.req("POST", "/api/admin/import-wa/cancel", `{}`, adminCookie)
	if wC.Code != http.StatusOK {
		t.Fatalf("cancel gagal: %d", wC.Code)
	}

	// Request validasi error (zip_path kosong)
	if w := e.req("POST", "/api/admin/import-wa", `{"zip_path":"","key_hex":"abc"}`, adminCookie); w.Code != http.StatusBadRequest {
		t.Errorf("zip_path kosong harus 400, dapat %d", w.Code)
	}
}

func TestChangePassword(t *testing.T) {
	e := newEnv(t)
	c := e.login(t)

	// 1. Password salah
	w := e.req("POST", "/api/me/change-password", `{"old_password":"salah","new_password":"baru123","confirm_password":"baru123"}`, c)
	if w.Code != http.StatusUnauthorized {
		t.Errorf("password salah harus 401, dapat %d", w.Code)
	}

	// 2. Konfirmasi tidak cocok
	w = e.req("POST", "/api/me/change-password", `{"old_password":"pw-benar","new_password":"baru123","confirm_password":"beda"}`, c)
	if w.Code != http.StatusBadRequest {
		t.Errorf("konfirmasi beda harus 400, dapat %d", w.Code)
	}

	// 3. Password sukses diubah
	w = e.req("POST", "/api/me/change-password", `{"old_password":"pw-benar","new_password":"baru123","confirm_password":"baru123"}`, c)
	if w.Code != http.StatusOK {
		t.Errorf("sukses harus 200, dapat %d: %s", w.Code, w.Body)
	}
}

func TestAvatarsAndProfileUpdate(t *testing.T) {
	e := newEnv(t)
	c := e.login(t)

	// 1. GET /api/avatars
	w := e.req("GET", "/api/avatars", "", c)
	if w.Code != http.StatusOK {
		t.Fatalf("get avatars gagal: %d", w.Code)
	}
	var resAv struct {
		Avatars []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
			URL  string `json:"url"`
		} `json:"avatars"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resAv); err != nil {
		t.Fatalf("unmarshal avatars gagal: %v", err)
	}
	if len(resAv.Avatars) != 24 {
		t.Errorf("harus ada 24 avatar hewan, dapat %d", len(resAv.Avatars))
	}

	// 2. PATCH /api/me/profile (ubah nama)
	w = e.req("PATCH", "/api/me/profile", `{"name":"Budi Baru"}`, c)
	if w.Code != http.StatusOK {
		t.Fatalf("patch profile gagal: %d: %s", w.Code, w.Body)
	}

	// 3. POST /api/me/avatar (pilih url hewan)
	w = e.req("POST", "/api/me/avatar", `{"avatar_url":"/avatars/panda.svg"}`, c)
	if w.Code != http.StatusOK {
		t.Fatalf("post avatar json gagal: %d: %s", w.Code, w.Body)
	}

	// 4. Verifikasi lewat GET /api/me
	wMe := e.req("GET", "/api/me", "", c)
	if wMe.Code != http.StatusOK {
		t.Fatalf("get me gagal: %d", wMe.Code)
	}
	var me struct {
		Name      string `json:"name"`
		AvatarURL string `json:"avatar_url"`
	}
	if err := json.Unmarshal(wMe.Body.Bytes(), &me); err != nil {
		t.Fatalf("unmarshal me gagal: %v", err)
	}
	if me.Name != "Budi Baru" {
		t.Errorf("ekspektasi nama 'Budi Baru', dapat %q", me.Name)
	}
	if me.AvatarURL != "/avatars/panda.svg" {
		t.Errorf("ekspektasi avatar '/avatars/panda.svg', dapat %q", me.AvatarURL)
	}
}

func TestAdminSystemStatus(t *testing.T) {
	e := newEnv(t)
	c := e.login(t) // role cs

	// CS dan NOC tidak boleh mengakses status sistem admin
	if w := e.req("GET", "/api/admin/system/status", "", c); w.Code != http.StatusForbidden {
		t.Fatalf("cs akses system status: %d, want 403", w.Code)
	}

	e.store.agent.Role = model.RoleAdmin
	if w := e.req("GET", "/api/admin/system/status?date=invalid", "", c); w.Code != http.StatusBadRequest {
		t.Fatalf("tanggal invalid: %d, want 400", w.Code)
	}

	w := e.req("GET", "/api/admin/system/status?date=2026-12-01", "", c)
	if w.Code != http.StatusOK {
		t.Fatalf("admin system status: %d %s", w.Code, w.Body)
	}
	var out struct {
		Mode     string                  `json:"mode"`
		Database model.SystemDBStats     `json:"database"`
		Stats    model.SystemDailyStats  `json:"stats"`
		Calendar []model.CountRow        `json:"calendar"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode system status: %v", err)
	}
	if out.Mode != "business" || out.Database.Messages != 42 || out.Stats.Date != "2026-12-01" || len(out.Calendar) != 1 {
		t.Fatalf("isi system status tidak sesuai: %+v", out)
	}
}

func TestAdminSystemLogs(t *testing.T) {
	e := newEnv(t)
	c := e.login(t) // role cs

	if w := e.req("GET", "/api/admin/system/logs", "", c); w.Code != http.StatusForbidden {
		t.Fatalf("cs akses system logs: %d, want 403", w.Code)
	}

	e.store.agent.Role = model.RoleAdmin
	e.sv.LogRecent = func(limit int, level string) []logbuf.Entry {
		return []logbuf.Entry{
			{Time: time.Now().UTC(), Level: "WARN", Msg: "contoh warning", Attrs: map[string]any{"k": limit}},
		}
	}

	w := e.req("GET", "/api/admin/system/logs?limit=50&level=warn", "", c)
	if w.Code != http.StatusOK {
		t.Fatalf("admin system logs: %d %s", w.Code, w.Body)
	}
	var out struct {
		Entries []logbuf.Entry `json:"entries"`
		Limit   int            `json:"limit"`
		Level   string         `json:"level"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode system logs: %v", err)
	}
	if out.Limit != 50 || out.Level != "WARN" || len(out.Entries) != 1 || out.Entries[0].Msg != "contoh warning" {
		t.Fatalf("isi system logs tidak sesuai: %+v", out)
	}
}
