package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/encoding/protojson"
)

func (g *WhatsmeowGateway) handleRawEvent(rawEvt any) {
	switch evt := rawEvt.(type) {
	case *events.Connected:
		g.log.Info("whatsmeow: terhubung ke WhatsApp", "instance", g.ActiveInstance())
		if g.OnSync != nil {
			g.OnSync("connected")
		}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			_ = g.ResyncAppState(ctx)
		}()

	case *events.LoggedOut:
		g.log.Warn("whatsmeow: sesi logout oleh perangkat/server", "reason", evt.Reason)

	case *events.Message:
		if evt.Info.Chat.Server == types.BroadcastServer || evt.Info.Chat.Server == types.NewsletterServer {
			return
		}
		m, ok := g.parseWAMessage(context.Background(), evt.Info, evt.Message)
		if !ok {
			return
		}
		ev := &Event{
			Name:     "messages.upsert",
			Instance: g.ActiveInstance(),
		}
		if m.DeleteTargetWAID != "" {
			ev.Name = "messages.delete"
			ev.Deletes = []MessageDelete{{
				ChatJID:    m.ChatJID,
				TargetWAID: m.DeleteTargetWAID,
				DeletedAt:  m.SentAt,
			}}
		} else {
			ev.Messages = []Message{m}
		}
		if g.OnEvent != nil {
			g.OnEvent(ev)
		}

	case *events.Receipt:
		if evt.Chat.Server == types.BroadcastServer || evt.Chat.Server == types.NewsletterServer {
			return
		}
		status := 0
		switch evt.Type {
		case types.ReceiptTypeDelivered:
			status = 2
		case types.ReceiptTypeRead, types.ReceiptTypeReadSelf:
			status = 3
		case types.ReceiptTypePlayed, types.ReceiptTypePlayedSelf:
			status = 4
		default:
			return
		}
		chatJID := g.resolvePreferredJID(context.Background(), evt.Chat, evt.SenderAlt)
		ev := &Event{
			Name:     "messages.update",
			Instance: g.ActiveInstance(),
		}
		fromMe := evt.Type == types.ReceiptTypeReadSelf || evt.Type == types.ReceiptTypePlayedSelf
		for _, id := range evt.MessageIDs {
			ev.Updates = append(ev.Updates, MessageStatusUpdate{
				ChatJID:     chatJID,
				WAMessageID: string(id),
				FromMe:      !fromMe && evt.IsFromMe,
				Status:      status,
			})
		}
		if len(ev.Updates) > 0 && g.OnEvent != nil {
			g.OnEvent(ev)
		}

	case *events.MarkChatAsRead:
		if evt.Action == nil || evt.Action.Read == nil || !*evt.Action.Read {
			return
		}
		chatJID := g.resolvePreferredJID(context.Background(), evt.JID, types.EmptyJID)
		if chatJID == "" {
			return
		}
		if g.OnEvent != nil {
			g.OnEvent(&Event{
				Name:      "chats.update",
				Instance:  g.ActiveInstance(),
				ReadChats: []string{chatJID},
			})
		}

	case *events.Picture:
		if evt.JID.Server != types.GroupServer {
			return
		}
		g.emitGroupPictureEvent(evt)

	case *events.GroupInfo:
		g.emitGroupInfoEvents(evt)

	case *events.JoinedGroup:
		g.emitJoinedGroupEvent(evt)

	case *events.HistorySync:
		if evt.Data == nil {
			return
		}
		cli := g.client()
		ev := &Event{
			Name:     "history.sync",
			Instance: g.ActiveInstance(),
		}
		for _, conv := range evt.Data.GetConversations() {
			chatJID, err := types.ParseJID(conv.GetID())
			if err != nil || chatJID.Server == types.BroadcastServer || chatJID.Server == types.NewsletterServer {
				continue
			}
			for _, hm := range conv.GetMessages() {
				if hm.GetMessage() == nil || cli == nil {
					continue
				}
				info, err := cli.ParseWebMessage(chatJID, hm.GetMessage())
				if err != nil {
					continue
				}
				m, ok := g.parseWAMessage(context.Background(), info.Info, info.Message)
				if !ok && chatJID.Server == types.GroupServer {
					m, ok = g.parseHistoryStub(context.Background(), chatJID, conv.GetName(), info.Info, hm.GetMessage().GetMessageStubType().String(), hm.GetMessage().GetMessageStubParameters())
				}
				if ok && m.DeleteTargetWAID == "" {
					if m.ChatType == ChatGroup && m.ChatName == "" && conv.GetName() != "" {
						m.ChatName = conv.GetName()
					}
					ev.Messages = append(ev.Messages, m)
				}
			}
			if conv.UnreadCount != nil && *conv.UnreadCount == 0 {
				pref := g.resolvePreferredJID(context.Background(), chatJID, types.EmptyJID)
				if pref != "" {
					ev.ReadChats = append(ev.ReadChats, pref)
				}
			}
		}
		if (len(ev.Messages) > 0 || len(ev.ReadChats) > 0) && g.OnEvent != nil {
			g.OnEvent(ev)
		}
	}
}

func unwrapMessage(msg *waE2E.Message) *waE2E.Message {
	for i := 0; i < 4 && msg != nil; i++ {
		switch {
		case msg.DeviceSentMessage != nil && msg.DeviceSentMessage.Message != nil:
			msg = msg.DeviceSentMessage.Message
		case msg.ViewOnceMessage != nil && msg.ViewOnceMessage.Message != nil:
			msg = msg.ViewOnceMessage.Message
		case msg.ViewOnceMessageV2 != nil && msg.ViewOnceMessageV2.Message != nil:
			msg = msg.ViewOnceMessageV2.Message
		case msg.ViewOnceMessageV2Extension != nil && msg.ViewOnceMessageV2Extension.Message != nil:
			msg = msg.ViewOnceMessageV2Extension.Message
		case msg.DocumentWithCaptionMessage != nil && msg.DocumentWithCaptionMessage.Message != nil:
			msg = msg.DocumentWithCaptionMessage.Message
		case msg.EphemeralMessage != nil && msg.EphemeralMessage.Message != nil:
			msg = msg.EphemeralMessage.Message
		case msg.EditedMessage != nil && msg.EditedMessage.Message != nil:
			msg = msg.EditedMessage.Message
		case msg.AssociatedChildMessage != nil && msg.AssociatedChildMessage.Message != nil:
			msg = msg.AssociatedChildMessage.Message
		default:
			return msg
		}
	}
	return msg
}

func extractMediaMeta(msg *waE2E.Message) (mime, fileName string) {
	if msg == nil {
		return "", ""
	}
	switch {
	case msg.ImageMessage != nil:
		return msg.ImageMessage.GetMimetype(), ""
	case msg.VideoMessage != nil:
		return msg.VideoMessage.GetMimetype(), ""
	case msg.AudioMessage != nil:
		return msg.AudioMessage.GetMimetype(), ""
	case msg.DocumentMessage != nil:
		return msg.DocumentMessage.GetMimetype(), msg.DocumentMessage.GetFileName()
	case msg.StickerMessage != nil:
		return msg.StickerMessage.GetMimetype(), ""
	default:
		return "", ""
	}
}

func (g *WhatsmeowGateway) parseWAMessage(ctx context.Context, info types.MessageInfo, rawMsg *waE2E.Message) (Message, bool) {
	if rawMsg == nil || info.ID == "" {
		return Message{}, false
	}
	var hdParentID string
	if assoc := rawMsg.GetMessageContextInfo().GetMessageAssociation(); assoc != nil {
		switch assoc.GetAssociationType().String() {
		case "HD_IMAGE_DUAL_UPLOAD", "HD_VIDEO_DUAL_UPLOAD":
			hdParentID = assoc.GetParentMessageKey().GetID()
			if hdParentID == "" || rawMsg.GetAssociatedChildMessage().GetMessage() == nil {
				return Message{}, false
			}
		}
	}

	chatType := ChatPersonal
	if info.IsGroup {
		chatType = ChatGroup
	}

	var chatAlt types.JID
	if !info.IsGroup {
		if info.IsFromMe {
			chatAlt = info.RecipientAlt
		} else {
			chatAlt = info.SenderAlt
		}
	}
	chatJID := g.resolvePreferredJID(ctx, info.Chat, chatAlt)

	var aliases []JIDAlias
	if !info.IsGroup && info.Chat.Server == types.HiddenUserServer && chatAlt.Server == types.DefaultUserServer {
		aliases = append(aliases, JIDAlias{
			LID:   info.Chat.ToNonAD().String(),
			Phone: chatAlt.ToNonAD().String(),
		})
	}
	if info.Sender.Server == types.HiddenUserServer && info.SenderAlt.Server == types.DefaultUserServer {
		aliases = append(aliases, JIDAlias{
			LID:   info.Sender.ToNonAD().String(),
			Phone: info.SenderAlt.ToNonAD().String(),
		})
	}

	sentAt := info.Timestamp
	if sentAt.IsZero() {
		sentAt = time.Now().UTC()
	}

	rawBytes, _ := protojson.Marshal(rawMsg)
	m := Message{
		ChatJID:             chatJID,
		ChatType:            chatType,
		WAMessageID:         string(info.ID),
		FromMe:              info.IsFromMe,
		HDUpgradeTargetWAID: hdParentID,
		SentAt:              sentAt.UTC(),
		Aliases:             aliases,
		Raw:                 json.RawMessage(rawBytes),
	}
	if !m.FromMe {
		m.SenderName = info.PushName
		if info.IsGroup {
			m.SenderJID = g.resolvePreferredJID(ctx, info.Sender, info.SenderAlt)
		} else {
			m.SenderJID = chatJID
		}
	} else {
		m.WAStatus = 1
	}

	msg := unwrapMessage(rawMsg)
	if msg == nil {
		return Message{}, false
	}

	var ci *waE2E.ContextInfo
	switch {
	case msg.ProtocolMessage != nil:
		pm := msg.ProtocolMessage
		switch pm.GetType() {
		case waE2E.ProtocolMessage_REVOKE:
			if pm.GetKey() != nil && pm.GetKey().GetID() != "" {
				m.DeleteTargetWAID = pm.GetKey().GetID()
				return m, true
			}
			return Message{}, false
		case waE2E.ProtocolMessage_MESSAGE_EDIT:
			if pm.GetKey() == nil || pm.GetKey().GetID() == "" || pm.GetEditedMessage() == nil {
				return Message{}, false
			}
			em := unwrapMessage(pm.GetEditedMessage())
			body := em.GetConversation()
			var mentions []string
			if ext := em.GetExtendedTextMessage(); ext != nil {
				body = ext.GetText()
				if ext.GetContextInfo() != nil {
					mentions = ext.GetContextInfo().GetMentionedJID()
				}
			}
			m.Type = "edit"
			m.Edit = &MessageEdit{
				TargetWAID:    pm.GetKey().GetID(),
				Body:          body,
				HasBody:       true,
				MentionedJIDs: mentions,
			}
			return m, true
		default:
			return Message{}, false
		}

	case msg.ReactionMessage != nil:
		rm := msg.ReactionMessage
		if rm.GetKey() == nil || rm.GetKey().GetID() == "" {
			return Message{}, false
		}
		senderJID := m.SenderJID
		if m.FromMe {
			senderJID = "me"
		}
		m.Type = "reaction"
		m.Reaction = &MessageReaction{
			TargetWAID: rm.GetKey().GetID(),
			SenderJID:  senderJID,
			Emoji:      rm.GetText(),
			FromMe:     m.FromMe,
		}
		return m, true

	case msg.Conversation != nil:
		m.Type = "text"
		m.Body = msg.GetConversation()

	case msg.ExtendedTextMessage != nil:
		m.Type = "text"
		m.Body = msg.ExtendedTextMessage.GetText()
		ci = msg.ExtendedTextMessage.GetContextInfo()

	case msg.ImageMessage != nil:
		m.Type = "image"
		m.Body = msg.ImageMessage.GetCaption()
		ci = msg.ImageMessage.GetContextInfo()

	case msg.VideoMessage != nil:
		m.Type = "video"
		m.Body = msg.VideoMessage.GetCaption()
		ci = msg.VideoMessage.GetContextInfo()

	case msg.AudioMessage != nil:
		m.Type = "audio"
		ci = msg.AudioMessage.GetContextInfo()

	case msg.DocumentMessage != nil:
		m.Type = "document"
		m.Body = msg.DocumentMessage.GetCaption()
		ci = msg.DocumentMessage.GetContextInfo()

	case msg.StickerMessage != nil:
		m.Type = "sticker"
		ci = msg.StickerMessage.GetContextInfo()

	case msg.LocationMessage != nil:
		m.Type = "location"
		loc := msg.LocationMessage
		m.Body = fmt.Sprintf("%.6f, %.6f", loc.GetDegreesLatitude(), loc.GetDegreesLongitude())
		if loc.GetName() != "" {
			m.Body = loc.GetName() + "\n" + m.Body
		}
		ci = loc.GetContextInfo()

	case msg.ContactMessage != nil:
		m.Type = "contact"
		m.Body = msg.ContactMessage.GetDisplayName()
		ci = msg.ContactMessage.GetContextInfo()

	case msg.ContactsArrayMessage != nil:
		m.Type = "contact"
		var names []string
		for _, c := range msg.ContactsArrayMessage.GetContacts() {
			if c.GetDisplayName() != "" {
				names = append(names, c.GetDisplayName())
			}
		}
		m.Body = strings.Join(names, "\n")
		ci = msg.ContactsArrayMessage.GetContextInfo()

	case msg.PollCreationMessage != nil:
		m.Type = "poll"
		m.Body = msg.PollCreationMessage.GetName()
		ci = msg.PollCreationMessage.GetContextInfo()

	case msg.PollCreationMessageV3 != nil:
		m.Type = "poll"
		m.Body = msg.PollCreationMessageV3.GetName()
		ci = msg.PollCreationMessageV3.GetContextInfo()

	default:
		// Abaikan protocol / senderKeyDistribution / albumMessage wrapper tanpa konten
		if msg.SenderKeyDistributionMessage != nil || msg.AlbumMessage != nil {
			return Message{}, false
		}
		m.Type = "unknown"
	}

	if ci != nil {
		for _, j := range ci.GetMentionedJID() {
			if cj := CleanJID(j); cj != "" {
				m.MentionedJIDs = append(m.MentionedJIDs, cj)
			}
		}
		if ci.GetStanzaID() != "" && ci.GetQuotedMessage() != nil {
			qm := unwrapMessage(ci.GetQuotedMessage())
			qType, qBody := summarizeQuoted(qm)
			qSender := CleanJID(ci.GetParticipant())
			m.Reply = &ReplyRef{
				WAID:      ci.GetStanzaID(),
				SenderJID: qSender,
				Type:      qType,
				Body:      qBody,
			}
		}
	}

	if mctx := rawMsg.GetMessageContextInfo(); mctx != nil && mctx.GetMessageAssociation() != nil {
		if assoc := mctx.GetMessageAssociation(); assoc.GetParentMessageKey() != nil && assoc.GetParentMessageKey().GetID() != "" {
			m.AlbumID = assoc.GetParentMessageKey().GetID()
		}
	}

	return m, true
}

func summarizeQuoted(qm *waE2E.Message) (string, string) {
	if qm == nil {
		return "text", ""
	}
	switch {
	case qm.Conversation != nil:
		return "text", qm.GetConversation()
	case qm.ExtendedTextMessage != nil:
		return "text", qm.ExtendedTextMessage.GetText()
	case qm.ImageMessage != nil:
		return "image", qm.ImageMessage.GetCaption()
	case qm.VideoMessage != nil:
		return "video", qm.VideoMessage.GetCaption()
	case qm.AudioMessage != nil:
		return "audio", ""
	case qm.DocumentMessage != nil:
		return "document", qm.DocumentMessage.GetFileName()
	case qm.StickerMessage != nil:
		return "sticker", ""
	default:
		return "text", ""
	}
}

func (g *WhatsmeowGateway) makeSystemMsg(groupJID types.JID, groupName, actorJID, waID, body string, ts time.Time) Message {
	if ts.IsZero() {
		ts = time.Now().UTC()
	}
	return Message{
		ChatJID:     groupJID.ToNonAD().String(),
		ChatType:    ChatGroup,
		ChatName:    groupName,
		WAMessageID: waID,
		FromMe:      false,
		SenderJID:   actorJID,
		Type:        "system",
		Body:        body,
		SentAt:      ts.UTC(),
		Raw:         json.RawMessage(`{"source":"whatsmeow_system"}`),
	}
}

func (g *WhatsmeowGateway) formatJIDList(ctx context.Context, jids []types.JID) string {
	parts := make([]string, 0, len(jids))
	for _, j := range jids {
		pref := g.resolvePreferredJID(ctx, j, types.EmptyJID)
		if p := PhoneFromJID(pref); p != "" {
			parts = append(parts, "+"+p)
		} else if pref != "" {
			parts = append(parts, pref)
		}
	}
	return strings.Join(parts, ", ")
}

func (g *WhatsmeowGateway) emitGroupPictureEvent(evt *events.Picture) {
	ctx := context.Background()
	actor := ""
	if !evt.Author.IsEmpty() {
		actor = g.resolvePreferredJID(ctx, evt.Author, types.EmptyJID)
	}
	body := "mengubah ikon grup"
	if evt.Remove {
		body = "menghapus ikon grup"
	}
	waID := fmt.Sprintf("sys:pic:%d:%s", evt.Timestamp.UnixNano(), evt.PictureID)
	if g.OnEvent != nil {
		g.OnEvent(&Event{
			Name:     "groups.update",
			Instance: g.ActiveInstance(),
			Messages: []Message{g.makeSystemMsg(evt.JID, "", actor, waID, body, evt.Timestamp)},
		})
	}
	if g.OnSync != nil {
		g.OnSync("groups.update")
	}
}

func (g *WhatsmeowGateway) emitGroupInfoEvents(evt *events.GroupInfo) {
	ctx := context.Background()
	var actorJID types.JID
	var actorPN types.JID
	if evt.Sender != nil {
		actorJID = *evt.Sender
	}
	if evt.SenderPN != nil {
		actorPN = *evt.SenderPN
	}
	actor := ""
	if !actorJID.IsEmpty() || !actorPN.IsEmpty() {
		actor = g.resolvePreferredJID(ctx, actorJID, actorPN)
	}
	ts := evt.Timestamp
	if ts.IsZero() {
		ts = time.Now().UTC()
	}
	var msgs []Message
	add := func(kind, body string) {
		waID := fmt.Sprintf("sys:grp:%d:%s", ts.UnixNano(), kind)
		msgs = append(msgs, g.makeSystemMsg(evt.JID, "", actor, waID, body, ts))
	}

	if evt.Name != nil {
		add("name", fmt.Sprintf("mengubah nama grup menjadi %q", evt.Name.Name))
	}
	if evt.Topic != nil {
		if evt.Topic.TopicDeleted || evt.Topic.Topic == "" {
			add("topic", "menghapus deskripsi grup")
		} else {
			add("topic", "mengubah deskripsi grup")
		}
	}
	if evt.Locked != nil {
		if evt.Locked.IsLocked {
			add("locked", "mengatur hanya admin yang dapat mengedit info grup")
		} else {
			add("locked", "mengatur semua anggota dapat mengedit info grup")
		}
	}
	if evt.Announce != nil {
		if evt.Announce.IsAnnounce {
			add("announce", "mengatur hanya admin yang dapat mengirim pesan")
		} else {
			add("announce", "mengatur semua anggota dapat mengirim pesan")
		}
	}
	if evt.Ephemeral != nil {
		if evt.Ephemeral.IsEphemeral {
			add("ephemeral", "mengaktifkan pesan sementara")
		} else {
			add("ephemeral", "mematikan pesan sementara")
		}
	}
	if len(evt.Join) > 0 {
		who := g.formatJIDList(ctx, evt.Join)
		if evt.JoinReason == "invite" {
			add("join", "bergabung melalui tautan undangan: "+who)
		} else {
			add("join", "menambahkan "+who)
		}
	}
	if len(evt.Leave) > 0 {
		who := g.formatJIDList(ctx, evt.Leave)
		if len(evt.Leave) == 1 && actor != "" && g.resolvePreferredJID(ctx, evt.Leave[0], types.EmptyJID) == actor {
			add("leave", "keluar dari grup")
		} else {
			add("leave", "mengeluarkan "+who)
		}
	}
	if len(evt.Promote) > 0 {
		add("promote", "menjadikan "+g.formatJIDList(ctx, evt.Promote)+" sebagai admin")
	}
	if len(evt.Demote) > 0 {
		add("demote", "mencabut status admin "+g.formatJIDList(ctx, evt.Demote))
	}

	if len(msgs) > 0 && g.OnEvent != nil {
		g.OnEvent(&Event{
			Name:     "groups.update",
			Instance: g.ActiveInstance(),
			Messages: msgs,
		})
	}
	if g.OnSync != nil {
		g.OnSync("groups.update")
	}
}

func (g *WhatsmeowGateway) emitJoinedGroupEvent(evt *events.JoinedGroup) {
	ctx := context.Background()
	var actorJID, actorPN types.JID
	if evt.Sender != nil {
		actorJID = *evt.Sender
	}
	if evt.SenderPN != nil {
		actorPN = *evt.SenderPN
	}
	actor := ""
	if !actorJID.IsEmpty() || !actorPN.IsEmpty() {
		actor = g.resolvePreferredJID(ctx, actorJID, actorPN)
	}
	ts := evt.GroupCreated
	if ts.IsZero() {
		ts = time.Now().UTC()
	}
	body := "bergabung ke grup"
	if evt.Type == "new" {
		body = fmt.Sprintf("membuat grup %q", evt.Name)
	} else if evt.Reason == "invite" {
		body = "bergabung ke grup melalui tautan undangan"
	}
	waID := fmt.Sprintf("sys:joined:%d", ts.UnixNano())
	if g.OnEvent != nil {
		g.OnEvent(&Event{
			Name:     "groups.upsert",
			Instance: g.ActiveInstance(),
			Messages: []Message{g.makeSystemMsg(evt.JID, evt.Name, actor, waID, body, ts)},
		})
	}
	if g.OnSync != nil {
		g.OnSync("groups.upsert")
	}
}

func (g *WhatsmeowGateway) parseHistoryStub(ctx context.Context, groupJID types.JID, groupName string, info types.MessageInfo, stubType string, params []string) (Message, bool) {
	if info.ID == "" || stubType == "" || stubType == "UNKNOWN" {
		return Message{}, false
	}
	actor := ""
	if !info.Sender.IsEmpty() || !info.SenderAlt.IsEmpty() {
		actor = g.resolvePreferredJID(ctx, info.Sender, info.SenderAlt)
	}
	var body string
	switch stubType {
	case "GROUP_CHANGE_ICON":
		body = "mengubah ikon grup"
	case "GROUP_CHANGE_SUBJECT":
		if len(params) > 0 && params[0] != "" {
			body = fmt.Sprintf("mengubah nama grup menjadi %q", params[0])
		} else {
			body = "mengubah nama grup"
		}
	case "GROUP_CHANGE_DESCRIPTION":
		body = "mengubah deskripsi grup"
	case "GROUP_PARTICIPANT_ADD", "GROUP_PARTICIPANT_INVITE":
		body = "menambahkan anggota ke grup"
	case "GROUP_PARTICIPANT_LEAVE":
		body = "keluar dari grup"
	case "GROUP_PARTICIPANT_REMOVE":
		body = "mengeluarkan anggota dari grup"
	case "GROUP_PARTICIPANT_PROMOTE":
		body = "menjadikan anggota sebagai admin"
	case "GROUP_PARTICIPANT_DEMOTE":
		body = "mencabut status admin anggota"
	case "GROUP_CHANGE_ANNOUNCE":
		body = "mengubah setelan pengiriman pesan grup"
	case "GROUP_CHANGE_RESTRICT":
		body = "mengubah setelan edit info grup"
	default:
		return Message{}, false
	}
	return g.makeSystemMsg(groupJID, groupName, actor, string(info.ID), body, info.Timestamp), true
}
